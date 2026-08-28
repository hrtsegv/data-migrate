// Command data-migrate seeds a database from JSON files. Each top-level key
// in the JSON is a table name; its value (object or array of objects)
// becomes row(s) inserted via a generated INSERT statement.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"data-migrate/internal/config"
	"data-migrate/internal/db"
	"data-migrate/internal/dialect"
	"data-migrate/internal/seeder"
)

func main() {
	cfg, err := config.Parse(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
		os.Exit(2)
	}

	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
		os.Exit(1)
	}
	fmt.Println("insertion completed!")
}

func run(cfg config.Config) error {
	dia, err := dialect.For(cfg.Driver)
	if err != nil {
		return err
	}

	database, err := db.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return err
	}
	defer database.Close()

	ctx := context.Background()
	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}

	opts := seeder.Options{UseTx: cfg.UseTx, BatchSize: cfg.BatchSize}
	return seeder.Run(ctx, opts, dia, database, cfg.Path)
}
