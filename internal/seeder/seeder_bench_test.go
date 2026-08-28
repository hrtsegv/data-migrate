package seeder

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
)

// benchmarkSeed measures seeding rowCount rows with the given batch size
// against a real (in-memory) SQLite database, to compare the cost of
// per-row inserts (BatchSize: 1) against batched multi-row inserts.
func benchmarkSeed(b *testing.B, batchSize, rowCount int) {
	dir := b.TempDir()
	var sb strings.Builder
	sb.WriteString(`{"users": [`)
	for i := 0; i < rowCount; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"username": "user-%d", "age": %d}`, i, 20+i%50)
	}
	sb.WriteString(`]}`)

	seedFile := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(seedFile, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}

	dia, err := dialect.For("sqlite")
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		sqlDB, err := sql.Open("sqlite", "file::memory:?cache=shared")
		if err != nil {
			b.Fatal(err)
		}
		// A shared-cache in-memory database only stays alive while at least
		// one connection is open, so this must be a single connection.
		sqlDB.SetMaxOpenConns(1)
		if _, err := sqlDB.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT, age INTEGER)`); err != nil {
			b.Fatal(err)
		}
		d := &db.DB{DB: sqlDB}
		b.StartTimer()

		if err := Run(context.Background(), Options{UseTx: true, BatchSize: batchSize}, dia, d, seedFile); err != nil {
			b.Fatal(err)
		}

		b.StopTimer()
		sqlDB.Close()
		b.StartTimer()
	}
}

func BenchmarkRunBatchSize1(b *testing.B)   { benchmarkSeed(b, 1, 2000) }
func BenchmarkRunBatchSize500(b *testing.B) { benchmarkSeed(b, 500, 2000) }
