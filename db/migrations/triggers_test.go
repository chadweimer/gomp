package migrations

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func Test_disableEnableTrigger_SQLite(t *testing.T) {
	db := openTestSQLite(t)
	ctx := t.Context()

	_, err := db.ExecContext(ctx, `
		CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL, updated_count INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE audit_log (id INTEGER PRIMARY KEY, item_id INTEGER NOT NULL);
		CREATE TRIGGER trg_items_update AFTER UPDATE ON items BEGIN
			UPDATE items SET updated_count = updated_count + 1 WHERE id = NEW.id;
		END;
		CREATE TRIGGER trg_items_audit AFTER UPDATE OF name ON items BEGIN
			INSERT INTO audit_log (item_id) VALUES (NEW.id);
		END;
		INSERT INTO items (id, name) VALUES (1, 'one');
	`)
	if err != nil {
		t.Fatalf("seeding sqlite schema: %v", err)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTxx() error: %v", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	mc := MigrationContext{
		Tx:         tx,
		DriverName: "sqlite",
		Data:       make(map[string]any),
	}

	// Disable both triggers
	if err := disableTrigger(ctx, mc, "items", "trg_items_update"); err != nil {
		t.Fatalf("disableTrigger(trg_items_update) error: %v", err)
	}
	if err := disableTrigger(ctx, mc, "items", "trg_items_audit"); err != nil {
		t.Fatalf("disableTrigger(trg_items_audit) error: %v", err)
	}

	// Verify triggers are gone from sqlite_master
	var trigCount int
	if err := tx.GetContext(ctx, &trigCount, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger'"); err != nil {
		t.Fatalf("counting triggers: %v", err)
	}
	if trigCount != 0 {
		t.Fatalf("expected 0 triggers while disabled, got %d", trigCount)
	}

	// Update while triggers are disabled -> neither trigger fires
	if _, err := tx.ExecContext(ctx, "UPDATE items SET name = 'two' WHERE id = 1"); err != nil {
		t.Fatalf("updating items while disabled: %v", err)
	}

	var updatedCount, auditCount int
	if err := tx.GetContext(ctx, &updatedCount, "SELECT updated_count FROM items WHERE id = 1"); err != nil {
		t.Fatalf("reading updated_count: %v", err)
	}
	if err := tx.GetContext(ctx, &auditCount, "SELECT COUNT(*) FROM audit_log"); err != nil {
		t.Fatalf("reading audit_log: %v", err)
	}
	if updatedCount != 0 || auditCount != 0 {
		t.Fatalf("triggers fired while disabled: updated_count=%d audit_count=%d", updatedCount, auditCount)
	}

	// Restore both triggers
	if err := enableTrigger(ctx, mc, "items", "trg_items_update"); err != nil {
		t.Fatalf("enableTrigger(trg_items_update) error: %v", err)
	}
	if err := enableTrigger(ctx, mc, "items", "trg_items_audit"); err != nil {
		t.Fatalf("enableTrigger(trg_items_audit) error: %v", err)
	}

	// Verify both triggers exist and fire on subsequent updates
	if _, err := tx.ExecContext(ctx, "UPDATE items SET name = 'three' WHERE id = 1"); err != nil {
		t.Fatalf("updating items after restore: %v", err)
	}
	if err := tx.GetContext(ctx, &updatedCount, "SELECT updated_count FROM items WHERE id = 1"); err != nil {
		t.Fatalf("reading updated_count after restore: %v", err)
	}
	if err := tx.GetContext(ctx, &auditCount, "SELECT COUNT(*) FROM audit_log"); err != nil {
		t.Fatalf("reading audit_log after restore: %v", err)
	}
	if updatedCount != 1 || auditCount != 1 {
		t.Fatalf("expected restored triggers to fire once each: updated_count=%d audit_count=%d", updatedCount, auditCount)
	}
}

func Test_disableEnableTrigger_Postgres(t *testing.T) {
	rawDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error: %v", err)
	}
	defer func() {
		_ = rawDB.Close()
	}()

	db := sqlx.NewDb(rawDB, "postgres")
	ctx := t.Context()

	mock.ExpectBegin()
	mock.ExpectExec(`^ALTER TABLE recipe DISABLE TRIGGER on_recipe_update$`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`^ALTER TABLE recipe ENABLE TRIGGER on_recipe_update$`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTxx() error: %v", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	mc := MigrationContext{
		Tx:         tx,
		DriverName: "postgres",
	}

	if err := disableTrigger(ctx, mc, "recipe", "on_recipe_update"); err != nil {
		t.Fatalf("disableTrigger() error: %v", err)
	}
	if err := enableTrigger(ctx, mc, "recipe", "on_recipe_update"); err != nil {
		t.Fatalf("enableTrigger() error: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback() error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func Test_disableEnableTrigger_Errors(t *testing.T) {
	db := openTestSQLite(t)
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, "CREATE TABLE items (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("creating table: %v", err)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTxx() error: %v", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	tests := []struct {
		name    string
		fn      func() error
		wantSub string
	}{
		{
			name: "invalid table identifier",
			fn: func() error {
				return disableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: map[string]any{}}, "items; DROP TABLE items", "trg")
			},
			wantSub: "invalid table identifier",
		},
		{
			name: "empty trigger identifier",
			fn: func() error {
				return enableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: map[string]any{}}, "items", "")
			},
			wantSub: "invalid trigger identifier",
		},
		{
			name: "nil data map on sqlite disable",
			fn: func() error {
				return disableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: nil}, "items", "trg")
			},
			wantSub: "data map is nil",
		},
		{
			name: "nonexistent trigger on sqlite",
			fn: func() error {
				return disableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: map[string]any{}}, "items", "missing_trg")
			},
			wantSub: "not found in sqlite_master",
		},
		{
			name: "enable without prior disable on sqlite",
			fn: func() error {
				return enableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: map[string]any{}}, "items", "trg")
			},
			wantSub: "no saved sqlite triggers",
		},
		{
			name: "enable missing specific key on sqlite",
			fn: func() error {
				data := map[string]any{
					savedSQLiteTriggersDataKey: map[string]string{"other.trg": "CREATE TRIGGER ..."},
				}
				return enableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "sqlite", Data: data}, "items", "trg")
			},
			wantSub: "missing saved sqlite trigger definition",
		},
		{
			name: "unsupported driver on disable",
			fn: func() error {
				return disableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "mysql"}, "items", "trg")
			},
			wantSub: "unsupported driver",
		},
		{
			name: "unsupported driver on enable",
			fn: func() error {
				return enableTrigger(ctx, MigrationContext{Tx: tx, DriverName: "mysql"}, "items", "trg")
			},
			wantSub: "unsupported driver",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.fn()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", test.wantSub)
			}
			if !strings.Contains(err.Error(), test.wantSub) {
				t.Fatalf("error = %q, want substring %q", err.Error(), test.wantSub)
			}
		})
	}
}
