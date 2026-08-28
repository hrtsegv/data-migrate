package dialect

import "testing"

func TestForUnknownDriver(t *testing.T) {
	if _, err := For("oracle"); err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestQuoteIdentifierRejectsInjection(t *testing.T) {
	for _, name := range []string{"mysql", "postgres", "sqlite"} {
		d, err := For(name)
		if err != nil {
			t.Fatalf("For(%q): %v", name, err)
		}
		if _, err := d.QuoteIdentifier("users; DROP TABLE users;--"); err == nil {
			t.Errorf("%s: expected malicious identifier to be rejected", name)
		}
		if _, err := d.QuoteIdentifier(""); err == nil {
			t.Errorf("%s: expected empty identifier to be rejected", name)
		}
	}
}

func TestMySQLQuoting(t *testing.T) {
	d, _ := For("mysql")
	q, err := d.QuoteIdentifier("users")
	if err != nil {
		t.Fatal(err)
	}
	if q != "`users`" {
		t.Fatalf("got %q", q)
	}
	if got := d.Placeholder(1); got != "?" {
		t.Fatalf("Placeholder(1) = %q, want ?", got)
	}
	if got := d.Placeholder(2); got != "?" {
		t.Fatalf("Placeholder(2) = %q, want ?", got)
	}
}

func TestPostgresQuoting(t *testing.T) {
	d, _ := For("postgres")
	q, err := d.QuoteIdentifier("users")
	if err != nil {
		t.Fatal(err)
	}
	if q != `"users"` {
		t.Fatalf("got %q", q)
	}
	if got := d.Placeholder(1); got != "$1" {
		t.Fatalf("Placeholder(1) = %q, want $1", got)
	}
	if got := d.Placeholder(2); got != "$2" {
		t.Fatalf("Placeholder(2) = %q, want $2", got)
	}
}

func TestSQLiteQuoting(t *testing.T) {
	d, _ := For("sqlite")
	q, err := d.QuoteIdentifier("users")
	if err != nil {
		t.Fatal(err)
	}
	if q != `"users"` {
		t.Fatalf("got %q", q)
	}
	if got := d.Placeholder(1); got != "?" {
		t.Fatalf("Placeholder(1) = %q, want ?", got)
	}
}

func TestMySQLUpsertClauseIgnoresConflictColumns(t *testing.T) {
	d, _ := For("mysql")
	clause, err := d.UpsertClause([]string{"age", "username"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "ON DUPLICATE KEY UPDATE `age` = VALUES(`age`), `username` = VALUES(`username`)"
	if clause != want {
		t.Fatalf("got %q, want %q", clause, want)
	}
}

func TestPostgresUpsertClauseRequiresConflictColumns(t *testing.T) {
	d, _ := For("postgres")
	if _, err := d.UpsertClause([]string{"a", "b"}, nil); err == nil {
		t.Fatal("expected error when -conflict-columns is empty")
	}
}

func TestPostgresUpsertClause(t *testing.T) {
	d, _ := For("postgres")
	clause, err := d.UpsertClause([]string{"age", "email", "username"}, []string{"username"})
	if err != nil {
		t.Fatal(err)
	}
	want := `ON CONFLICT ("username") DO UPDATE SET "age" = excluded."age", "email" = excluded."email"`
	if clause != want {
		t.Fatalf("got %q, want %q", clause, want)
	}
}

func TestPostgresUpsertClauseAllColumnsConflictTarget(t *testing.T) {
	d, _ := For("postgres")
	clause, err := d.UpsertClause([]string{"username"}, []string{"username"})
	if err != nil {
		t.Fatal(err)
	}
	want := `ON CONFLICT ("username") DO NOTHING`
	if clause != want {
		t.Fatalf("got %q, want %q", clause, want)
	}
}

func TestSQLiteUpsertClauseRequiresConflictColumns(t *testing.T) {
	d, _ := For("sqlite")
	if _, err := d.UpsertClause([]string{"a", "b"}, nil); err == nil {
		t.Fatal("expected error when -conflict-columns is empty")
	}
}

func TestSQLiteUpsertClause(t *testing.T) {
	d, _ := For("sqlite")
	clause, err := d.UpsertClause([]string{"age", "username"}, []string{"username"})
	if err != nil {
		t.Fatal(err)
	}
	want := `ON CONFLICT ("username") DO UPDATE SET "age" = excluded."age"`
	if clause != want {
		t.Fatalf("got %q, want %q", clause, want)
	}
}
