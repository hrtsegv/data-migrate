package config

import (
	"bytes"
	"errors"
	"flag"
	"testing"
	"time"
)

func TestParseValid(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "root:toor@tcp(localhost:3306)/db", "-path", "seed.json"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Driver != "mysql" || cfg.DSN == "" || cfg.Path == "" || !cfg.UseTx {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.BatchSize != 500 {
		t.Fatalf("BatchSize = %d, want default 500", cfg.BatchSize)
	}
	if cfg.Timeout != 0 {
		t.Fatalf("Timeout = %v, want default 0", cfg.Timeout)
	}
}

func TestParseBatchSizeAndTimeout(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-batch-size", "50", "-timeout", "30s"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BatchSize != 50 {
		t.Fatalf("BatchSize = %d, want 50", cfg.BatchSize)
	}
	if cfg.Timeout != 30*time.Second {
		t.Fatalf("Timeout = %v, want 30s", cfg.Timeout)
	}
}

func TestParseInvalidBatchSize(t *testing.T) {
	if _, err := Parse([]string{"-dsn", "x", "-path", "y", "-batch-size", "0"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for non-positive -batch-size")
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
