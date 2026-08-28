// Package config parses command-line flags into an explicit Config value,
// with no package-level globals or init-time side effects.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

// Config holds the fully-parsed, validated CLI configuration.
type Config struct {
	Driver          string
	DSN             string
	Path            string
	UseTx           bool
	BatchSize       int
	DryRun          bool
	Upsert          bool
	ConflictColumns []string
	Verbose         bool
	// Timeout bounds the whole seeding operation. Zero means no timeout.
	Timeout time.Duration
}

// ErrVersion is returned by Parse when -version was given: the caller
// should print the program's version and exit 0, same as flag.ErrHelp.
var ErrVersion = errors.New("version requested")

var validDrivers = map[string]bool{
	"mysql":    true,
	"postgres": true,
	"sqlite":   true,
}

const dsnEnvVar = "DATA_MIGRATE_DSN"

// Parse parses args (typically os.Args[1:]) into a Config. Usage/error text
// is written to output. getenv resolves DATA_MIGRATE_DSN when -dsn is unset
// (pass os.Getenv in production; a fake in tests). A flag.ErrHelp or
// ErrVersion error should be treated as a request to exit 0; any other
// error means invalid usage.
func Parse(args []string, output io.Writer, getenv func(string) string) (Config, error) {
	fs := flag.NewFlagSet("data-migrate", flag.ContinueOnError)
	fs.SetOutput(output)

	driver := fs.String("driver", "mysql", "database driver: mysql, postgres, or sqlite")
	dsn := fs.String("dsn", "", "data source name, e.g. root:toor@tcp(localhost:3306)/mysqldb (falls back to the "+dsnEnvVar+" env var)")
	path := fs.String("path", "", "path to the json file (or directory of *.db.json files) to insert into the database")
	useTx := fs.Bool("tx", true, "use a transaction to insert into the database")
	batchSize := fs.Int("batch-size", 500, "max rows per multi-row INSERT statement")
	timeout := fs.Duration("timeout", 0, "overall timeout for the seeding operation, e.g. 30s, 5m (0 means no timeout)")
	dryRun := fs.Bool("dry-run", false, "print the generated SQL instead of executing it; no database connection is needed")
	upsert := fs.Bool("upsert", false, "insert-or-update instead of a plain insert")
	conflictColumnsFlag := fs.String("conflict-columns", "", "comma-separated unique/primary key columns identifying a conflicting row, required by -upsert on postgres/sqlite (ignored on mysql)")
	verbose := fs.Bool("verbose", false, "log per-file/per-batch progress in addition to errors")
	showVersion := fs.Bool("version", false, "print the version and exit")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if *showVersion {
		return Config{}, ErrVersion
	}

	resolvedDSN := *dsn
	if resolvedDSN == "" && getenv != nil {
		resolvedDSN = getenv(dsnEnvVar)
	}

	if *path == "" {
		fs.Usage()
		return Config{}, errors.New("-path is required")
	}

	if !*dryRun && resolvedDSN == "" {
		fs.Usage()
		return Config{}, fmt.Errorf("-dsn (or %s) is required unless -dry-run is set", dsnEnvVar)
	}

	if !validDrivers[*driver] {
		return Config{}, fmt.Errorf("unsupported -driver %q: must be mysql, postgres, or sqlite", *driver)
	}

	if *batchSize <= 0 {
		return Config{}, fmt.Errorf("invalid -batch-size %d: must be positive", *batchSize)
	}

	var conflictColumns []string
	for _, c := range strings.Split(*conflictColumnsFlag, ",") {
		if c = strings.TrimSpace(c); c != "" {
			conflictColumns = append(conflictColumns, c)
		}
	}

	return Config{
		Driver:          *driver,
		DSN:             resolvedDSN,
		Path:            *path,
		UseTx:           *useTx,
		BatchSize:       *batchSize,
		DryRun:          *dryRun,
		Upsert:          *upsert,
		ConflictColumns: conflictColumns,
		Verbose:         *verbose,
		Timeout:         *timeout,
	}, nil
}
