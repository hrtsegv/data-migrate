package seeder

import (
	"context"
	"fmt"
	"io"
)

// sink processes one insert batch's SQL and bound values, either by
// executing it against a database (dbSink) or by previewing it (dryRunSink).
type sink interface {
	Insert(ctx context.Context, query string, values []any) error
}

// dbSink executes each batch via a cached prepared statement.
type dbSink struct {
	cache *stmtCache
}

func (s *dbSink) Insert(ctx context.Context, query string, values []any) error {
	stmt, err := s.cache.prepare(ctx, query)
	if err != nil {
		return err
	}
	_, err = stmt.ExecContext(ctx, values...)
	return err
}

// dryRunSink prints each batch's SQL and bound values instead of executing
// them, so -dry-run needs no database connection at all.
type dryRunSink struct {
	out io.Writer
}

func (s *dryRunSink) Insert(_ context.Context, query string, values []any) error {
	_, err := fmt.Fprintf(s.out, "%s -- %v\n", query, values)
	return err
}
