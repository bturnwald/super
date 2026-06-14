package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	configPragmas = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=5000;
`
	historyPragmas = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;
`

	configSchema = `
CREATE TABLE IF NOT EXISTS networks (
    path     TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    desc     TEXT NOT NULL DEFAULT '',
    protocol TEXT NOT NULL,
    props    TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS devices (
    path         TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    desc         TEXT NOT NULL DEFAULT '',
    network_path TEXT NOT NULL,
    props        TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS points (
    path        TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    desc        TEXT NOT NULL DEFAULT '',
    device_path TEXT NOT NULL,
    value_type  TEXT NOT NULL,
    direction   TEXT NOT NULL,
    units       TEXT NOT NULL DEFAULT '',
    enum_set    TEXT NOT NULL DEFAULT '[]',
    scan_rate   INTEGER NOT NULL DEFAULT 0,
    props       TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS sheets (
    id      TEXT PRIMARY KEY,
    name    TEXT NOT NULL,
    payload TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS point_values (
    path       TEXT PRIMARY KEY,
    value_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);
`

	historySchema = `
CREATE TABLE IF NOT EXISTS history (
    point_path TEXT    NOT NULL,
    ts         INTEGER NOT NULL,
    value      TEXT    NOT NULL,
    status     INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_history_point_ts ON history(point_path, ts DESC);
`
)

// Store provides SQLite-backed persistence for config and point history.
type Store struct {
	config  *sql.DB
	history *sql.DB

	mu      sync.Mutex
	buf     []historyRow
	flushCh chan struct{}
	done    chan struct{}
}

type historyRow struct {
	pointPath string
	ts        int64
	value     string
	status    uint8
}

// Open creates or opens the config and history databases inside dataDir.
func Open(dataDir string) (*Store, error) {
	cfgDB, err := openDB(filepath.Join(dataDir, "config.db"), configPragmas+configSchema)
	if err != nil {
		return nil, fmt.Errorf("store: open config db: %w", err)
	}

	// Add id column to existing tables (no-op if already present).
	for _, tbl := range []string{"networks", "devices", "points"} {
		_, _ = cfgDB.Exec(`ALTER TABLE ` + tbl + ` ADD COLUMN id TEXT NOT NULL DEFAULT ''`)
	}

	histDB, err := openDB(filepath.Join(dataDir, "history.db"), historyPragmas+historySchema)
	if err != nil {
		_ = cfgDB.Close()
		return nil, fmt.Errorf("store: open history db: %w", err)
	}

	s := &Store{
		config:  cfgDB,
		history: histDB,
		flushCh: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	go s.flushLoop()
	return s, nil
}

// Close flushes any buffered history rows and closes both databases.
func (s *Store) Close() error {
	close(s.done)
	s.flushHistory()
	var errs []error
	if err := s.config.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := s.history.Close(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return fmt.Errorf("store: close: %v", errs)
	}
	return nil
}

func (s *Store) flushLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.flushHistory()
		case <-s.flushCh:
			s.flushHistory()
		case <-s.done:
			return
		}
	}
}

func (s *Store) flushHistory() {
	s.mu.Lock()
	if len(s.buf) == 0 {
		s.mu.Unlock()
		return
	}
	rows := s.buf
	s.buf = nil
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := s.history.BeginTx(ctx, nil)
	if err != nil {
		s.mu.Lock()
		s.buf = append(rows, s.buf...)
		s.mu.Unlock()
		return
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO history(point_path, ts, value, status) VALUES(?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		s.mu.Lock()
		s.buf = append(rows, s.buf...)
		s.mu.Unlock()
		return
	}
	defer stmt.Close()

	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, r.pointPath, r.ts, r.value, r.status); err != nil {
			_ = tx.Rollback()
			s.mu.Lock()
			s.buf = append(rows, s.buf...)
			s.mu.Unlock()
			return
		}
	}
	_ = tx.Commit()
}

func openDB(path, schema string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return db, nil
}
