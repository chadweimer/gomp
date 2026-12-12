package migrations

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/chadweimer/gomp/fileaccess"
	"github.com/jmoiron/sqlx"

	_ "modernc.org/sqlite"
)

func openTestSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)"
	db, err := sqlx.Connect("sqlite", dsn)
	if err != nil {
		t.Fatalf("failed to open sqlite test database: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func Test_embeddedMigrations_Validation(t *testing.T) {
	drivers := []struct {
		name       string
		minVersion int
	}{
		{name: "postgres", minVersion: 28},
		{name: "sqlite", minVersion: 11},
	}

	for _, d := range drivers {
		t.Run(d.name, func(t *testing.T) {
			loaded, err := loadMigrations(d.name, embeddedFiles, registeredHooks)
			if err != nil {
				t.Fatalf("loadMigrations(%q) returned error: %v", d.name, err)
			}
			if len(loaded) < d.minVersion {
				t.Fatalf("expected at least %d migrations for %s, got %d", d.minVersion, d.name, len(loaded))
			}

			for _, m := range loaded {
				for dir, sqlText := range m.SQL {
					trimmed := strings.TrimSpace(sqlText)
					firstLine := strings.Split(trimmed, "\n")[0]
					if strings.EqualFold(strings.TrimSpace(firstLine), "BEGIN;") || strings.EqualFold(strings.TrimSpace(firstLine), "BEGIN:") {
						t.Errorf("%s migration %d (%s %s) still begins with explicit transaction statement %q", d.name, m.Version, m.Name, dir, firstLine)
					}
					if strings.Contains(strings.ToUpper(trimmed), "PRAGMA FOREIGN_KEYS") {
						t.Errorf("%s migration %d (%s %s) should use DirectionHooks.DisableForeignKeys instead of PRAGMA foreign_keys", d.name, m.Version, m.Name, dir)
					}
				}
			}
		})
	}
}

func Test_sqlite_FullMigrationRoundTrip(t *testing.T) {
	db := openTestSQLite(t)
	fsDriver, err := fileaccess.CreateDriver(fileaccess.FilesConfig{Path: t.TempDir()})
	if err != nil {
		t.Fatalf("CreateDriver() error: %v", err)
	}
	deps := Deps{Files: fsDriver}

	runner, err := NewRunner(db, "sqlite")
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}

	ctx := t.Context()

	// Migrate all the way up
	if err := runner.Up(ctx, deps); err != nil {
		t.Fatalf("Up() error: %v", err)
	}

	// Verify foreign_keys pragma is still enabled after sqlite migration 7
	var fkEnabled int
	if err := db.GetContext(ctx, &fkEnabled, "PRAGMA foreign_keys"); err != nil {
		t.Fatalf("reading PRAGMA foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Errorf("expected PRAGMA foreign_keys = 1 after migrations, got %d", fkEnabled)
	}

	// Second Up should return ErrNoChange
	if err := runner.Up(ctx, deps); !errors.Is(err, ErrNoChange) {
		t.Errorf("second Up() = %v, want ErrNoChange", err)
	}

	// Migrate all the way down
	if err := runner.Down(ctx, deps); err != nil {
		t.Fatalf("Down() error: %v", err)
	}

	// Second Down should return ErrNoChange
	if err := runner.Down(ctx, deps); !errors.Is(err, ErrNoChange) {
		t.Errorf("second Down() = %v, want ErrNoChange", err)
	}

	// Migrate all the way up again
	if err := runner.Up(ctx, deps); err != nil {
		t.Fatalf("second full Up() error: %v", err)
	}
}

func Test_Runner_Steps(t *testing.T) {
	db := openTestSQLite(t)
	fsys := fstest.MapFS{
		"sqlite/0001_first.up.sql":    {Data: []byte("CREATE TABLE t1 (id INTEGER PRIMARY KEY);")},
		"sqlite/0001_first.down.sql":  {Data: []byte("DROP TABLE t1;")},
		"sqlite/0002_second.up.sql":   {Data: []byte("CREATE TABLE t2 (id INTEGER PRIMARY KEY);")},
		"sqlite/0002_second.down.sql": {Data: []byte("DROP TABLE t2;")},
		"sqlite/0003_third.up.sql":    {Data: []byte("CREATE TABLE t3 (id INTEGER PRIMARY KEY);")},
		"sqlite/0003_third.down.sql":  {Data: []byte("DROP TABLE t3;")},
	}

	runner, err := createRunner(db, "sqlite", fsys, nil)
	if err != nil {
		t.Fatalf("createRunner() error: %v", err)
	}

	ctx := t.Context()

	if err := runner.Steps(ctx, 0, Deps{}); !errors.Is(err, ErrNoChange) {
		t.Fatalf("Steps(0) = %v, want ErrNoChange", err)
	}
	if err := runner.Steps(ctx, -1, Deps{}); !errors.Is(err, ErrNoChange) {
		t.Fatalf("Steps(-1) at v0 = %v, want ErrNoChange", err)
	}

	if err := runner.Steps(ctx, 2, Deps{}); err != nil {
		t.Fatalf("Steps(2) error: %v", err)
	}
	assertCurrentVersion(t, db, 2)

	// Clamps to max version (3)
	if err := runner.Steps(ctx, 5, Deps{}); err != nil {
		t.Fatalf("Steps(5) error: %v", err)
	}
	assertCurrentVersion(t, db, 3)

	if err := runner.Steps(ctx, 1, Deps{}); !errors.Is(err, ErrNoChange) {
		t.Fatalf("Steps(1) at max = %v, want ErrNoChange", err)
	}

	if err := runner.Steps(ctx, -2, Deps{}); err != nil {
		t.Fatalf("Steps(-2) error: %v", err)
	}
	assertCurrentVersion(t, db, 1)

	// Clamps to 0
	if err := runner.Steps(ctx, -5, Deps{}); err != nil {
		t.Fatalf("Steps(-5) error: %v", err)
	}
	assertCurrentVersion(t, db, 0)
}

func Test_Runner_HooksOrderingAndSharedState(t *testing.T) {
	db := openTestSQLite(t)
	fsys := fstest.MapFS{
		"sqlite/0001_items.up.sql":   {Data: []byte("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT NOT NULL); INSERT INTO items (id, val) VALUES (1, 'seed');")},
		"sqlite/0001_items.down.sql": {Data: []byte("DROP TABLE items;")},
		"sqlite/0002_transform.up.sql": {
			Data: []byte("ALTER TABLE items ADD COLUMN extra TEXT NOT NULL DEFAULT '';"),
		},
		"sqlite/0002_transform.down.sql": {
			Data: []byte("ALTER TABLE items DROP COLUMN extra;"),
		},
		"sqlite/0003_optional_hooks.up.sql":   {Data: []byte("SELECT 1;")},
		"sqlite/0003_optional_hooks.down.sql": {Data: []byte("SELECT 1;")},
	}

	var events []string
	hooks := map[hookKey]MigrationHooks{
		{driverName: "sqlite", version: 2}: {
			DirectionUp: DirectionHooks{
				Before: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v2.up.before")
					if mc.DriverName != "sqlite" || mc.Version != 2 || mc.Direction != DirectionUp {
						t.Errorf("unexpected MigrationContext: %+v", mc)
					}
					var val string
					if err := mc.Tx.GetContext(ctx, &val, "SELECT val FROM items WHERE id = 1"); err != nil {
						return err
					}
					mc.Data["origVal"] = val
					return nil
				},
				After: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v2.up.after")
					orig, ok := mc.Data["origVal"].(string)
					if !ok {
						return errors.New("missing origVal in mc.Data")
					}
					_, err := mc.Tx.ExecContext(ctx, "UPDATE items SET extra = ? WHERE id = 1", orig+"-extra")
					return err
				},
			},
			DirectionDown: DirectionHooks{
				Before: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v2.down.before")
					var extra string
					if err := mc.Tx.GetContext(ctx, &extra, "SELECT extra FROM items WHERE id = 1"); err != nil {
						return err
					}
					mc.Data["capturedExtra"] = extra
					return nil
				},
				After: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v2.down.after")
					captured, ok := mc.Data["capturedExtra"].(string)
					if !ok {
						return errors.New("missing capturedExtra in mc.Data")
					}
					_, err := mc.Tx.ExecContext(ctx, "UPDATE items SET val = ? WHERE id = 1", captured+"-reverted")
					return err
				},
			},
		},
		{driverName: "sqlite", version: 3}: {
			DirectionUp: DirectionHooks{
				After: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v3.up.after")
					_, err := mc.Tx.ExecContext(ctx, "INSERT INTO items (id, val, extra) VALUES (2, 'from-go', 'ok')")
					return err
				},
			},
			DirectionDown: DirectionHooks{
				Before: func(ctx context.Context, mc MigrationContext) error {
					events = append(events, "v3.down.before")
					_, err := mc.Tx.ExecContext(ctx, "DELETE FROM items WHERE id = 2")
					return err
				},
			},
		},
	}

	runner, err := createRunner(db, "sqlite", fsys, hooks)
	if err != nil {
		t.Fatalf("createRunner() error: %v", err)
	}

	ctx := t.Context()
	if err := runner.Up(ctx, Deps{}); err != nil {
		t.Fatalf("Up() error: %v", err)
	}

	var extra string
	if err := db.GetContext(ctx, &extra, "SELECT extra FROM items WHERE id = 1"); err != nil {
		t.Fatalf("reading extra: %v", err)
	}
	if extra != "seed-extra" {
		t.Errorf("extra = %q, want %q", extra, "seed-extra")
	}

	var count int
	if err := db.GetContext(ctx, &count, "SELECT COUNT(*) FROM items"); err != nil {
		t.Fatalf("counting items: %v", err)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}

	if err := runner.Steps(ctx, -2, Deps{}); err != nil {
		t.Fatalf("Steps(-2) error: %v", err)
	}

	var val string
	if err := db.GetContext(ctx, &val, "SELECT val FROM items WHERE id = 1"); err != nil {
		t.Fatalf("reading val after rollback: %v", err)
	}
	if val != "seed-extra-reverted" {
		t.Errorf("val = %q, want %q", val, "seed-extra-reverted")
	}

	wantEvents := []string{
		"v2.up.before",
		"v2.up.after",
		"v3.up.after",
		"v3.down.before",
		"v2.down.before",
		"v2.down.after",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Errorf("events = %v, want %v", events, wantEvents)
	}
}

