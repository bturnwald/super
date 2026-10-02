package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
)

// Schema migrations for the config database.
//
// Why this exists: schema changes used to be a handful of best-effort
// `ALTER TABLE ADD COLUMN` calls fired on every Open, with their errors
// discarded. That works while every change is additive and nobody is counting,
// and it stops working the first time a change is not — at which point there is
// no record of what a given database has had done to it and no safe way to
// upgrade it. On a fleet of supervisors sitting in buildings we do not control,
// that is unrecoverable rather than inconvenient.
//
// Rules for adding one:
//
//  1. Append. Never reorder, never renumber, never edit a migration that has
//     shipped — some supervisor has already run it and will not run it again.
//  2. Make it idempotent. Databases that predate this runner are stamped at
//     version 0 and replay everything from the start, so a migration has to
//     tolerate finding its work already done. Use addColumn/hasColumn rather
//     than bare DDL.
//  3. Keep it inside the transaction it is handed. The version bump and the
//     change commit together or not at all.
//
// The history database is deliberately not versioned: it holds one append-only
// table whose shape is part of the storage contract. If that changes, give it
// its own runner rather than sharing this one — the two databases are opened
// and can fail independently.
const schemaVersionKey = "schema_version"

// migration is one ordered, idempotent step.
type migration struct {
	name string
	up   func(ctx context.Context, tx *sql.Tx) error
}

// migrations is the ordered list. A database's version is the number of these
// that have been applied, so appending here is what schedules an upgrade.
var migrations = []migration{
	{
		// Folds in the ad-hoc ALTERs that used to run on every Open. Fresh
		// databases already have all of these from the CREATE TABLE statements
		// in configSchema, so on those this migration does nothing at all — it
		// exists to bring pre-runner databases to a known state.
		name: "baseline: id columns, sheets.folder_id, points.enabled",
		up: func(ctx context.Context, tx *sql.Tx) error {
			for _, table := range []string{"networks", "devices", "points"} {
				if err := addColumn(ctx, tx, table, "id", `TEXT NOT NULL DEFAULT ''`); err != nil {
					return err
				}
			}
			if err := addColumn(ctx, tx, "sheets", "folder_id", `TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
			// Defaults to 1 so upgrading never silently pauses polling that was
			// already running.
			return addColumn(ctx, tx, "points", "enabled", `INTEGER NOT NULL DEFAULT 1`)
		},
	},
}

// migrate brings db up to the current schema version.
//
// It returns an error rather than logging and continuing: a supervisor running
// against a database it could not migrate will misbehave in ways that are much
// harder to diagnose than a refusal to start.
func migrate(ctx context.Context, db *sql.DB) (int, error) {
	current, err := readSchemaVersion(ctx, db)
	if err != nil {
		return 0, err
	}

	// A database written by a newer binary. This is what a rolled-back upgrade
	// looks like, and continuing would let the older code write rows the newer
	// schema will not understand. Refusing is recoverable; corruption is not.
	if current > len(migrations) {
		return current, fmt.Errorf(
			"store: database is at schema version %d but this build only knows %d — "+
				"it was written by a newer version of the supervisor; upgrade the binary "+
				"or restore a backup taken before the upgrade",
			current, len(migrations))
	}

	for i := current; i < len(migrations); i++ {
		m := migrations[i]
		version := i + 1

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return current, fmt.Errorf("store: begin migration %d (%s): %w", version, m.name, err)
		}
		if err := m.up(ctx, tx); err != nil {
			_ = tx.Rollback()
			return current, fmt.Errorf("store: migration %d (%s): %w", version, m.name, err)
		}
		if err := writeSchemaVersion(ctx, tx, version); err != nil {
			_ = tx.Rollback()
			return current, fmt.Errorf("store: stamp version %d: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return current, fmt.Errorf("store: commit migration %d (%s): %w", version, m.name, err)
		}

		log.Printf("store: applied schema migration %d — %s", version, m.name)
		current = version
	}
	return current, nil
}

// readSchemaVersion returns the applied migration count, 0 for a database that
// predates this runner or has never been migrated.
func readSchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var raw string
	err := db.QueryRowContext(ctx,
		`SELECT value FROM meta WHERE key=?`, schemaVersionKey).Scan(&raw)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("store: read schema version: %w", err)
	}
	var v int
	if _, err := fmt.Sscanf(raw, "%d", &v); err != nil {
		return 0, fmt.Errorf("store: schema version %q is not a number", raw)
	}
	if v < 0 {
		return 0, fmt.Errorf("store: schema version %d is negative", v)
	}
	return v, nil
}

func writeSchemaVersion(ctx context.Context, tx *sql.Tx, v int) error {
	_, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO meta(key, value) VALUES(?,?)`,
		schemaVersionKey, fmt.Sprintf("%d", v))
	return err
}

// hasColumn reports whether table already has the named column.
func hasColumn(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	// PRAGMA does not take bind parameters for the table name, and the table
	// names here are compile-time constants from this file, never user input.
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, fmt.Errorf("inspect %s: %w", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			typ        string
			notNull    int
			dfltValue  sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dfltValue, &primaryKey); err != nil {
			return false, fmt.Errorf("inspect %s: %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// addColumn adds a column unless it is already there. This is what makes a
// migration safe to replay against a database that predates the runner.
func addColumn(ctx context.Context, tx *sql.Tx, table, column, definition string) error {
	has, err := hasColumn(ctx, tx, table, column)
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`ALTER TABLE `+table+` ADD COLUMN `+column+` `+definition); err != nil {
		return fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return nil
}
