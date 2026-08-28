//go:build integration

// Package seeder_test's MySQL/Postgres end-to-end tests need a real
// database, so they're gated behind the "integration" build tag and skip
// themselves when their DSN env var isn't set:
//
//	go test -tags=integration ./...
package seeder_test

import (
	"os"
	"testing"
)

func TestMySQLEndToEnd(t *testing.T) {
	dsn := os.Getenv("DATA_MIGRATE_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("DATA_MIGRATE_TEST_MYSQL_DSN not set")
	}
	runEndToEnd(t, "mysql", dsn, mysqlSchema)
}

func TestPostgresEndToEnd(t *testing.T) {
	dsn := os.Getenv("DATA_MIGRATE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("DATA_MIGRATE_TEST_POSTGRES_DSN not set")
	}
	runEndToEnd(t, "postgres", dsn, postgresSchema)
}

var mysqlSchema = []string{
	`CREATE TABLE users (id INT AUTO_INCREMENT PRIMARY KEY, username VARCHAR(50) NOT NULL, email VARCHAR(100) NOT NULL, age INT)`,
	`CREATE TABLE products (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(100) NOT NULL, price DECIMAL(10,2) NOT NULL, stock INT NOT NULL)`,
	`CREATE TABLE orders (id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, product_id INT, quantity INT NOT NULL)`,
}

var postgresSchema = []string{
	`CREATE TABLE users (id SERIAL PRIMARY KEY, username VARCHAR(50) NOT NULL, email VARCHAR(100) NOT NULL, age INT)`,
	`CREATE TABLE products (id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL, price NUMERIC(10,2) NOT NULL, stock INT NOT NULL)`,
	`CREATE TABLE orders (id SERIAL PRIMARY KEY, user_id INT, product_id INT, quantity INT NOT NULL)`,
}
