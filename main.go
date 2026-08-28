package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "github.com/go-sql-driver/mysql"
	orderedmap "github.com/wk8/go-ordered-map/v2"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
		os.Exit(1)
	}
	fmt.Println("insertion completed!")
}

// run performs the seeding and returns an error instead of calling os.Exit,
// so callers (main) can let deferred cleanup (db.Close, tx.Rollback) run
// before the process exits.
func run() error {
	defer db.Close()

	var tx *sql.Tx
	if useTx {
		var err error
		tx, err = db.Begin()
		if err != nil {
			return fmt.Errorf("starting transaction: %w", err)
		}
		defer tx.Rollback()
	}

	isdir, err := isDir(path)
	if err != nil {
		return err
	}

	var files []string
	if isdir {
		files, err = filesInDir(path)
		if err != nil {
			return err
		}
	} else {
		files = []string{path}
	}

	for _, file := range files {
		data, err := openAndReadFile(file)
		if err != nil {
			return err
		}
		m := orderedmap.New[string, any]()
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}

		for pair := m.Oldest(); pair != nil; pair = pair.Next() {
			switch d := pair.Value.(type) {
			case []any:
				for _, obj := range d {
					v, ok := obj.(map[string]any)
					if !ok {
						if err := reportOrAbort(fmt.Errorf("unsupported type %T", obj)); err != nil {
							return err
						}
						continue
					}
					if err := insertRow(tx, v, pair.Key); err != nil {
						if err := reportOrAbort(err); err != nil {
							return err
						}
					}
				}
			case map[string]any:
				if err := insertRow(tx, d, pair.Key); err != nil {
					if err := reportOrAbort(err); err != nil {
						return err
					}
				}
			default:
				err := fmt.Errorf("unsupported type: %T, values for table names should be object or array of objects", d)
				if err := reportOrAbort(err); err != nil {
					return err
				}
			}
		}
	}

	if useTx {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("committing transaction: %w", err)
		}
	}
	return nil
}

func insertRow(tx *sql.Tx, row map[string]any, table string) error {
	query, values, err := buildSQLInsertQueryFromMap(row, table)
	if err != nil {
		return err
	}
	if useTx {
		return txInsert(tx, query, values...)
	}
	return insert(query, values...)
}

// reportOrAbort implements the tool's error policy: without a transaction,
// row errors are logged and seeding continues; with a transaction, any row
// error aborts the whole run so the transaction can be rolled back.
func reportOrAbort(err error) error {
	if useTx {
		return err
	}
	fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
	return nil
}
