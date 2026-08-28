// Package sqlbuild builds INSERT statements from a row map, using a
// dialect.Dialect for identifier quoting and placeholder syntax.
package sqlbuild

import (
	"fmt"
	"sort"
	"strings"

	"data-migrate/internal/dialect"
)

// BuildInsert builds an INSERT statement for the given table and row. Column
// order is sorted for deterministic, reproducible output.
func BuildInsert(d dialect.Dialect, table string, row map[string]any) (query string, values []any, err error) {
	columns := make([]string, 0, len(row))
	for k := range row {
		columns = append(columns, k)
	}
	sort.Strings(columns)

	quotedTable, err := d.QuoteIdentifier(table)
	if err != nil {
		return "", nil, err
	}

	quotedColumns := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	values = make([]any, len(columns))
	for i, c := range columns {
		qc, err := d.QuoteIdentifier(c)
		if err != nil {
			return "", nil, err
		}
		quotedColumns[i] = qc
		placeholders[i] = d.Placeholder(i + 1)
		values[i] = row[c]
	}

	query = fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s);",
		quotedTable,
		strings.Join(quotedColumns, ", "),
		strings.Join(placeholders, ", "),
	)
	return query, values, nil
}
