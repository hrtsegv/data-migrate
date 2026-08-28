// Package dialect abstracts the parts of SQL generation that differ between
// database engines: identifier quoting, placeholder syntax, and upsert
// clauses.
package dialect

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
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
	// UpsertClause returns the clause appended after an INSERT's VALUES
	// list to turn it into an upsert: columns is the batch's full, sorted
	// column list; conflictColumns is the caller-supplied set of columns
	// identifying a conflicting row (the -conflict-columns flag). Dialects
	// that don't need a conflict target (MySQL) ignore conflictColumns;
	// dialects that do (Postgres, SQLite) return an error if it's empty.
	UpsertClause(columns, conflictColumns []string) (string, error)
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

// UpsertClause ignores conflictColumns: MySQL's ON DUPLICATE KEY UPDATE
// applies to whichever unique index the row conflicts with, so it doesn't
// need one named. Every column is updated to its new value.
func (d mysqlDialect) UpsertClause(columns, _ []string) (string, error) {
	sets := make([]string, len(columns))
	for i, c := range columns {
		qc, err := d.QuoteIdentifier(c)
		if err != nil {
			return "", err
		}
		sets[i] = fmt.Sprintf("%s = VALUES(%s)", qc, qc)
	}
	return "ON DUPLICATE KEY UPDATE " + strings.Join(sets, ", "), nil
}

type postgresDialect struct{}

func (postgresDialect) Name() string { return "postgres" }

func (postgresDialect) QuoteIdentifier(name string) (string, error) {
	if err := validateIdentifier(name); err != nil {
		return "", err
	}
	return `"` + name + `"`, nil
}

func (postgresDialect) Placeholder(index int) string { return "$" + strconv.Itoa(index) }

func (d postgresDialect) UpsertClause(columns, conflictColumns []string) (string, error) {
	return standardConflictClause(d, columns, conflictColumns)
}

type sqliteDialect struct{}

func (sqliteDialect) Name() string { return "sqlite" }

func (sqliteDialect) QuoteIdentifier(name string) (string, error) {
	if err := validateIdentifier(name); err != nil {
		return "", err
	}
	return `"` + name + `"`, nil
}

func (sqliteDialect) Placeholder(int) string { return "?" }

// SQLite's upsert syntax mirrors Postgres's (ON CONFLICT (...) DO UPDATE SET
// col = excluded.col), so it shares the same clause builder.
func (d sqliteDialect) UpsertClause(columns, conflictColumns []string) (string, error) {
	return standardConflictClause(d, columns, conflictColumns)
}

// standardConflictClause builds a Postgres/SQLite-style
// "ON CONFLICT (...) DO UPDATE SET col = excluded.col, ..." clause, or
// "DO NOTHING" if every column is part of the conflict target.
func standardConflictClause(d Dialect, columns, conflictColumns []string) (string, error) {
	if len(conflictColumns) == 0 {
		return "", fmt.Errorf("%s upsert requires -conflict-columns to identify the unique/primary key columns", d.Name())
	}

	quotedConflict := make([]string, len(conflictColumns))
	conflictSet := make(map[string]bool, len(conflictColumns))
	for i, c := range conflictColumns {
		qc, err := d.QuoteIdentifier(c)
		if err != nil {
			return "", err
		}
		quotedConflict[i] = qc
		conflictSet[c] = true
	}

	var sets []string
	for _, c := range columns {
		if conflictSet[c] {
			continue
		}
		qc, err := d.QuoteIdentifier(c)
		if err != nil {
			return "", err
		}
		sets = append(sets, fmt.Sprintf("%s = excluded.%s", qc, qc))
	}

	target := fmt.Sprintf("ON CONFLICT (%s)", strings.Join(quotedConflict, ", "))
	if len(sets) == 0 {
		return target + " DO NOTHING", nil
	}
	return target + " DO UPDATE SET " + strings.Join(sets, ", "), nil
}
