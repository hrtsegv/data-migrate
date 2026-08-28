package seeder_test

import (
	"context"
	"testing"

	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
	"data-migrate/internal/seeder"
)

// runEndToEnd applies schema to a real database, seeds the repo's
// data.db.json fixture into it via seeder.Run, and checks the resulting row
// counts. Shared by the always-on SQLite test and the integration-tagged
// MySQL/Postgres tests.
func runEndToEnd(t *testing.T, driver, dsn string, schema []string) {
	t.Helper()

	database, err := db.Open(driver, dsn)
	if err != nil {
		t.Fatalf("opening %s: %v", driver, err)
	}
	defer database.Close()

	for _, stmt := range schema {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("applying schema: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"orders", "products", "users"} {
			// Best-effort teardown; a failure here doesn't affect the test
			// result and the next run's CREATE TABLE would surface it anyway.
			_, _ = database.Exec("DROP TABLE IF EXISTS " + table)
		}
	})

	dia, err := dialect.For(driver)
	if err != nil {
		t.Fatal(err)
	}

	if err := seeder.Run(context.Background(), seeder.Options{UseTx: true}, dia, database, "../../data.db.json"); err != nil {
		t.Fatalf("seeding: %v", err)
	}

	assertRowCount(t, database, "users", 2)
	assertRowCount(t, database, "products", 2)
	assertRowCount(t, database, "orders", 2)
}

func assertRowCount(t *testing.T, database *db.DB, table string, want int) {
	t.Helper()
	var got int
	if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&got); err != nil {
		t.Fatalf("counting %s: %v", table, err)
	}
	if got != want {
		t.Errorf("%s: got %d rows, want %d", table, got, want)
	}
}

var sqliteSchema = []string{
	`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL, email TEXT NOT NULL, age INTEGER)`,
	`CREATE TABLE products (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, price REAL NOT NULL, stock INTEGER NOT NULL)`,
	`CREATE TABLE orders (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER, product_id INTEGER, quantity INTEGER NOT NULL)`,
}
