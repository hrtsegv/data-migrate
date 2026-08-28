package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// quoteIdentifier validates that name is safe to use as a SQL identifier
// (table or column name) and backtick-quotes it. Table/column names in this
// tool come straight from user-supplied JSON keys, so they must never be
// concatenated into a query string unvalidated.
func quoteIdentifier(name string) (string, error) {
	if !validIdentifier.MatchString(name) {
		return "", fmt.Errorf("invalid identifier %q: must match %s", name, validIdentifier.String())
	}
	return "`" + name + "`", nil
}

func isDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

func buildSqlInsertQuery(tableName string, columns []string) (string, error) {
	quotedTable, err := quoteIdentifier(tableName)
	if err != nil {
		return "", err
	}
	quotedColumns := make([]string, len(columns))
	for i, c := range columns {
		qc, err := quoteIdentifier(c)
		if err != nil {
			return "", err
		}
		quotedColumns[i] = qc
	}
	s := strings.Join(quotedColumns, ", ")
	qs := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);", quotedTable, s, qs), nil
}

func buildSQLInsertQueryFromMap(m map[string]any, tableName string) (query string, values []any, err error) {
	columns := make([]string, 0, len(m))
	values = make([]any, 0, len(m))
	for k, v := range m {
		columns = append(columns, k)
		values = append(values, v)
	}
	query, err = buildSqlInsertQuery(tableName, columns)
	return query, values, err
}

func filesInDir(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".db.json") {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}
