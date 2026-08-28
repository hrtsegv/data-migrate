package sqlbuild

import (
	"reflect"
	"testing"

	"data-migrate/internal/dialect"
)

func TestBuildBatchInsertSingleRowMySQL(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{
		{"username": "john_doe", "email": "john@example.com", "age": 25},
	}

	query, values, err := BuildBatchInsert(d, "users", rows)
	if err != nil {
		t.Fatal(err)
	}

	want := "INSERT INTO `users` (`age`, `email`, `username`) VALUES (?, ?, ?);"
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
	if !reflect.DeepEqual(values, []any{25, "john@example.com", "john_doe"}) {
		t.Fatalf("got values %v", values)
	}
}

func TestBuildBatchInsertMultiRowMySQL(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{
		{"username": "john_doe", "age": 25},
		{"username": "jane_smith", "age": 30},
	}

	query, values, err := BuildBatchInsert(d, "users", rows)
	if err != nil {
		t.Fatal(err)
	}

	want := "INSERT INTO `users` (`age`, `username`) VALUES (?, ?), (?, ?);"
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
	if !reflect.DeepEqual(values, []any{25, "john_doe", 30, "jane_smith"}) {
		t.Fatalf("got values %v", values)
	}
}

func TestBuildBatchInsertPostgresPlaceholdersAreGloballyIncrementing(t *testing.T) {
	d, _ := dialect.For("postgres")
	rows := []map[string]any{
		{"a": 1, "b": 2},
		{"a": 3, "b": 4},
	}

	query, _, err := BuildBatchInsert(d, "t", rows)
	if err != nil {
		t.Fatal(err)
	}

	want := `INSERT INTO "t" ("a", "b") VALUES ($1, $2), ($3, $4);`
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
}

func TestBuildBatchInsertRejectsInvalidTable(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{{"a": 1}}
	if _, _, err := BuildBatchInsert(d, "users; DROP TABLE users;--", rows); err == nil {
		t.Fatal("expected malicious table name to be rejected")
	}
}

func TestBuildBatchInsertRejectsInvalidColumn(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{{"username; DROP TABLE users;--": "x"}}
	if _, _, err := BuildBatchInsert(d, "users", rows); err == nil {
		t.Fatal("expected malicious column name to be rejected")
	}
}

func TestBuildBatchInsertRejectsMismatchedShape(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{
		{"a": 1, "b": 2},
		{"a": 3},
	}
	if _, _, err := BuildBatchInsert(d, "t", rows); err == nil {
		t.Fatal("expected mismatched row shape to be rejected")
	}
}

func TestBuildBatchInsertRejectsEmptyBatch(t *testing.T) {
	d, _ := dialect.For("mysql")
	if _, _, err := BuildBatchInsert(d, "t", nil); err == nil {
		t.Fatal("expected empty batch to be rejected")
	}
}

func TestBuildBatchUpsertMySQL(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{{"username": "john_doe", "age": 25}}

	query, values, err := BuildBatchUpsert(d, "users", rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "INSERT INTO `users` (`age`, `username`) VALUES (?, ?) ON DUPLICATE KEY UPDATE `age` = VALUES(`age`), `username` = VALUES(`username`);"
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
	if !reflect.DeepEqual(values, []any{25, "john_doe"}) {
		t.Fatalf("got values %v", values)
	}
}

func TestBuildBatchUpsertPostgresRequiresConflictColumns(t *testing.T) {
	d, _ := dialect.For("postgres")
	rows := []map[string]any{{"username": "john_doe"}}
	if _, _, err := BuildBatchUpsert(d, "users", rows, nil); err == nil {
		t.Fatal("expected error when -conflict-columns is empty")
	}
}

func TestBuildBatchUpsertPostgres(t *testing.T) {
	d, _ := dialect.For("postgres")
	rows := []map[string]any{{"username": "john_doe", "age": 25}}

	query, _, err := BuildBatchUpsert(d, "users", rows, []string{"username"})
	if err != nil {
		t.Fatal(err)
	}
	want := `INSERT INTO "users" ("age", "username") VALUES ($1, $2) ON CONFLICT ("username") DO UPDATE SET "age" = excluded."age";`
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
}

func TestBuildBatchInsertDeterministicColumnOrder(t *testing.T) {
	d, _ := dialect.For("mysql")
	rows := []map[string]any{{"z": 1, "a": 2, "m": 3}}

	for i := 0; i < 10; i++ {
		query, _, err := BuildBatchInsert(d, "t", rows)
		if err != nil {
			t.Fatal(err)
		}
		want := "INSERT INTO `t` (`a`, `m`, `z`) VALUES (?, ?, ?);"
		if query != want {
			t.Fatalf("run %d: got %q, want %q", i, query, want)
		}
	}
}
