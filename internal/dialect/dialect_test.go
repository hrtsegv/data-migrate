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
