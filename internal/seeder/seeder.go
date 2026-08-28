// Package seeder orchestrates reading JSON seed files and inserting their
// contents into a database.
package seeder

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"

	orderedmap "github.com/wk8/go-ordered-map/v2"

	"data-migrate/internal/dialect"
	"data-migrate/internal/sqlbuild"
)

// inserter is the subset of *db.DB seeder needs, so tests can substitute a
// sqlmock-backed implementation without depending on the db package.
type inserter interface {
	Begin() (*sql.Tx, error)
	Insert(query string, args ...any) error
	TxInsert(tx *sql.Tx, query string, args ...any) error
}

// Options controls how seeding is performed.
type Options struct {
	// UseTx wraps the whole run in a transaction that is rolled back on the
	// first row error; when false, row errors are logged to Stderr and
	// seeding continues.
	UseTx bool
	// Stderr receives row-level error messages when UseTx is false. Defaults
	// to os.Stderr when nil.
	Stderr io.Writer
}

// Run seeds database from the JSON file (or directory of *.db.json files)
// at path, using dia to build dialect-appropriate SQL.
func Run(opts Options, dia dialect.Dialect, database inserter, path string) error {
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	var tx *sql.Tx
	if opts.UseTx {
		var err error
		tx, err = database.Begin()
		if err != nil {
			return fmt.Errorf("starting transaction: %w", err)
		}
		defer tx.Rollback()
	}

	files, err := collectFiles(path)
	if err != nil {
		return err
	}

	for _, file := range files {
		if err := seedFile(opts, dia, database, tx, file); err != nil {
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

func seedFile(opts Options, dia dialect.Dialect, database inserter, tx *sql.Tx, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	m := orderedmap.New[string, any]()
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parsing %s: %w", file, err)
	}

	for pair := m.Oldest(); pair != nil; pair = pair.Next() {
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
				if err := insertRow(opts, dia, database, tx, pair.Key, v); err != nil {
					if err := opts.reportOrAbort(err); err != nil {
						return err
					}
				}
			}
		case map[string]any:
			if err := insertRow(opts, dia, database, tx, pair.Key, d); err != nil {
				if err := opts.reportOrAbort(err); err != nil {
					return err
				}
			}
		default:
			err := fmt.Errorf("unsupported type %T for table %q, values should be object or array of objects", d, pair.Key)
			if err := opts.reportOrAbort(err); err != nil {
				return err
			}
		}
	}
	return nil
}

func insertRow(opts Options, dia dialect.Dialect, database inserter, tx *sql.Tx, table string, row map[string]any) error {
	query, values, err := sqlbuild.BuildInsert(dia, table, row)
	if err != nil {
		return err
	}
	if opts.UseTx {
		return database.TxInsert(tx, query, values...)
	}
	return database.Insert(query, values...)
}

// reportOrAbort implements the tool's error policy: without a transaction,
// row errors are logged and seeding continues; with a transaction, any row
// error aborts the whole run so it can be rolled back.
func (opts Options) reportOrAbort(err error) error {
	if opts.UseTx {
		return err
	}
	fmt.Fprintf(opts.Stderr, "error: %s\n", err.Error())
	return nil
}
