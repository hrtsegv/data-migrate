package seeder

import (
	"context"
	"database/sql"
)

// execer is satisfied by both *sql.DB and *sql.Tx, letting seeder run
// against either without duplicating the insert logic.
type execer interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

// stmtCache prepares each distinct query text at most once per run and
// reuses it across every batch that shares that exact shape (same table,
// same columns, same row count), instead of re-parsing/re-planning the
// statement on every batch.
type stmtCache struct {
	exec  execer
	stmts map[string]*sql.Stmt
}

func newStmtCache(exec execer) *stmtCache {
	return &stmtCache{exec: exec, stmts: make(map[string]*sql.Stmt)}
}

func (c *stmtCache) prepare(ctx context.Context, query string) (*sql.Stmt, error) {
	if stmt, ok := c.stmts[query]; ok {
		return stmt, nil
	}
	stmt, err := c.exec.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	c.stmts[query] = stmt
	return stmt, nil
}

func (c *stmtCache) Close() {
	for _, stmt := range c.stmts {
		stmt.Close()
	}
}
