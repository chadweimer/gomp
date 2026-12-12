package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"

	"github.com/jmoiron/sqlx"
)

var migrationFilePattern = regexp.MustCompile(`^(\d+)_(.+)\.(up|down)\.sql$`)

type (
	rawMigration struct {
		name string
		sql  map[Direction]string
	}

	migration struct {
		Version uint
		Name    string
		SQL     map[Direction]string
		Hooks   MigrationHooks
	}

	// Runner discovers, validates, and executes database migrations with optional Go hooks.
	Runner struct {
		db         *sqlx.DB
		driverName string
		migrations []migration
	}
)

// NewRunner creates a Runner for the specified database driver using the embedded SQL migrations
// and registered Go migration hooks.
func NewRunner(db *sqlx.DB, driverName string) (*Runner, error) {
	return createRunner(db, driverName, embeddedFiles, registeredHooks)
}

func createRunner(db *sqlx.DB, driverName string, fsys fs.FS, hooks map[hookKey]MigrationHooks) (*Runner, error) {
	if db == nil {
		return nil, errors.New("database handle is required")
	}
	if driverName == "" {
		return nil, errors.New("driver name is required")
	}

	discovered, err := loadMigrations(driverName, fsys, hooks)
	if err != nil {
		return nil, err
	}

	return &Runner{
		db:         db,
		driverName: driverName,
		migrations: discovered,
	}, nil
}

// Up applies all pending migrations from the current version to the latest version.
func (r *Runner) Up(ctx context.Context, deps Deps) error {
	if err := r.ensureSchemaMigrationsTable(ctx); err != nil {
		return err
	}

	current, err := r.currentVersion(ctx)
	if err != nil {
		return err
	}

	maxVersion := r.maxVersion()
	if current > maxVersion {
		return fmt.Errorf("database version %d is newer than latest known migration %d", current, maxVersion)
	}
	if current == maxVersion {
		return ErrNoChange
	}

	for v := current + 1; v <= maxVersion; v++ {
		if err := r.runStep(ctx, r.migrations[v-1], DirectionUp, v, deps); err != nil {
			return err
		}
	}

	return nil
}

// Down rolls back all applied migrations down to version 0.
func (r *Runner) Down(ctx context.Context, deps Deps) error {
	if err := r.ensureSchemaMigrationsTable(ctx); err != nil {
		return err
	}

	current, err := r.currentVersion(ctx)
	if err != nil {
		return err
	}

	maxVersion := r.maxVersion()
	if current > maxVersion {
		return fmt.Errorf("database version %d is newer than latest known migration %d", current, maxVersion)
	}
	if current == 0 {
		return ErrNoChange
	}

	for v := current; v >= 1; v-- {
		if err := r.runStep(ctx, r.migrations[v-1], DirectionDown, v-1, deps); err != nil {
			return err
		}
	}

	return nil
}

// Steps migrates up (positive steps) or down (negative steps) by up to the requested number of migrations.
func (r *Runner) Steps(ctx context.Context, steps int, deps Deps) error {
	if steps == 0 {
		return ErrNoChange
	}

	if err := r.ensureSchemaMigrationsTable(ctx); err != nil {
		return err
	}

	current, err := r.currentVersion(ctx)
	if err != nil {
		return err
	}

	maxVersion := r.maxVersion()
	if current > maxVersion {
		return fmt.Errorf("database version %d is newer than latest known migration %d", current, maxVersion)
	}

	if steps > 0 {
		if current == maxVersion {
			return ErrNoChange
		}
		applied := 0
		for v := current + 1; v <= maxVersion && applied < steps; v++ {
			if err := r.runStep(ctx, r.migrations[v-1], DirectionUp, v, deps); err != nil {
				return err
			}
			applied++
		}
		return nil
	}

	if current == 0 {
		return ErrNoChange
	}
	reverted := 0
	toRevert := -steps
	for v := current; v >= 1 && reverted < toRevert; v-- {
		if err := r.runStep(ctx, r.migrations[v-1], DirectionDown, v-1, deps); err != nil {
			return err
		}
		reverted++
	}
	return nil
}

