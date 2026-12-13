package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/chadweimer/gomp/fileaccess"
	"github.com/jmoiron/sqlx"
)

type (
	// Direction represents the direction of a database migration.
	Direction string

	// Deps holds optional external dependencies passed into Go migration hooks.
	Deps struct {
		Files fileaccess.Driver
	}

	// MigrationContext provides the active transaction, metadata, dependencies, and
	// per-migration state shared between Before and After Go hooks.
	MigrationContext struct {
		Tx         *sqlx.Tx
		DriverName string
		Version    uint
		Direction  Direction
		Files      fileaccess.Driver
		Data       map[string]any
	}

	// MigrationFunc is a Go function executed inside the database transaction of a migration.
	MigrationFunc func(ctx context.Context, mc MigrationContext) error

	// DirectionHooks defines optional Go hooks and options for a single migration direction.
	DirectionHooks struct {
		// Before runs inside the migration transaction before the SQL script executes.
		Before MigrationFunc

		// After runs inside the migration transaction after the SQL script executes.
		After MigrationFunc

		// DisableForeignKeys temporarily disables SQLite foreign key enforcement
		// outside the migration transaction on the same connection (used for table rebuilds).
		DisableForeignKeys bool
	}

	// MigrationHooks defines optional Go hooks for the up and down directions of a migration.
	MigrationHooks map[Direction]DirectionHooks

	hookKey struct {
		driverName string
		version    uint
	}
)

var (
	//go:embed postgres/*.sql sqlite/*.sql
	embeddedFiles embed.FS

	// ErrNoChange indicates that the database is already at the target migration version.
	ErrNoChange = errors.New("no migration change")

	// ErrDirty indicates that the database was left in a dirty state from a previously failed migration.
	ErrDirty = errors.New("database is in a dirty migration state")

	registeredHooks = make(map[hookKey]MigrationHooks)
)

const (
	// DefaultMigrationsTable is the database table used to track the current schema migration version.
	DefaultMigrationsTable = "schema_migrations"

	// DirectionUp indicates an upward (forward) migration.
	DirectionUp Direction = "up"

	// DirectionDown indicates a downward (rollback) migration.
	DirectionDown Direction = "down"
)

func registerHooks(driverName string, version uint, hooks MigrationHooks) {
	key := hookKey{driverName: driverName, version: version}
	if _, exists := registeredHooks[key]; exists {
		panic(fmt.Sprintf("duplicate migration hooks registered for %s version %d", driverName, version))
	}
	registeredHooks[key] = hooks
}
