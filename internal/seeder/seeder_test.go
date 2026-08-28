package seeder

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
)

var errDuplicate = errors.New("duplicate entry")

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// newTestLogger returns a Logger that writes to an in-memory buffer, so
// tests can assert on what was logged instead of stderr text.
func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestCollectFilesSingleFile(t *testing.T) {
	dir := t.TempDir()
	p := writeTempFile(t, dir, "seed.json", `{}`)

	files, err := collectFiles(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != p {
		t.Fatalf("got %v", files)
	}
}

func TestCollectFilesDirectory(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "a.db.json", `{}`)
	writeTempFile(t, dir, "b.db.json", `{}`)
	writeTempFile(t, dir, "ignored.json", `{}`)

	files, err := collectFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("got %v, want 2 .db.json files", files)
	}
}

func TestRunBatchesConsecutiveSameShapeRowsWithTx(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{
		"users": [
			{"username": "john_doe", "age": 25},
			{"username": "jane_smith", "age": 30}
		]
	}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectBegin()
	mock.ExpectPrepare("INSERT INTO `users`").
		ExpectExec().
		WithArgs(float64(25), "john_doe", float64(30), "jane_smith").
		WillReturnResult(sqlmock.NewResult(1, 2))
	mock.ExpectCommit()

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	if err := Run(context.Background(), Options{UseTx: true}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunReusesPreparedStatementAcrossBatches(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{
		"users": [
			{"username": "a"}, {"username": "b"}, {"username": "c"}, {"username": "d"}
		]
	}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	prep := mock.ExpectPrepare("INSERT INTO `users`")
	prep.ExpectExec().WithArgs("a", "b").WillReturnResult(sqlmock.NewResult(1, 2))
	prep.ExpectExec().WithArgs("c", "d").WillReturnResult(sqlmock.NewResult(2, 2))

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	if err := Run(context.Background(), Options{UseTx: false, BatchSize: 2}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunRollsBackOnRowErrorWithTx(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{"users": {"bad; drop table users;--": 1}}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectBegin()
	mock.ExpectRollback()

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	if err := Run(context.Background(), Options{UseTx: true}, dia, d, seedFile); err == nil {
		t.Fatal("expected error from malicious column name")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunFallsBackToPerRowOnBatchFailureWithoutTx(t *testing.T) {
	dir := t.TempDir()
	// Same shape ("username" only) so both rows are sent as one batch; the
	// batch as a whole fails, so Run must retry row by row so the second
	// (good) row still gets inserted and only the first is reported.
	seedFile := writeTempFile(t, dir, "seed.json", `{
		"users": [
			{"username": "dup"},
			{"username": "ok"}
		]
	}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	batchPrep := mock.ExpectPrepare("INSERT INTO `users`")
	batchPrep.ExpectExec().WithArgs("dup", "ok").WillReturnError(errDuplicate)

	rowPrep := mock.ExpectPrepare("INSERT INTO `users`")
	rowPrep.ExpectExec().WithArgs("dup").WillReturnError(errDuplicate)
	rowPrep.ExpectExec().WithArgs("ok").WillReturnResult(sqlmock.NewResult(1, 1))

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	logger, logs := newTestLogger()
	if err := Run(context.Background(), Options{UseTx: false, Logger: logger}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if logs.Len() == 0 {
		t.Fatal("expected the duplicate row's error to be logged")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunContinuesOnRowErrorWithoutTx(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{
		"users": [
			{"bad; drop table users;--": 1},
			{"username": "ok"}
		]
	}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectPrepare("INSERT INTO `users`").
		ExpectExec().WithArgs("ok").WillReturnResult(sqlmock.NewResult(1, 1))

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	logger, logs := newTestLogger()
	if err := Run(context.Background(), Options{UseTx: false, Logger: logger}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if logs.Len() == 0 {
		t.Fatal("expected the bad row's error to be logged")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunDryRunNeedsNoDatabase(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{
		"users": [
			{"username": "john_doe", "age": 25}
		]
	}`)

	dia, _ := dialect.For("mysql")
	var out bytes.Buffer

	// database is nil: dry-run must never touch it.
	if err := Run(context.Background(), Options{UseTx: true, DryRun: true, Stdout: &out}, dia, nil, seedFile); err != nil {
		t.Fatal(err)
	}

	want := "INSERT INTO `users` (`age`, `username`) VALUES (?, ?); -- [25 john_doe]\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestRunUpsertMySQL(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{"users": {"username": "john_doe"}}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectPrepare("INSERT INTO `users`.*ON DUPLICATE KEY UPDATE").
		ExpectExec().WithArgs("john_doe").WillReturnResult(sqlmock.NewResult(1, 1))

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	if err := Run(context.Background(), Options{UseTx: false, Upsert: true}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunUpsertPostgresRequiresConflictColumns(t *testing.T) {
	dir := t.TempDir()
	seedFile := writeTempFile(t, dir, "seed.json", `{"users": {"username": "john_doe"}}`)

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	dia, _ := dialect.For("postgres")
	d := &db.DB{DB: mockDB}

	logger, _ := newTestLogger()
	if err := Run(context.Background(), Options{UseTx: false, Upsert: true, Logger: logger}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
