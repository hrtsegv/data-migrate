package seeder

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
)

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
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

func TestRunInsertsRowsWithTx(t *testing.T) {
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
	mock.ExpectExec("INSERT INTO `users`").WithArgs(float64(25), "john_doe").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO `users`").WithArgs(float64(30), "jane_smith").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectCommit()

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	if err := Run(Options{UseTx: true}, dia, d, seedFile); err != nil {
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

	if err := Run(Options{UseTx: true}, dia, d, seedFile); err == nil {
		t.Fatal("expected error from malicious column name")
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

	mock.ExpectExec("INSERT INTO `users`").WithArgs("ok").WillReturnResult(sqlmock.NewResult(1, 1))

	dia, _ := dialect.For("mysql")
	d := &db.DB{DB: mockDB}

	var stderr bytes.Buffer
	if err := Run(Options{UseTx: false, Stderr: &stderr}, dia, d, seedFile); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() == 0 {
		t.Fatal("expected the bad row's error to be logged to stderr")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
