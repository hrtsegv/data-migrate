package seeder_test

import (
	"path/filepath"
	"testing"
)

// TestSQLiteEndToEnd seeds the repo's data.db.json fixture into a real
// (file-based) SQLite database and checks the resulting rows. Unlike
// mysqlDSN/postgresDSN in integration_test.go, SQLite needs no external
// service, so this runs as a normal test, giving permanent regression
// coverage against a real database engine rather than sqlmock.
func TestSQLiteEndToEnd(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "test.db")
	runEndToEnd(t, "sqlite", dsn, sqliteSchema)
}
