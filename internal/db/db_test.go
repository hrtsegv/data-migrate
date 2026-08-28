package db

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestOpenUnsupportedDriver(t *testing.T) {
	if _, err := Open("oracle", "dsn"); err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestInsert(t *testing.T) {
	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectExec("INSERT INTO `users`").
		WithArgs("john_doe").
		WillReturnResult(sqlmock.NewResult(1, 1))

	d := &DB{DB: mockDB}
	if err := d.Insert("INSERT INTO `users` (`username`) VALUES (?);", "john_doe"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTxInsert(t *testing.T) {
	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer mockDB.Close()

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `users`").
		WithArgs("jane_smith").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	d := &DB{DB: mockDB}
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.TxInsert(tx, "INSERT INTO `users` (`username`) VALUES (?);", "jane_smith"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
