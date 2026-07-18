package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// defaultHistoryRetention is how long history rows are kept before being
// trimmed. The trim runs hourly inside flushLoop.
const defaultHistoryRetention = 90 * 24 * time.Hour

const (
	configPragmas = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=FULL;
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
    props       TEXT NOT NULL DEFAULT '{}',
    enabled     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS sheets (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    payload   TEXT NOT NULL,
    folder_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sheet_folders (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    parent_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS point_values (
    path       TEXT PRIMARY KEY,
    value_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS point_overrides (
    point_path TEXT    NOT NULL,
    priority   INTEGER NOT NULL,
    value_json TEXT    NOT NULL,
    PRIMARY KEY(point_path, priority)
);

CREATE TABLE IF NOT EXISTS meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_devices_network ON devices(network_path);
CREATE INDEX IF NOT EXISTS idx_points_device   ON points(device_path);
CREATE INDEX IF NOT EXISTS idx_point_values_path ON point_values(path);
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

	historyRetention time.Duration // how long to keep history rows; default 90 days

	mu      sync.Mutex
	buf     []historyRow
	flushCh chan struct{}
	done    chan struct{}

	// pendingValues/pendingOverrides buffer config-table upserts/deletes for
	// async batched flushing — see SavePointValue/SaveOverride/DeleteOverride
	// and flushConfig. Keyed maps (rather than an append-only log like buf)
	// so a later write/delete for the same key naturally collapses earlier
	// pending entries into the last-write-wins outcome.
	pendingValues    map[string]*valueOp
	pendingOverrides map[overrideKey]*overrideOp
}

type historyRow struct {
	pointPath string
	ts        int64
	value     string
	status    uint8
}

type valueOp struct {
	raw      any
	isDelete bool
}

type overrideKey struct {
	path     string
	priority uint8
}

type overrideOp struct {
	raw      any
	isDelete bool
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
	// Add folder_id to sheets (no-op if already present — fresh DBs already
	// have it via the CREATE TABLE above).
	_, _ = cfgDB.Exec(`ALTER TABLE sheets ADD COLUMN folder_id TEXT NOT NULL DEFAULT ''`)
	// Add enabled to points, defaulting existing points to enabled (1) so
	// upgrading never silently pauses polling that was already running.
	_, _ = cfgDB.Exec(`ALTER TABLE points ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1`)

	histDB, err := openDB(filepath.Join(dataDir, "history.db"), historyPragmas+historySchema)
	if err != nil {
		_ = cfgDB.Close()
		return nil, fmt.Errorf("store: open history db: %w", err)
	}

	s := &Store{
		config:           cfgDB,
		history:          histDB,
		historyRetention: defaultHistoryRetention,
		flushCh:          make(chan struct{}, 1),
		done:             make(chan struct{}),
		pendingValues:    make(map[string]*valueOp),
		pendingOverrides: make(map[overrideKey]*overrideOp),
	}
	go s.flushLoop()
	return s, nil
}

// Close flushes any buffered history rows and pending config writes, then
// closes both databases.
func (s *Store) Close() error {
	close(s.done)
	s.flushHistory()
	s.flushConfig()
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

// signalFlush nudges flushLoop to run immediately instead of waiting for the
// next tick. Non-blocking — a flush is already pending if the channel is full.
func (s *Store) signalFlush() {
	select {
	case s.flushCh <- struct{}{}:
	default:
	}
}

func (s *Store) flushLoop() {
	ticker := time.NewTicker(time.Second)
	trimTicker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	defer trimTicker.Stop()
	for {
		select {
		case <-ticker.C:
			s.flushHistory()
			s.flushConfig()
		case <-s.flushCh:
			s.flushHistory()
			s.flushConfig()
		case <-trimTicker.C:
			cutoff := time.Now().Add(-s.historyRetention)
			if err := s.TrimHistory("", cutoff); err != nil {
				log.Printf("store: trim history: %v", err)
			}
		case <-s.done:
			return
		}
	}
}

// maxHistoryBatchSize is the number of rows per multi-value INSERT statement.
// Each row uses 4 bind parameters; SQLite's SQLITE_LIMIT_VARIABLE_NUMBER is
// typically 32766, so 5000 rows × 4 params = 20 000 — safely under the limit.
const maxHistoryBatchSize = 5000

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

	// Build multi-row INSERTs in batches of maxHistoryBatchSize. A single
	// transaction with batched multi-value INSERTs is ~20× faster than the
	// previous per-row prepared-statement loop (SQLite WAL, ~200K rows/sec vs
	// ~10K rows/sec for individual Exec calls within the same transaction).
	var qb strings.Builder
	for start := 0; start < len(rows); start += maxHistoryBatchSize {
		end := start + maxHistoryBatchSize
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]

		qb.Reset()
		qb.WriteString(`INSERT INTO history(point_path, ts, value, status) VALUES `)
		args := make([]any, 0, len(batch)*4)
		for i, r := range batch {
			if i > 0 {
				qb.WriteByte(',')
			}
			qb.WriteString(`(?,?,?,?)`)
			args = append(args, r.pointPath, r.ts, r.value, r.status)
		}
		if _, err := tx.ExecContext(ctx, qb.String(), args...); err != nil {
			_ = tx.Rollback()
			s.mu.Lock()
			s.buf = append(rows, s.buf...)
			s.mu.Unlock()
			return
		}
	}
	_ = tx.Commit()
}

// flushConfig applies pending point-value/override upserts and deletes to
// the config database in one transaction, mirroring flushHistory's
// drain-buffer / requeue-on-error pattern.
func (s *Store) flushConfig() {
	s.mu.Lock()
	if len(s.pendingValues) == 0 && len(s.pendingOverrides) == 0 {
		s.mu.Unlock()
		return
	}
	values := s.pendingValues
	overrides := s.pendingOverrides
	s.pendingValues = make(map[string]*valueOp)
	s.pendingOverrides = make(map[overrideKey]*overrideOp)
	s.mu.Unlock()

	requeue := func() {
		s.mu.Lock()
		for k, v := range values {
			if _, ok := s.pendingValues[k]; !ok {
				s.pendingValues[k] = v
			}
		}
		for k, v := range overrides {
			if _, ok := s.pendingOverrides[k]; !ok {
				s.pendingOverrides[k] = v
			}
		}
		s.mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := s.config.BeginTx(ctx, nil)
	if err != nil {
		requeue()
		return
	}

	for path, op := range values {
		if op.isDelete {
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM point_values WHERE path=?`, path,
			); err != nil {
				_ = tx.Rollback()
				requeue()
				return
			}
			continue
		}
		b, err := json.Marshal(op.raw)
		if err != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO point_values(path, value_json) VALUES(?,?)`, path, string(b),
		); err != nil {
			_ = tx.Rollback()
			requeue()
			return
		}
	}

	for k, op := range overrides {
		if op.isDelete {
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM point_overrides WHERE point_path=? AND priority=?`, k.path, k.priority,
			); err != nil {
				_ = tx.Rollback()
				requeue()
				return
			}
			continue
		}
		b, err := json.Marshal(op.raw)
		if err != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO point_overrides(point_path, priority, value_json) VALUES(?,?,?)`,
			k.path, k.priority, string(b),
		); err != nil {
			_ = tx.Rollback()
			requeue()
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
