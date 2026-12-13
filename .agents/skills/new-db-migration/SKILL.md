---
name: new-db-migration
description: Guide for creating new database migrations in GOMP. Use this when asked to add or update database schema.
---

# New DB Migration Checklist

Use this checklist when making schema changes.

## 1) Create Migration Pair for Both Engines

- Symmetrically add migrations for both database engines. Note that **PostgreSQL and SQLite have independent sequential numbering sequences** (do not assume the prefix numbers will match; inspect each directory for the latest number).
  - PostgreSQL: `db/migrations/postgres/NNNN_name.up.sql` and `NNNN_name.down.sql`
  - SQLite: `db/migrations/sqlite/NNNN_name.up.sql` and `NNNN_name.down.sql`
- **Do not wrap SQL files in `BEGIN;` / `COMMIT;`**: the migration runner in `db/migrations` wraps every migration (SQL + optional Go hooks + `schema_migrations` update) in a single database transaction automatically.
- Both `.up.sql` and `.down.sql` files are required for every version so directory listings stay contiguous, and each file must contain valid executable SQL (e.g., `SELECT 1;` if a migration only needs Go hooks).

## 2) Optional Go Migration Hooks

- If a migration needs Go logic executed inside the same database transaction (e.g., data backfills or interacting with `fileaccess.Driver`), register optional `Before` and/or `After` hooks per direction in `db/migrations/`:
  - Define hook functions matching `func(ctx context.Context, mc MigrationContext) error` (using `mc.Tx`, `mc.Files`, `mc.Data` to pass state between `Before` and `After`, and `mc.Tx.Rebind(...)` for dialect-agnostic placeholders).
  - Register hooks explicitly by `(driverName, version)` in `db/migrations/hooks.go` (e.g., `registerHooks("postgres", N, hooks)` and `registerHooks("sqlite", M, hooks)`).
  - For SQLite table-rebuild migrations that must temporarily disable foreign keys, set `DisableForeignKeys: true` on the relevant `DirectionHooks` rather than putting `PRAGMA foreign_keys` inside SQL.
  - When a data migration must suppress triggers (e.g., to preserve `modified_at` timestamps), use the reusable driver-aware helpers `disableTrigger(ctx, mc, tableName, triggerName)` and `enableTrigger(ctx, mc, tableName, triggerName)` in `db/migrations/triggers.go` (usable inside a single hook or split across `Before` and `After`, while leaving FTS sync triggers active if needed):
    - **PostgreSQL**: runs `ALTER TABLE <table> DISABLE TRIGGER <name>` and `ALTER TABLE <table> ENABLE TRIGGER <name>`.
    - **SQLite**: automatically reads the trigger DDL from `sqlite_master` into `mc.Data`, drops the trigger before row updates, and replays the saved `CREATE TRIGGER` statement verbatim afterward without duplicating trigger DDL in Go code.

## 3) Keep Behavior Equivalent

- Ensure table/column/index/constraint intent is equivalent across engines.
- Account for dialect differences explicitly and document with SQL comments where needed.

## 4) Rollback Safety

- Ensure each `.down.sql` (plus any `Down` Go hooks) cleanly reverses `.up.sql`.
- Avoid irreversible destructive changes unless explicitly required.

## 5) Application Compatibility

- Update DB queries and model mappings for renamed/added/removed fields.
- Confirm generated model tags and SQL scan targets still match schema.

## 6) Validate Migration Integration

- SQL files in `db/migrations/postgres/*.sql` and `db/migrations/sqlite/*.sql` are embedded via `embed.FS` in `db/migrations/migrations.go` and validated by `db/migrations/runner_test.go`.
- Run tests that exercise full SQLite up/down migrations and any new Go hooks.

## 7) Verify

- Run `task test`.
- Run `task lint`.

## Guardrails

- Do not create migrations for only one engine.
- Keep migration numbers strictly contiguous (`1..N`) within each respective directory (`postgres` and `sqlite`).
- Prefer additive, backwards-compatible migrations when practical.
