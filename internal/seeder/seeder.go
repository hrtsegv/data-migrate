// Package seeder orchestrates reading JSON seed files and inserting their
// contents into a database.
package seeder

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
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
	// first row error; when false, row errors are logged to Stderr and
	// seeding continues, falling back to one-row-at-a-time so a single bad
	// row in a batch doesn't discard the rest of it.
	UseTx bool
	// Stderr receives row-level error messages when UseTx is false. Defaults
	// to os.Stderr when nil.
	Stderr io.Writer
	// BatchSize caps how many consecutive same-shape rows are combined into
	// one multi-row INSERT. Defaults to defaultBatchSize when <= 0.
	BatchSize int
}

func (o Options) batchSize() int {
	if o.BatchSize <= 0 {
		return defaultBatchSize
	}
	return o.BatchSize
}

func (o Options) stderr() io.Writer {
	if o.Stderr == nil {
		return os.Stderr
	}
	return o.Stderr
}

// Run seeds database from the JSON file (or directory of *.db.json files)
// at path, using dia to build dialect-appropriate SQL. ctx bounds the whole
// operation, including the transaction (if any) and every statement.
func Run(ctx context.Context, opts Options, dia dialect.Dialect, database *db.DB, path string) error {
	var exec execer = database

	var tx *sql.Tx
	if opts.UseTx {
		var err error
		tx, err = database.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("starting transaction: %w", err)
		}
		defer tx.Rollback()
		exec = tx
	}

	cache := newStmtCache(exec)
	defer cache.Close()

	files, err := collectFiles(path)
	if err != nil {
		return err
	}

	for _, file := range files {
		if err := seedFile(ctx, opts, dia, cache, file); err != nil {
			return err
		}
	}

	if opts.UseTx {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("committing transaction: %w", err)
		}
	}
	return nil
}

func seedFile(ctx context.Context, opts Options, dia dialect.Dialect, cache *stmtCache, file string) error {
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
					if err := opts.reportOrAbort(fmt.Errorf("unsupported type %T in table %q, expected object", obj, pair.Key)); err != nil {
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
			if err := opts.reportOrAbort(err); err != nil {
				return err
			}
			continue
		}

		if err := insertRows(ctx, opts, dia, cache, pair.Key, rows); err != nil {
			return err
		}
	}
	return nil
}

// insertRows batches consecutive rows that share the same set of columns
// (up to Options.batchSize) into single multi-row INSERTs, preserving the
// original row order across batch boundaries.
func insertRows(ctx context.Context, opts Options, dia dialect.Dialect, cache *stmtCache, table string, rows []map[string]any) error {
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
		return flushBatch(ctx, opts, dia, cache, table, batch)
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
func flushBatch(ctx context.Context, opts Options, dia dialect.Dialect, cache *stmtCache, table string, rows []map[string]any) error {
	if err := insertBatch(ctx, dia, cache, table, rows); err != nil {
		if !opts.UseTx && len(rows) > 1 {
			for _, row := range rows {
				if err := insertBatch(ctx, dia, cache, table, []map[string]any{row}); err != nil {
					if err := opts.reportOrAbort(err); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return opts.reportOrAbort(err)
	}
	return nil
}

func insertBatch(ctx context.Context, dia dialect.Dialect, cache *stmtCache, table string, rows []map[string]any) error {
	query, values, err := sqlbuild.BuildBatchInsert(dia, table, rows)
	if err != nil {
		return err
	}
	stmt, err := cache.prepare(ctx, query)
	if err != nil {
		return err
	}
	_, err = stmt.ExecContext(ctx, values...)
	return err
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
func (o Options) reportOrAbort(err error) error {
	if o.UseTx {
		return err
	}
	fmt.Fprintf(o.stderr(), "error: %s\n", err.Error())
	return nil
}
