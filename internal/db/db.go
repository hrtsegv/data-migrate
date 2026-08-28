// Package db opens a *sql.DB for one of the supported drivers and provides
// small helpers for executing insert statements.
package db

import (
	"database/sql"
	"fmt"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// driverNames maps a -driver flag value to the database/sql driver name
// registered by the corresponding blank import above.
var driverNames = map[string]string{
	"mysql":    "mysql",
	"postgres": "pgx",
	"sqlite":   "sqlite",
}

// DB wraps *sql.DB with the driver name it was opened with.
type DB struct {
	*sql.DB
}

// Open opens and pings a database connection for the given -driver flag
// value and data source name.
func Open(driver, dsn string) (*DB, error) {
	sqlDriver, ok := driverNames[driver]
	if !ok {
		return nil, fmt.Errorf("unsupported driver %q: must be mysql, postgres, or sqlite", driver)
	}

	conn, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database connection: %w", err)
	}

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

	return &DB{conn}, nil
}

// Insert executes query directly against the database.
func (d *DB) Insert(query string, args ...any) error {
	_, err := d.Exec(query, args...)
	return err
}

// TxInsert executes query within the given transaction.
func (d *DB) TxInsert(tx *sql.Tx, query string, args ...any) error {
	_, err := tx.Exec(query, args...)
	return err
}
