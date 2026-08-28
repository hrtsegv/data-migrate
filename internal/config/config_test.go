package config

import (
	"bytes"
	"errors"
	"flag"
	"testing"
	"time"
)

func noEnv(string) string { return "" }

func TestParseValid(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "root:toor@tcp(localhost:3306)/db", "-path", "seed.json"}, &bytes.Buffer{}, noEnv)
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
	if cfg.DryRun || cfg.Upsert || cfg.Verbose {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseBatchSizeAndTimeout(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-batch-size", "50", "-timeout", "30s"}, &bytes.Buffer{}, noEnv)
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
	if _, err := Parse([]string{"-dsn", "x", "-path", "y", "-batch-size", "0"}, &bytes.Buffer{}, noEnv); err == nil {
		t.Fatal("expected error for non-positive -batch-size")
	}
}

func TestParseMissingRequired(t *testing.T) {
	if _, err := Parse([]string{"-dsn", "x"}, &bytes.Buffer{}, noEnv); err == nil {
		t.Fatal("expected error when -path is missing")
	}
	if _, err := Parse(nil, &bytes.Buffer{}, noEnv); err == nil {
		t.Fatal("expected error when -dsn and -path are missing")
	}
}

func TestParseUnsupportedDriver(t *testing.T) {
	_, err := Parse([]string{"-dsn", "x", "-path", "y", "-driver", "oracle"}, &bytes.Buffer{}, noEnv)
	if err == nil {
		t.Fatal("expected error for unsupported driver")
	}
}

func TestParseHelp(t *testing.T) {
	_, err := Parse([]string{"-h"}, &bytes.Buffer{}, noEnv)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
}

func TestParseVersion(t *testing.T) {
	_, err := Parse([]string{"-version"}, &bytes.Buffer{}, noEnv)
	if !errors.Is(err, ErrVersion) {
		t.Fatalf("expected ErrVersion, got %v", err)
	}
}

func TestParseTxDisabled(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-tx=false"}, &bytes.Buffer{}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UseTx {
		t.Fatal("expected UseTx to be false")
	}
}

func TestParseDSNFallsBackToEnv(t *testing.T) {
	getenv := func(key string) string {
		if key == "DATA_MIGRATE_DSN" {
			return "env-dsn"
		}
		return ""
	}
	cfg, err := Parse([]string{"-path", "y"}, &bytes.Buffer{}, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DSN != "env-dsn" {
		t.Fatalf("DSN = %q, want env-dsn", cfg.DSN)
	}
}

func TestParseFlagDSNTakesPrecedenceOverEnv(t *testing.T) {
	getenv := func(string) string { return "env-dsn" }
	cfg, err := Parse([]string{"-dsn", "flag-dsn", "-path", "y"}, &bytes.Buffer{}, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DSN != "flag-dsn" {
		t.Fatalf("DSN = %q, want flag-dsn", cfg.DSN)
	}
}

func TestParseDryRunDoesNotRequireDSN(t *testing.T) {
	cfg, err := Parse([]string{"-path", "y", "-dry-run"}, &bytes.Buffer{}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DryRun {
		t.Fatal("expected DryRun to be true")
	}
}

func TestParseMissingDSNWithoutDryRun(t *testing.T) {
	if _, err := Parse([]string{"-path", "y"}, &bytes.Buffer{}, noEnv); err == nil {
		t.Fatal("expected error when -dsn is missing and -dry-run is not set")
	}
}

func TestParseConflictColumns(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-upsert", "-conflict-columns", "username, email"}, &bytes.Buffer{}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Upsert {
		t.Fatal("expected Upsert to be true")
	}
	if len(cfg.ConflictColumns) != 2 || cfg.ConflictColumns[0] != "username" || cfg.ConflictColumns[1] != "email" {
		t.Fatalf("ConflictColumns = %v", cfg.ConflictColumns)
	}
}

func TestParseVerbose(t *testing.T) {
	cfg, err := Parse([]string{"-dsn", "x", "-path", "y", "-verbose"}, &bytes.Buffer{}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Verbose {
		t.Fatal("expected Verbose to be true")
	}
}