func Test_Runner_TransactionAtomicity(t *testing.T) {
	sentinelErr := errors.New("boom")

	tests := []struct {
		name     string
		v2UpSQL  string
		v2Hooks  MigrationHooks
		wantRows int
	}{
		{
			name:    "before hook fails",
			v2UpSQL: "INSERT INTO logs (msg) VALUES ('from-sql');",
			v2Hooks: MigrationHooks{
				DirectionUp: DirectionHooks{
					Before: func(ctx context.Context, mc MigrationContext) error {
						if _, err := mc.Tx.ExecContext(ctx, "INSERT INTO logs (msg) VALUES ('from-before')"); err != nil {
							return err
						}
						return sentinelErr
					},
				},
			},
			wantRows: 0,
		},
		{
			name:    "sql fails after before hook writes",
			v2UpSQL: "INSERT INTO nonexistent_table (x) VALUES (1);",
			v2Hooks: MigrationHooks{
				DirectionUp: DirectionHooks{
					Before: func(ctx context.Context, mc MigrationContext) error {
						_, err := mc.Tx.ExecContext(ctx, "INSERT INTO logs (msg) VALUES ('from-before')")
						return err
					},
				},
			},
			wantRows: 0,
		},
		{
			name:    "after hook fails after before hook and sql write",
			v2UpSQL: "INSERT INTO logs (msg) VALUES ('from-sql');",
			v2Hooks: MigrationHooks{
				DirectionUp: DirectionHooks{
					Before: func(ctx context.Context, mc MigrationContext) error {
						_, err := mc.Tx.ExecContext(ctx, "INSERT INTO logs (msg) VALUES ('from-before')")
						return err
					},
					After: func(ctx context.Context, mc MigrationContext) error {
						if _, err := mc.Tx.ExecContext(ctx, "INSERT INTO logs (msg) VALUES ('from-after')"); err != nil {
							return err
						}
						return sentinelErr
					},
				},
			},
			wantRows: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := openTestSQLite(t)
			fsys := fstest.MapFS{
				"sqlite/0001_init.up.sql":   {Data: []byte("CREATE TABLE logs (msg TEXT NOT NULL);")},
				"sqlite/0001_init.down.sql": {Data: []byte("DROP TABLE logs;")},
				"sqlite/0002_fail.up.sql":   {Data: []byte(test.v2UpSQL)},
				"sqlite/0002_fail.down.sql": {Data: []byte("SELECT 1;")},
			}
			hooks := map[hookKey]MigrationHooks{
				{driverName: "sqlite", version: 2}: test.v2Hooks,
			}

			runner, err := createRunner(db, "sqlite", fsys, hooks)
			if err != nil {
				t.Fatalf("createRunner() error: %v", err)
			}

			ctx := t.Context()
			if err := runner.Steps(ctx, 1, Deps{}); err != nil {
				t.Fatalf("Steps(1) error: %v", err)
			}

			if err := runner.Up(ctx, Deps{}); err == nil {
				t.Fatal("expected Up() to fail, got nil")
			}

			// Version must remain at 1 and logs must be empty (full rollback)
			assertCurrentVersion(t, db, 1)

			var count int
			if err := db.GetContext(ctx, &count, "SELECT COUNT(*) FROM logs"); err != nil {
				t.Fatalf("counting logs: %v", err)
			}
			if count != test.wantRows {
				t.Errorf("logs count = %d, want %d (rollback failed)", count, test.wantRows)
			}
		})
	}
}

