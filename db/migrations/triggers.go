package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
)

const savedSQLiteTriggersDataKey = "migrations.sqlite_saved_triggers"

var sqlIdentifierPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func validateSQLIdentifier(kind, name string) error {
	if !sqlIdentifierPattern.MatchString(name) {
		return fmt.Errorf("invalid %s identifier: %q", kind, name)
	}
	return nil
}

func triggerStorageKey(tableName, triggerName string) string {
	return tableName + "." + triggerName
}

// disableTrigger temporarily suppresses a trigger inside the migration transaction.
// On PostgreSQL it executes ALTER TABLE ... DISABLE TRIGGER.
// On SQLite it saves the trigger's CREATE TRIGGER DDL from sqlite_master into mc.Data and drops the trigger.
func disableTrigger(ctx context.Context, mc MigrationContext, tableName, triggerName string) error {
	if err := validateSQLIdentifier("table", tableName); err != nil {
		return err
	}
	if err := validateSQLIdentifier("trigger", triggerName); err != nil {
		return err
	}

	switch mc.DriverName {
	case "postgres":
		query := fmt.Sprintf("ALTER TABLE %s DISABLE TRIGGER %s", tableName, triggerName)
		if _, err := mc.Tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("disabling trigger %s on %s: %w", triggerName, tableName, err)
		}
		return nil
	case "sqlite":
		if mc.Data == nil {
			return errors.New("migration context data map is nil")
		}

		var triggerSQL string
		const selectTriggerSQL = "SELECT sql FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ? AND name = ? AND sql IS NOT NULL"
		if err := mc.Tx.GetContext(ctx, &triggerSQL, selectTriggerSQL, tableName, triggerName); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("trigger %s on %s not found in sqlite_master", triggerName, tableName)
			}
			return fmt.Errorf("reading trigger %s on %s from sqlite_master: %w", triggerName, tableName, err)
		}

		savedMap, ok := mc.Data[savedSQLiteTriggersDataKey].(map[string]string)
		if !ok {
			savedMap = make(map[string]string)
			mc.Data[savedSQLiteTriggersDataKey] = savedMap
		}
		savedMap[triggerStorageKey(tableName, triggerName)] = triggerSQL

		dropQuery := fmt.Sprintf("DROP TRIGGER %s", triggerName)
		if _, err := mc.Tx.ExecContext(ctx, dropQuery); err != nil {
			return fmt.Errorf("dropping trigger %s on %s: %w", triggerName, tableName, err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported driver for disabling trigger: %s", mc.DriverName)
	}
}

// enableTrigger restores a trigger previously suppressed with disableTrigger.
// On PostgreSQL it executes ALTER TABLE ... ENABLE TRIGGER.
// On SQLite it recreates the trigger using the DDL saved in mc.Data.
func enableTrigger(ctx context.Context, mc MigrationContext, tableName, triggerName string) error {
	if err := validateSQLIdentifier("table", tableName); err != nil {
		return err
	}
	if err := validateSQLIdentifier("trigger", triggerName); err != nil {
		return err
	}

	switch mc.DriverName {
	case "postgres":
		query := fmt.Sprintf("ALTER TABLE %s ENABLE TRIGGER %s", tableName, triggerName)
		if _, err := mc.Tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("enabling trigger %s on %s: %w", triggerName, tableName, err)
		}
		return nil
	case "sqlite":
		if mc.Data == nil {
			return errors.New("migration context data map is nil")
		}

		savedMap, ok := mc.Data[savedSQLiteTriggersDataKey].(map[string]string)
		if !ok {
			return fmt.Errorf("no saved sqlite triggers found when restoring %s on %s", triggerName, tableName)
		}

		key := triggerStorageKey(tableName, triggerName)
		triggerSQL, exists := savedMap[key]
		if !exists {
			return fmt.Errorf("missing saved sqlite trigger definition for %s on %s", triggerName, tableName)
		}

		if _, err := mc.Tx.ExecContext(ctx, triggerSQL); err != nil {
			return fmt.Errorf("recreating trigger %s on %s: %w", triggerName, tableName, err)
		}
		delete(savedMap, key)
		return nil
	default:
		return fmt.Errorf("unsupported driver for enabling trigger: %s", mc.DriverName)
	}
}