func (r *Runner) maxVersion() uint {
	return uint(len(r.migrations))
}

func (r *Runner) ensureSchemaMigrationsTable(ctx context.Context) error {
	const stmt = "CREATE TABLE IF NOT EXISTS schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)"
	if _, err := r.db.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("ensuring %s table: %w", DefaultMigrationsTable, err)
	}
	return nil
}

func (r *Runner) currentVersion(ctx context.Context) (uint, error) {
	var row struct {
		Version int64 `db:"version"`
		Dirty   bool  `db:"dirty"`
	}
	err := r.db.GetContext(ctx, &row, "SELECT version, dirty FROM schema_migrations LIMIT 1")
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", DefaultMigrationsTable, err)
	}
	if row.Dirty {
		return 0, fmt.Errorf("%w: version %d", ErrDirty, row.Version)
	}
	if row.Version < 0 {
		return 0, fmt.Errorf("invalid negative migration version %d", row.Version)
	}
	return uint(row.Version), nil
}

func (r *Runner) runStep(ctx context.Context, m migration, dir Direction, nextVersion uint, deps Deps) (retErr error) {
	slog.InfoContext(ctx, "Running database migration",
		"driver", r.driverName,
		"version", m.Version,
		"name", m.Name,
		"direction", dir)

	var tx *sqlx.Tx
	var err error

	if m.Hooks[dir].DisableForeignKeys && r.driverName == "sqlite" {
		conn, connErr := r.db.Connx(ctx)
		if connErr != nil {
			return fmt.Errorf("acquiring connection for migration %d (%s): %w", m.Version, dir, connErr)
		}
		defer func() {
			if closeErr := conn.Close(); closeErr != nil && retErr == nil {
				retErr = fmt.Errorf("closing connection after migration %d (%s): %w", m.Version, dir, closeErr)
			}
		}()

		var fkEnabled int
		if fkErr := conn.GetContext(ctx, &fkEnabled, "PRAGMA foreign_keys"); fkErr != nil {
			return fmt.Errorf("reading sqlite foreign_keys pragma for migration %d (%s): %w", m.Version, dir, fkErr)
		}
		if fkEnabled != 0 {
			if _, fkErr := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); fkErr != nil {
				return fmt.Errorf("disabling sqlite foreign_keys for migration %d (%s): %w", m.Version, dir, fkErr)
			}
			defer func() {
				if _, fkErr := conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON"); fkErr != nil && retErr == nil {
					retErr = fmt.Errorf("re-enabling sqlite foreign_keys after migration %d (%s): %w", m.Version, dir, fkErr)
				}
			}()
		}

		tx, err = conn.BeginTxx(ctx, nil)
	} else {
		tx, err = r.db.BeginTxx(ctx, nil)
	}
	if err != nil {
		return fmt.Errorf("starting transaction for migration %d (%s): %w", m.Version, dir, err)
	}

	defer func() {
		if recv := recover(); recv != nil {
			_ = tx.Rollback()
			panic(recv)
		}
	}()

	return r.runStepTx(ctx, tx, m, dir, deps, nextVersion)
}

func (r *Runner) runStepTx(ctx context.Context, tx *sqlx.Tx, m migration, dir Direction, deps Deps, nextVersion uint) error {
	mc := MigrationContext{
		Tx:         tx,
		DriverName: r.driverName,
		Version:    m.Version,
		Direction:  dir,
		Files:      deps.Files,
		Data:       make(map[string]any),
	}
	dirHooks := m.Hooks[dir]
	sqlText := m.SQL[dir]

	if dirHooks.Before != nil {
		if err := dirHooks.Before(ctx, mc); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d (%s %s) before hook: %w", m.Version, m.Name, dir, err)
		}
	}

	if _, err := tx.ExecContext(ctx, sqlText); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migration %d (%s %s) sql: %w", m.Version, m.Name, dir, err)
	}

	if dirHooks.After != nil {
		if err := dirHooks.After(ctx, mc); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d (%s %s) after hook: %w", m.Version, m.Name, dir, err)
		}
	}

	if err := updateSchemaVersion(ctx, tx, nextVersion); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migration %d (%s %s) updating %s: %w", m.Version, m.Name, dir, DefaultMigrationsTable, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migration %d (%s %s) commit: %w", m.Version, m.Name, dir, err)
	}

	return nil
}

