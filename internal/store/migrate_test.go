package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func openRaw(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid                 int
			name, typ           string
			notNull, primaryKey int
			dflt                sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &primaryKey); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	return false
}

func TestFreshDatabaseIsFullyMigrated(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	if got, want := st.SchemaVersion(), CurrentSchemaVersion(); got != want {
		t.Errorf("schema version = %d, want %d", got, want)
	}
}

// Opening the same database twice must not re-run anything or fail.
func TestMigrationsAreIdempotentAcrossOpens(t *testing.T) {
	dir := t.TempDir()

	first, err := Open(dir)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	v1 := first.SchemaVersion()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := Open(dir)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer second.Close()

	if second.SchemaVersion() != v1 {
		t.Errorf("version moved on reopen: %d then %d", v1, second.SchemaVersion())
	}
}

// The case the runner exists for: a database written before it, carrying real
// data, with none of the columns later migrations add.
func TestPreRunnerDatabaseIsUpgradedInPlace(t *testing.T) {
	dir := t.TempDir()

	raw := openRaw(t, dir)
	// The schema as it stood before id/folder_id/enabled existed.
	legacy := `
CREATE TABLE networks (path TEXT PRIMARY KEY, name TEXT NOT NULL, desc TEXT NOT NULL DEFAULT '', protocol TEXT NOT NULL, props TEXT NOT NULL DEFAULT '{}');
CREATE TABLE devices  (path TEXT PRIMARY KEY, name TEXT NOT NULL, desc TEXT NOT NULL DEFAULT '', network_path TEXT NOT NULL, props TEXT NOT NULL DEFAULT '{}');
CREATE TABLE points   (path TEXT PRIMARY KEY, name TEXT NOT NULL, desc TEXT NOT NULL DEFAULT '', device_path TEXT NOT NULL, value_type TEXT NOT NULL, direction TEXT NOT NULL, units TEXT NOT NULL DEFAULT '', enum_set TEXT NOT NULL DEFAULT '[]', scan_rate INTEGER NOT NULL DEFAULT 0, props TEXT NOT NULL DEFAULT '{}');
CREATE TABLE sheets   (id TEXT PRIMARY KEY, name TEXT NOT NULL, payload TEXT NOT NULL);
CREATE TABLE meta     (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');
INSERT INTO networks(path, name, protocol) VALUES('/net/n1', 'Field bus', 'bacnet-ip');
INSERT INTO points(path, name, device_path, value_type, direction) VALUES('/net/n1/d1/p1', 'Zone Temp', '/net/n1/d1', 'float', 'input');
INSERT INTO sheets(id, name, payload) VALUES('s1', 'AHU-1', '{}');
`
	if _, err := raw.Exec(legacy); err != nil {
		t.Fatalf("seed legacy schema: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	defer st.Close()

	if got, want := st.SchemaVersion(), CurrentSchemaVersion(); got != want {
		t.Errorf("schema version = %d, want %d", got, want)
	}

	for _, c := range []struct{ table, column string }{
		{"networks", "id"}, {"devices", "id"}, {"points", "id"},
		{"sheets", "folder_id"}, {"points", "enabled"},
	} {
		if !columnExists(t, st.config, c.table, c.column) {
			t.Errorf("%s.%s missing after migration", c.table, c.column)
		}
	}

	// The rows that were already there must survive, and points must come back
	// enabled — an upgrade that silently pauses polling is worse than one that
	// fails.
	points, err := st.LoadPoints()
	if err != nil {
		t.Fatalf("load points: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("loaded %d points, want 1", len(points))
	}
	if points[0].Name != "Zone Temp" {
		t.Errorf("point name = %q, want %q", points[0].Name, "Zone Temp")
	}
	if !points[0].Enabled {
		t.Error("point came back disabled after migration")
	}

	networks, err := st.LoadNetworks()
	if err != nil {
		t.Fatalf("load networks: %v", err)
	}
	if len(networks) != 1 {
		t.Errorf("loaded %d networks, want 1", len(networks))
	}
}

// A database written by a newer build — what a rolled-back upgrade leaves
// behind. Opening it must fail loudly rather than let older code write rows the
// newer schema will not understand.
func TestDatabaseFromTheFutureIsRefused(t *testing.T) {
	dir := t.TempDir()

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := st.SetMeta(schemaVersionKey, "9999"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = Open(dir)
	if err == nil {
		t.Fatal("opened a database from a newer schema version")
	}
	for _, want := range []string{"9999", "newer version"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// A version we cannot parse is a corrupted meta row, not a zero. Treating it as
// zero would replay every migration against an unknown database.
func TestUnreadableSchemaVersionIsRefused(t *testing.T) {
	dir := t.TempDir()

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := st.SetMeta(schemaVersionKey, "not-a-number"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(dir); err == nil {
		t.Fatal("opened a database with an unreadable schema version")
	}
}

// Every migration must tolerate being replayed, because pre-runner databases
// start at 0 and run the whole list. This runs the list twice against one
// database and requires the second pass to be a no-op.
func TestEveryMigrationIsReplayable(t *testing.T) {
	dir := t.TempDir()

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	// Rewind the stamp and run the list again against the now-migrated schema.
	if err := st.SetMeta(schemaVersionKey, "0"); err != nil {
		t.Fatal(err)
	}
	v, err := migrate(context.Background(), st.config)
	if err != nil {
		t.Fatalf("replaying migrations failed: %v", err)
	}
	if v != CurrentSchemaVersion() {
		t.Errorf("version after replay = %d, want %d", v, CurrentSchemaVersion())
	}
}
