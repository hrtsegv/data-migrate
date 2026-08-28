// Package db opens a *sql.DB for one of the supported drivers, tuned for
// this tool's usage pattern (one sequential seeding pass per invocation).
package db

import (
	"database/sql"
	"fmt"
	"time"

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

const (
	maxOpenConns    = 5
	maxIdleConns    = 5
	connMaxLifetime = 5 * time.Minute
)

// DB wraps *sql.DB. Its ExecContext/PrepareContext/BeginTx methods are
// promoted directly from *sql.DB, so callers use it exactly like a *sql.DB.
type DB struct {
	*sql.DB
}

// Open opens and pings a database connection for the given -driver flag
// value and data source name, and tunes its connection pool.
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

	configurePool(conn)
	return &DB{conn}, nil
}

// configurePool bounds connection/resource usage: this tool runs one
// sequential seeding pass per invocation (never more than one statement in
// flight at a time), so a small pool is enough, and a bounded lifetime
// avoids reusing a connection the server has since dropped during a
// long-running seed.
func configurePool(conn *sql.DB) {
	conn.SetMaxOpenConns(maxOpenConns)
	conn.SetMaxIdleConns(maxIdleConns)
	conn.SetConnMaxLifetime(connMaxLifetime)
}