func updateSchemaVersion(ctx context.Context, tx *sqlx.Tx, version uint) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM schema_migrations"); err != nil {
		return err
	}
	if version == 0 {
		return nil
	}
	if uint64(version) > math.MaxInt64 {
		return fmt.Errorf("migration version %d overflows int64", version)
	}
	stmt := tx.Rebind("INSERT INTO schema_migrations (version, dirty) VALUES (?, ?)")
	_, err := tx.ExecContext(ctx, stmt, int64(version), false)
	return err
}

func loadMigrations(driverName string, fsys fs.FS, hooks map[hookKey]MigrationHooks) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, driverName)
	if err != nil {
		return nil, fmt.Errorf("reading migrations directory for %s: %w", driverName, err)
	}

	byVersion := make(map[uint]*rawMigration)
	for _, entry := range entries {
		if err := loadMigration(entry, driverName, fsys, byVersion); err != nil {
			return nil, err
		}
	}

	versions := slices.Sorted(maps.Keys(byVersion))
	result := make([]migration, 0, len(versions))
	for i, version := range versions {
		expectedVersion := uint(i + 1)
		if version != expectedVersion {
			return nil, fmt.Errorf("non-contiguous migration version for %s: expected %d, found %d", driverName, expectedVersion, version)
		}

		raw := byVersion[version]
		if _, exists := raw.sql[DirectionUp]; !exists {
			return nil, fmt.Errorf("missing up migration for %s version %d (%s)", driverName, version, raw.name)
		}
		if _, exists := raw.sql[DirectionDown]; !exists {
			return nil, fmt.Errorf("missing down migration for %s version %d (%s)", driverName, version, raw.name)
		}

		result = append(result, migration{
			Version: version,
			Name:    raw.name,
			SQL:     raw.sql,
			Hooks:   hooks[hookKey{driverName: driverName, version: version}],
		})
	}

	for key := range hooks {
		if key.driverName != driverName {
			continue
		}
		if _, exists := byVersion[key.version]; !exists {
			return nil, fmt.Errorf("registered migration hooks for %s version %d do not match any SQL migration", driverName, key.version)
		}
	}

	return result, nil
}

func loadMigration(entry fs.DirEntry, driverName string, fsys fs.FS, byVersion map[uint]*rawMigration) error {
	if entry.IsDir() {
		return nil
	}
	fileName := entry.Name()
	matches := migrationFilePattern.FindStringSubmatch(fileName)
	if matches == nil {
		return fmt.Errorf("invalid migration filename %q in %s", fileName, driverName)
	}

	parsedVersion, parseErr := strconv.ParseUint(matches[1], 10, 64)
	if parseErr != nil || parsedVersion == 0 || parsedVersion > math.MaxUint {
		return fmt.Errorf("invalid migration version in filename %q", fileName)
	}
	version := uint(parsedVersion)
	name := matches[2]
	direction := matches[3]

	content, readErr := fs.ReadFile(fsys, path.Join(driverName, fileName))
	if readErr != nil {
		return fmt.Errorf("reading migration file %q: %w", fileName, readErr)
	}

	m, exists := byVersion[version]
	if !exists {
		m = &rawMigration{name: name, sql: make(map[Direction]string)}
		byVersion[version] = m
	} else if m.name != name {
		return fmt.Errorf("mismatched migration names for %s version %d: %q vs %q", driverName, version, m.name, name)
	}

	switch direction {
	case string(DirectionUp), string(DirectionDown):
		dir := Direction(direction)
		if _, exists := m.sql[dir]; exists {
			return fmt.Errorf("duplicate %s migration for %s version %d", dir, driverName, version)
		}
		m.sql[dir] = string(content)
	default:
		return fmt.Errorf("unexpected migration direction %q in %q", direction, fileName)
	}
	return nil
}
