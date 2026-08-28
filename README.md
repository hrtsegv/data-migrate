# data-migrate

A small Go CLI that seeds a database from JSON files. Each top-level key in
the JSON is a table name; its value is an object (one row) or array of
objects (many rows), inserted via a generated `INSERT` (or, with `-upsert`,
upsert) statement. Supports MySQL, PostgreSQL, and SQLite.

## Install / build

```bash
go build -o bin/data-migrate ./cmd/data-migrate
# or, without a local checkout:
go install ./cmd/data-migrate
```

Requires Go (see `go.mod` for the minimum version).

## Seed file format

```json
{
  "users": [
    { "username": "john_doe", "email": "john@example.com", "age": 25 }
  ],
  "orders": { "user_id": 1, "product_id": 2, "quantity": 2 }
}
```

Top-level key order is preserved and determines insert order — put
referenced tables (e.g. `users`) before tables with foreign keys into them
(e.g. `orders`).

`-path` may point to a single `.json` file or a directory; directories are
walked recursively for files ending in `.db.json`. See
[data.db.json](data.db.json) / [script.sql](script.sql) for a worked example
(MySQL schema + matching seed data).

## Usage

```bash
data-migrate -dsn "root:toor@tcp(localhost:3306)/mysqldb" -path data.db.json
```

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-driver` | `mysql` | `mysql`, `postgres`, or `sqlite` |
| `-dsn` | | Data source name. Falls back to the `DATA_MIGRATE_DSN` env var if unset |
| `-path` | | JSON file, or directory of `*.db.json` files |
| `-tx` | `true` | Wrap the whole run in one transaction |
| `-batch-size` | `500` | Max rows per multi-row `INSERT` |
| `-timeout` | `0` (none) | Overall timeout for the run, e.g. `30s`, `5m` |
| `-dry-run` | `false` | Print generated SQL instead of executing it; no `-dsn` needed |
| `-upsert` | `false` | Insert-or-update instead of a plain insert |
| `-conflict-columns` | | Comma-separated unique/PK columns identifying a conflicting row; required by `-upsert` on postgres/sqlite, ignored on mysql |
| `-verbose` | `false` | Log per-file/per-batch/transaction progress in addition to errors |
| `-version` | | Print the version and exit |

### Examples

Preview the SQL without touching a database:

```bash
data-migrate -path data.db.json -dry-run
```

Seed PostgreSQL, updating on conflict:

```bash
data-migrate -driver postgres \
  -dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable" \
  -path data.db.json -upsert -conflict-columns username
```

Seed a local SQLite file:

```bash
data-migrate -driver sqlite -dsn "file:mydb.sqlite" -path data.db.json
```

Use an env var instead of passing credentials on the command line:

```bash
export DATA_MIGRATE_DSN="root:toor@tcp(localhost:3306)/mysqldb"
data-migrate -path data.db.json
```

## Row error handling

- With `-tx=true` (the default): any row error aborts the run and rolls back
  the transaction.
- With `-tx=false`: row errors are logged and seeding continues. A failing
  batch is retried one row at a time so a single bad row doesn't discard the
  rest of a good batch.

An interrupt (Ctrl+C / SIGTERM) cancels in-flight work and rolls back
cleanly, same as a row error under `-tx=true`.

## Development

```bash
make build            # build to bin/data-migrate
make test             # unit tests (no external services needed)
make test-integration # + MySQL/Postgres/SQLite end-to-end tests
make lint             # golangci-lint
```

`make test-integration` needs `DATA_MIGRATE_TEST_MYSQL_DSN` and
`DATA_MIGRATE_TEST_POSTGRES_DSN` pointing at real (e.g. Dockerized)
databases; the SQLite case needs no service. CI runs all of this on every
push via [.github/workflows/ci.yml](.github/workflows/ci.yml).
