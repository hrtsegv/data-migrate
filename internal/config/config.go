// Package config parses command-line flags into an explicit Config value,
// with no package-level globals or init-time side effects.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"
)

// Config holds the fully-parsed, validated CLI configuration.
type Config struct {
	Driver    string
	DSN       string
	Path      string
	UseTx     bool
	BatchSize int
	// Timeout bounds the whole seeding operation. Zero means no timeout.
	Timeout time.Duration
}

var validDrivers = map[string]bool{
	"mysql":    true,
	"postgres": true,
	"sqlite":   true,
}

// Parse parses args (typically os.Args[1:]) into a Config. Usage/error text
// is written to output. A flag.ErrHelp error (from -h/-help) should be
// treated as a request to exit 0; any other error means invalid usage.
func Parse(args []string, output io.Writer) (Config, error) {
	fs := flag.NewFlagSet("data-migrate", flag.ContinueOnError)
	fs.SetOutput(output)

	driver := fs.String("driver", "mysql", "database driver: mysql, postgres, or sqlite")
	dsn := fs.String("dsn", "", "data source name, e.g. root:toor@tcp(localhost:3306)/mysqldb")
	path := fs.String("path", "", "path to the json file (or directory of *.db.json files) to insert into the database")
	useTx := fs.Bool("tx", true, "use a transaction to insert into the database")
	batchSize := fs.Int("batch-size", 500, "max rows per multi-row INSERT statement")
	timeout := fs.Duration("timeout", 0, "overall timeout for the seeding operation, e.g. 30s, 5m (0 means no timeout)")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if *dsn == "" || *path == "" {
		fs.Usage()
		return Config{}, errors.New("both -dsn and -path are required")
	}

	if !validDrivers[*driver] {
		return Config{}, fmt.Errorf("unsupported -driver %q: must be mysql, postgres, or sqlite", *driver)
	}

	if *batchSize <= 0 {
		return Config{}, fmt.Errorf("invalid -batch-size %d: must be positive", *batchSize)
	}

	return Config{
		Driver:    *driver,
		DSN:       *dsn,
		Path:      *path,
		UseTx:     *useTx,
		BatchSize: *batchSize,
		Timeout:   *timeout,
	}, nil
}
