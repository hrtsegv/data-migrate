package sqlbuild

import (
	"reflect"
	"testing"

	"data-migrate/internal/dialect"
)

func TestBuildInsertMySQL(t *testing.T) {
	d, _ := dialect.For("mysql")
	row := map[string]any{"username": "john_doe", "email": "john@example.com", "age": 25}

	query, values, err := BuildInsert(d, "users", row)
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

func TestBuildInsertPostgresPlaceholders(t *testing.T) {
	d, _ := dialect.For("postgres")
	row := map[string]any{"a": 1, "b": 2, "c": 3}

	query, _, err := BuildInsert(d, "t", row)
	if err != nil {
		t.Fatal(err)
	}

	want := `INSERT INTO "t" ("a", "b", "c") VALUES ($1, $2, $3);`
	if query != want {
		t.Fatalf("got %q, want %q", query, want)
	}
}

func TestBuildInsertRejectsInvalidTable(t *testing.T) {
	d, _ := dialect.For("mysql")
	if _, _, err := BuildInsert(d, "users; DROP TABLE users;--", map[string]any{"a": 1}); err == nil {
		t.Fatal("expected malicious table name to be rejected")
	}
}

func TestBuildInsertRejectsInvalidColumn(t *testing.T) {
	d, _ := dialect.For("mysql")
	row := map[string]any{"username; DROP TABLE users;--": "x"}
	if _, _, err := BuildInsert(d, "users", row); err == nil {
		t.Fatal("expected malicious column name to be rejected")
	}
}

func TestBuildInsertDeterministicColumnOrder(t *testing.T) {
	d, _ := dialect.For("mysql")
	row := map[string]any{"z": 1, "a": 2, "m": 3}

	for i := 0; i < 10; i++ {
		query, _, err := BuildInsert(d, "t", row)
		if err != nil {
			t.Fatal(err)
		}
		want := "INSERT INTO `t` (`a`, `m`, `z`) VALUES (?, ?, ?);"
		if query != want {
			t.Fatalf("run %d: got %q, want %q", i, query, want)
		}
	}
}
