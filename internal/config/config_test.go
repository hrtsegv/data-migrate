package config

import (
	"bytes"
	"errors"
	"flag"
	"testing"
)

func TestParseValid(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "root:toor@tcp(localhost:3306)/db", "-path", "seed.json"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Driver != "mysql" || cfg.DSN == "" || cfg.Path == "" || !cfg.UseTx {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseMissingRequired(t *testing.T) {
	if _, err := Parse([]string{"-dsn", "x"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error when -path is missing")
	}
	if _, err := Parse(nil, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error when -dsn and -path are missing")
	}
}

func TestParseUnsupportedDriver(t *testing.T) {
	_, err := Parse([]string{"-dsn", "x", "-path", "y", "-driver", "oracle"}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestParseHelp(t *testing.T) {
	_, err := Parse([]string{"-h"}, &bytes.Buffer{})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
}

func TestParseTxDisabled(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-tx=false"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UseTx {
		t.Fatal("expected UseTx to be false")
	}
}