func Test_Runner_PanicRollsBack(t *testing.T) {
	db := openTestSQLite(t)
	fsys := fstest.MapFS{
		"sqlite/0001_init.up.sql":   {Data: []byte("CREATE TABLE logs (msg TEXT NOT NULL);")},
		"sqlite/0001_init.down.sql": {Data: []byte("DROP TABLE logs;")},
		"sqlite/0002_boom.up.sql":   {Data: []byte("INSERT INTO logs (msg) VALUES ('from-sql');")},
		"sqlite/0002_boom.down.sql": {Data: []byte("SELECT 1;")},
	}
	hooks := map[hookKey]MigrationHooks{
		{driverName: "sqlite", version: 2}: {
			DirectionUp: DirectionHooks{
				After: func(_ context.Context, _ MigrationContext) error {
					panic("unexpected panic in migration")
				},
			},
		},
	}

	runner, err := createRunner(db, "sqlite", fsys, hooks)
	if err != nil {
		t.Fatalf("createRunner() error: %v", err)
	}

	ctx := t.Context()
	if err := runner.Steps(ctx, 1, Deps{}); err != nil {
		t.Fatalf("Steps(1) error: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = runner.Up(ctx, Deps{})
	}()

	if !panicked {
		t.Fatal("expected panic to propagate")
	}

	assertCurrentVersion(t, db, 1)
	var count int
	if err := db.GetContext(ctx, &count, "SELECT COUNT(*) FROM logs"); err != nil {
		t.Fatalf("counting logs: %v", err)
	}
	if count != 0 {
		t.Errorf("logs count = %d, want 0 after panic rollback", count)
	}
}

func Test_Runner_DirtyDatabaseRejected(t *testing.T) {
	db := openTestSQLite(t)
	fsys := fstest.MapFS{
		"sqlite/0001_init.up.sql":   {Data: []byte("CREATE TABLE t1 (id INTEGER PRIMARY KEY);")},
		"sqlite/0001_init.down.sql": {Data: []byte("DROP TABLE t1;")},
	}

	runner, err := createRunner(db, "sqlite", fsys, nil)
	if err != nil {
		t.Fatalf("createRunner() error: %v", err)
	}

	ctx := t.Context()
	if _, err := db.ExecContext(ctx, "CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)"); err != nil {
		t.Fatalf("creating schema_migrations: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO schema_migrations (version, dirty) VALUES (1, true)"); err != nil {
		t.Fatalf("inserting dirty row: %v", err)
	}

	if err := runner.Up(ctx, Deps{}); !errors.Is(err, ErrDirty) {
		t.Errorf("Up() on dirty DB = %v, want ErrDirty", err)
	}
	if err := runner.Down(ctx, Deps{}); !errors.Is(err, ErrDirty) {
		t.Errorf("Down() on dirty DB = %v, want ErrDirty", err)
	}
	if err := runner.Steps(ctx, 1, Deps{}); !errors.Is(err, ErrDirty) {
		t.Errorf("Steps() on dirty DB = %v, want ErrDirty", err)
	}
}

func Test_newRunner_ValidationErrors(t *testing.T) {
	db := openTestSQLite(t)

	tests := []struct {
		name       string
		db         *sqlx.DB
		driverName string
		fsys       fstest.MapFS
		hooks      map[hookKey]MigrationHooks
	}{
		{
			name:       "nil db",
			db:         nil,
			driverName: "sqlite",
			fsys:       fstest.MapFS{},
		},
		{
			name:       "empty driver name",
			db:         db,
			driverName: "",
			fsys:       fstest.MapFS{},
		},
		{
			name:       "invalid filename",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/not_a_migration.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "version zero",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0000_zero.up.sql":   {Data: []byte("SELECT 1;")},
				"sqlite/0000_zero.down.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "mismatched up and down names",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0001_foo.up.sql":   {Data: []byte("SELECT 1;")},
				"sqlite/0001_bar.down.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "missing down migration",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0001_foo.up.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "missing up migration",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0001_foo.down.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "non-contiguous versions",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0001_first.up.sql":   {Data: []byte("SELECT 1;")},
				"sqlite/0001_first.down.sql": {Data: []byte("SELECT 1;")},
				"sqlite/0003_third.up.sql":   {Data: []byte("SELECT 1;")},
				"sqlite/0003_third.down.sql": {Data: []byte("SELECT 1;")},
			},
		},
		{
			name:       "unmatched registered hook",
			db:         db,
			driverName: "sqlite",
			fsys: fstest.MapFS{
				"sqlite/0001_first.up.sql":   {Data: []byte("SELECT 1;")},
				"sqlite/0001_first.down.sql": {Data: []byte("SELECT 1;")},
			},
			hooks: map[hookKey]MigrationHooks{
				{driverName: "sqlite", version: 99}: {},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := createRunner(test.db, test.driverName, test.fsys, test.hooks); err == nil {
				t.Errorf("createRunner() succeeded unexpectedly for case %q", test.name)
			}
		})
	}
}

func assertCurrentVersion(t *testing.T, db *sqlx.DB, want uint) {
	t.Helper()
	var row struct {
		Version int64 `db:"version"`
		Dirty   bool  `db:"dirty"`
	}
	err := db.GetContext(t.Context(), &row, "SELECT version, dirty FROM schema_migrations LIMIT 1")
	if want == 0 {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("expected no rows in schema_migrations for version 0, got row=%+v err=%v", row, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("reading schema_migrations: %v", err)
	}
	if row.Dirty {
		t.Error("expected dirty = false, got true")
	}
	if uint(row.Version) != want {
		t.Errorf("version = %d, want %d", row.Version, want)
	}
}
