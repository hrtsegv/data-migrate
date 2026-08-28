// Package seeder orchestrates reading JSON seed files and inserting their
// contents into a database.
package seeder

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"strings"

	orderedmap "github.com/wk8/go-ordered-map/v2"

	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
	"data-migrate/internal/sqlbuild"
)

// defaultBatchSize is used when Options.BatchSize is unset.
const defaultBatchSize = 500

// Options controls how seeding is performed.
type Options struct {
	// UseTx wraps the whole run in a transaction that is rolled back on the
	// first row error; when false, row errors are logged and seeding
	// continues, falling back to one-row-at-a-time so a single bad row in a
	// batch doesn't discard the rest of it.
	UseTx bool
	// BatchSize caps how many consecutive same-shape rows are combined into
	// one multi-row INSERT. Defaults to defaultBatchSize when <= 0.
	BatchSize int
	// DryRun prints each batch's SQL and bound values to Stdout instead of
	// executing it. No database connection or transaction is used, so
	// database may be nil when DryRun is set.
	DryRun bool
	// Upsert builds each batch as an upsert (dialect.Dialect.UpsertClause)
	// instead of a plain INSERT.
	Upsert bool
	// ConflictColumns identifies a conflicting row for Upsert on dialects
	// that require an explicit conflict target (Postgres, SQLite).
	ConflictColumns []string
	// Logger receives row-level error messages (always) and progress detail
	// (only at Info level, i.e. when the caller's handler is configured to
	// show it - see the -verbose flag). Defaults to slog.Default() when nil.
	Logger *slog.Logger
	// Stdout receives dry-run SQL preview output. Defaults to os.Stdout.
	Stdout io.Writer
}

func (o Options) batchSize() int {
	if o.BatchSize <= 0 {
		return defaultBatchSize
	}
	return o.BatchSize
}

func (o Options) logger() *slog.Logger {
	if o.Logger == nil {
		return slog.Default()
	}
	return o.Logger
}

func (o Options) stdout() io.Writer {
	if o.Stdout == nil {
		return os.Stdout
	}
	return o.Stdout
}

// Run seeds database from the JSON file (or directory of *.db.json files)
// at path, using dia to build dialect-appropriate SQL. ctx bounds the whole
// operation, including the transaction (if any) and every statement.
func Run(ctx context.Context, opts Options, dia dialect.Dialect, database *db.DB, path string) error {
	var s sink
	var tx *sql.Tx

	if opts.DryRun {
		s = &dryRunSink{out: opts.stdout()}
	} else {
		var exec execer = database
		if opts.UseTx {
			var err error
			tx, err = database.BeginTx(ctx, nil)
			if err != nil {
				return fmt.Errorf("starting transaction: %w", err)
			}
			defer tx.Rollback()
			exec = tx
			opts.logger().Info("transaction started")
		}
		cache := newStmtCache(exec)
		defer cache.Close()
		s = &dbSink{cache: cache}
	}

	files, err := collectFiles(path)
	if err != nil {
		return err
	}

	for _, file := range files {
		opts.logger().Info("seeding file", "file", file)
		if err := seedFile(ctx, opts, dia, s, file); err != nil {
			return err
		}
	}

	if !opts.DryRun && opts.UseTx {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("committing transaction: %w", err)
		}
		opts.logger().Info("transaction committed")
	}
	return nil
}

func seedFile(ctx context.Context, opts Options, dia dialect.Dialect, s sink, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	m := orderedmap.New[string, any]()
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parsing %s: %w", file, err)
	}

	for pair := m.Oldest(); pair != nil; pair = pair.Next() {
		var rows []map[string]any
		switch d := pair.Value.(type) {
		case []any:
			for _, obj := range d {
				v, ok := obj.(map[string]any)
				if !ok {
					if err := opts.reportOrAbort(pair.Key, fmt.Errorf("unsupported type %T in table %q, expected object", obj, pair.Key)); err != nil {
						return err
					}
					continue
				}
				rows = append(rows, v)
			}
		case map[string]any:
			rows = []map[string]any{d}
		default:
			err := fmt.Errorf("unsupported type %T for table %q, values should be object or array of objects", d, pair.Key)
			if err := opts.reportOrAbort(pair.Key, err); err != nil {
				return err
			}
			continue
		}

		if err := insertRows(ctx, opts, dia, s, pair.Key, rows); err != nil {
			return err
		}
	}
	return nil
}

// insertRows batches consecutive rows that share the same set of columns
// (up to Options.batchSize) into single multi-row INSERTs, preserving the
// original row order across batch boundaries.
func insertRows(ctx context.Context, opts Options, dia dialect.Dialect, s sink, table string, rows []map[string]any) error {
	batchSize := opts.batchSize()

	var pending []map[string]any
	var pendingShape string

	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		batch := pending
		pending = nil
		pendingShape = ""
		return flushBatch(ctx, opts, dia, s, table, batch)
	}

	for _, row := range rows {
		shape := columnShape(row)
		if len(pending) > 0 && (shape != pendingShape || len(pending) >= batchSize) {
			if err := flush(); err != nil {
				return err
			}
		}
		pending = append(pending, row)
		pendingShape = shape
	}
	return flush()
}

// flushBatch inserts a homogeneous batch of rows. If the batch insert fails
// in best-effort (non-transactional) mode, it retries the rows one at a
// time so a single bad row doesn't discard the rest of a good batch and the
// error message pinpoints the offending row - matching the row-level
// granularity of a naive per-row implementation on the error path, without
// paying its cost on the (overwhelmingly common) success path.
func flushBatch(ctx context.Context, opts Options, dia dialect.Dialect, s sink, table string, rows []map[string]any) error {
	if err := insertBatch(ctx, opts, dia, s, table, rows); err != nil {
		if !opts.UseTx && len(rows) > 1 {
			for _, row := range rows {
				if err := insertBatch(ctx, opts, dia, s, table, []map[string]any{row}); err != nil {
					if err := opts.reportOrAbort(table, err); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return opts.reportOrAbort(table, err)
	}
	opts.logger().Info("inserted batch", "table", table, "rows", len(rows))
	return nil
}

func insertBatch(ctx context.Context, opts Options, dia dialect.Dialect, s sink, table string, rows []map[string]any) error {
	var query string
	var values []any
	var err error
	if opts.Upsert {
		query, values, err = sqlbuild.BuildBatchUpsert(dia, table, rows, opts.ConflictColumns)
	} else {
		query, values, err = sqlbuild.BuildBatchInsert(dia, table, rows)
	}
	if err != nil {
		return err
	}
	return s.Insert(ctx, query, values)
}

// columnShape returns a key identifying a row's set of column names,
// independent of map iteration order, so consecutive rows can be compared
// for batching.
func columnShape(row map[string]any) string {
	columns := make([]string, 0, len(row))
	for k := range row {
		columns = append(columns, k)
	}
	sort.Strings(columns)
	return strings.Join(columns, "\x00")
}

// reportOrAbort implements the tool's error policy: without a transaction,
// row errors are logged and seeding continues; with a transaction, any row
// error aborts the whole run so it can be rolled back.
func (o Options) reportOrAbort(table string, err error) error {
	if o.UseTx {
		return err
	}
	o.logger().Error("row insert failed", "table", table, "error", err)
	return nil
}
