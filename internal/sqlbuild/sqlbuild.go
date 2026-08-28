// Package sqlbuild builds INSERT statements from row maps, using a
// dialect.Dialect for identifier quoting and placeholder syntax.
package sqlbuild

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"data-migrate/internal/dialect"
)

// BuildBatchInsert builds a single multi-row INSERT statement for table from
// rows. Every row must have exactly the same set of keys (the shape of
// rows[0]); callers are responsible for grouping rows by shape before
// calling this, since mismatched rows in one INSERT would silently
// misalign columns and values. Column order is sorted for deterministic,
// reproducible SQL output. A single-row batch produces the same statement a
// dedicated single-row INSERT builder would.
func BuildBatchInsert(d dialect.Dialect, table string, rows []map[string]any) (query string, values []any, err error) {
	if len(rows) == 0 {
		return "", nil, errors.New("no rows to insert")
	}

	columns := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		columns = append(columns, k)
	}
	sort.Strings(columns)

	quotedTable, err := d.QuoteIdentifier(table)
	if err != nil {
		return "", nil, err
	}
	quotedColumns := make([]string, len(columns))
	for i, c := range columns {
		qc, err := d.QuoteIdentifier(c)
		if err != nil {
			return "", nil, err
		}
		quotedColumns[i] = qc
	}

	values = make([]any, 0, len(rows)*len(columns))
	tuples := make([]string, len(rows))
	placeholderIndex := 1
	for ri, row := range rows {
		if len(row) != len(columns) {
			return "", nil, fmt.Errorf("row %d has %d column(s), want %d matching the rest of the batch", ri, len(row), len(columns))
		}
		placeholders := make([]string, len(columns))
		for ci, c := range columns {
			v, ok := row[c]
			if !ok {
				return "", nil, fmt.Errorf("row %d is missing column %q present in the rest of the batch", ri, c)
			}
			placeholders[ci] = d.Placeholder(placeholderIndex)
			placeholderIndex++
			values = append(values, v)
		}
		tuples[ri] = "(" + strings.Join(placeholders, ", ") + ")"
	}

	query = fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES %s;",
		quotedTable,
		strings.Join(quotedColumns, ", "),
		strings.Join(tuples, ", "),
	)
	return query, values, nil
}

// BuildBatchUpsert builds the same statement as BuildBatchInsert, with the
// dialect's upsert clause appended so a conflicting row is updated (or, for
// dialects that support it, silently skipped) instead of erroring.
func BuildBatchUpsert(d dialect.Dialect, table string, rows []map[string]any, conflictColumns []string) (query string, values []any, err error) {
	query, values, err = BuildBatchInsert(d, table, rows)
	if err != nil {
		return "", nil, err
	}

	columns := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		columns = append(columns, k)
	}
	sort.Strings(columns)

	upsertClause, err := d.UpsertClause(columns, conflictColumns)
	if err != nil {
		return "", nil, err
	}

	query = strings.TrimSuffix(query, ";") + " " + upsertClause + ";"
	return query, values, nil
}
