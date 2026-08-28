// Package dialect abstracts the parts of SQL generation that differ between
// database engines: identifier quoting and placeholder syntax.
package dialect

import (
	"fmt"
	"regexp"
	"strconv"
)

var validIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Dialect knows how to safely quote identifiers and generate bind-parameter
// placeholders for a specific database engine.
type Dialect interface {
	// Name returns the -driver flag value this dialect was selected for.
	Name() string
	// QuoteIdentifier validates and quotes a table or column name. Table and
	// column names in this tool come straight from user-supplied JSON keys,
	// so they must never be concatenated into a query string unvalidated.
	QuoteIdentifier(name string) (string, error)
	// Placeholder returns the bind-parameter placeholder for the given
	// 1-based positional index.
	Placeholder(index int) string
}

// For returns the Dialect for a -driver flag value.
func For(name string) (Dialect, error) {
	switch name {
	case "mysql":
		return mysqlDialect{}, nil
	case "postgres":
		return postgresDialect{}, nil
	case "sqlite":
		return sqliteDialect{}, nil
	default:
		return nil, fmt.Errorf("unsupported driver %q: must be mysql, postgres, or sqlite", name)
	}
}

func validateIdentifier(name string) error {
	if !validIdentifier.MatchString(name) {
		return fmt.Errorf("invalid identifier %q: must match %s", name, validIdentifier.String())
	}
	return nil
}

type mysqlDialect struct{}

func (mysqlDialect) Name() string { return "mysql" }

func (mysqlDialect) QuoteIdentifier(name string) (string, error) {
	if err := validateIdentifier(name); err != nil {
		return "", err
	}
	return "`" + name + "`", nil
}

func (mysqlDialect) Placeholder(int) string { return "?" }

type postgresDialect struct{}

func (postgresDialect) Name() string { return "postgres" }

func (postgresDialect) QuoteIdentifier(name string) (string, error) {
	if err := validateIdentifier(name); err != nil {
		return "", err
	}
	return `"` + name + `"`, nil
}

func (postgresDialect) Placeholder(index int) string { return "$" + strconv.Itoa(index) }

type sqliteDialect struct{}

func (sqliteDialect) Name() string { return "sqlite" }

func (sqliteDialect) QuoteIdentifier(name string) (string, error) {
	if err := validateIdentifier(name); err != nil {
		return "", err
	}
	return `"` + name + `"`, nil
}

func (sqliteDialect) Placeholder(int) string { return "?" }
