// Command data-migrate seeds a database from JSON files. Each top-level key
// in the JSON is a table name; its value (object or array of objects)
// becomes row(s) inserted via a generated INSERT statement.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"data-migrate/internal/config"
	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
	"data-migrate/internal/seeder"
)

// version is overridden at release build time via
// -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	cfg, err := config.Parse(os.Args[1:], os.Stderr, os.Getenv)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		if errors.Is(err, config.ErrVersion) {
			fmt.Println(version)
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
		os.Exit(2)
	}

	level := slog.LevelWarn
	if cfg.Verbose {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	if err := run(cfg, logger); err != nil {
		if errors.Is(err, context.Canceled) {
			logger.Warn("interrupted, rolled back")
			os.Exit(130)
		}
		logger.Error("seeding failed", "error", err)
		os.Exit(1)
	}
	fmt.Println("insertion completed!")
}

func run(cfg config.Config, logger *slog.Logger) error {
	dia, err := dialect.For(cfg.Driver)
	if err != nil {
		return err
	}

	var database *db.DB
	if !cfg.DryRun {
		database, err = db.Open(cfg.Driver, cfg.DSN)
		if err != nil {
			return err
		}
		defer database.Close()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}

	opts := seeder.Options{
		UseTx:           cfg.UseTx,
		BatchSize:       cfg.BatchSize,
		DryRun:          cfg.DryRun,
		Upsert:          cfg.Upsert,
		ConflictColumns: cfg.ConflictColumns,
		Logger:          logger,
	}
	return seeder.Run(ctx, opts, dia, database, cfg.Path)
}
