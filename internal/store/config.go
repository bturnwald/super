package store

import (
	"bas-supervisor/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ---- Networks ----

func (s *Store) SaveNetwork(n *model.Network) error {
	props, err := json.Marshal(n.Props)
	if err != nil {
		return fmt.Errorf("store: marshal network props: %w", err)
	}
	_, err = s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO networks(id, path, name, desc, protocol, props) VALUES(?,?,?,?,?,?)`,
		n.ID, n.Path, n.Name, n.Desc, n.Protocol, string(props),
	)
	return err
}

func (s *Store) LoadNetworks() ([]*model.Network, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, path, name, desc, protocol, props FROM networks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.Network
	for rows.Next() {
		var propsJSON string
		n := &model.Network{}
		if err := rows.Scan(&n.ID, &n.Path, &n.Name, &n.Desc, &n.Protocol, &propsJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(propsJSON), &n.Props); err != nil {
			return nil, fmt.Errorf("store: unmarshal network props for %s: %w", n.Path, err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) DeleteNetwork(path string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM networks WHERE path=?`, path)
	return err
}

// ---- Devices ----

func (s *Store) SaveDevice(d *model.Device) error {
	props, err := json.Marshal(d.Props)
	if err != nil {
		return fmt.Errorf("store: marshal device props: %w", err)
	}
	_, err = s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO devices(id, path, name, desc, network_path, props) VALUES(?,?,?,?,?,?)`,
		d.ID, d.Path, d.Name, d.Desc, d.NetworkPath, string(props),
	)
	return err
}

func (s *Store) LoadDevices() ([]*model.Device, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, path, name, desc, network_path, props FROM devices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.Device
	for rows.Next() {
		var propsJSON string
		d := &model.Device{}
		if err := rows.Scan(&d.ID, &d.Path, &d.Name, &d.Desc, &d.NetworkPath, &propsJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(propsJSON), &d.Props); err != nil {
			return nil, fmt.Errorf("store: unmarshal device props for %s: %w", d.Path, err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) DeleteDevice(path string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM devices WHERE path=?`, path)
	return err
}

// ---- Points ----

func (s *Store) SavePoint(p *model.Point) error {
	props, err := json.Marshal(p.Props)
	if err != nil {
		return fmt.Errorf("store: marshal point props: %w", err)
	}
	enumSet, err := json.Marshal(p.EnumSet)
	if err != nil {
		return fmt.Errorf("store: marshal point enum_set: %w", err)
	}
	_, err = s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO points(id, path, name, desc, device_path, value_type, direction, units, enum_set, scan_rate, props, enabled)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.Path, p.Name, p.Desc, p.DevicePath,
		string(p.ValueType), string(p.Direction),
		p.Units, string(enumSet),
		p.ScanRate.Milliseconds(),
		string(props),
		p.Enabled,
	)
	return err
}

func (s *Store) LoadPoints() ([]*model.Point, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, path, name, desc, device_path, value_type, direction, units, enum_set, scan_rate, props, enabled FROM points`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.Point
	for rows.Next() {
		var propsJSON, enumSetJSON string
		var scanRateMs int64
		p := &model.Point{}
		var vt, dir string
		if err := rows.Scan(
			&p.ID, &p.Path, &p.Name, &p.Desc, &p.DevicePath,
			&vt, &dir, &p.Units, &enumSetJSON, &scanRateMs, &propsJSON, &p.Enabled,
		); err != nil {
			return nil, err
		}
		p.ValueType = model.ValueType(vt)
		p.Direction = model.Direction(dir)
		p.ScanRate = time.Duration(scanRateMs) * time.Millisecond
		if err := json.Unmarshal([]byte(enumSetJSON), &p.EnumSet); err != nil {
			return nil, fmt.Errorf("store: unmarshal point enum_set for %s: %w", p.Path, err)
		}
		if err := json.Unmarshal([]byte(propsJSON), &p.Props); err != nil {
			return nil, fmt.Errorf("store: unmarshal point props for %s: %w", p.Path, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeletePoint(path string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM points WHERE path=?`, path)
	return err
}

// ---- Point values ----

// SavePointValue queues the current value for a point to be persisted so it
// survives restarts. Non-blocking — the actual write happens on the
// background flush loop (see flushConfig), batched with other config writes.
// In-memory state (the registry's pt.Current) is the runtime source of
// truth; this is durability-only, so losing at most one flush interval's
// worth of writes on a crash is an acceptable tradeoff for not blocking the
// caller on disk I/O.
func (s *Store) SavePointValue(path string, raw any) error {
	s.mu.Lock()
	s.pendingValues[path] = &valueOp{raw: raw}
	s.mu.Unlock()
	s.signalFlush()
	return nil
}

// LoadPointValues returns all persisted point values keyed by point path.
func (s *Store) LoadPointValues() (map[string]any, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT path, value_json FROM point_values`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]any)
	for rows.Next() {
		var path, valueJSON string
		if err := rows.Scan(&path, &valueJSON); err != nil {
			return nil, err
		}
		var v any
		if err := json.Unmarshal([]byte(valueJSON), &v); err != nil {
			continue
		}
		out[path] = v
	}
	return out, rows.Err()
}

// DeletePointValue queues removal of the persisted value for a point.
// Non-blocking, and routed through the same pending map as SavePointValue
// (rather than executed synchronously) so a delete can never be reordered
// behind an in-flight async save for the same path on the next flush.
func (s *Store) DeletePointValue(path string) error {
	s.mu.Lock()
	s.pendingValues[path] = &valueOp{isDelete: true}
	s.mu.Unlock()
	s.signalFlush()
	return nil
}

// ---- Point overrides ----
//
// Persists the virtual driver's priority-array overrides (manual commands at
// priorities 1-15) so they survive a restart. Priority 16 ("auto") is the
// wire sheet's own continuously-recomputed value and is never stored here —
// see internal/protocol/virtual.

// SaveOverride queues a single priority-array slot for a point to be
// persisted. Non-blocking — see SavePointValue for why this is safe to defer
// to the background flush loop.
func (s *Store) SaveOverride(pointPath string, priority uint8, raw any) error {
	k := overrideKey{path: pointPath, priority: priority}
	s.mu.Lock()
	s.pendingOverrides[k] = &overrideOp{raw: raw}
	s.mu.Unlock()
	s.signalFlush()
	return nil
}

// DeleteOverride queues removal of a persisted priority-array slot for a
// point. Non-blocking — see SavePointValue.
func (s *Store) DeleteOverride(pointPath string, priority uint8) error {
	k := overrideKey{path: pointPath, priority: priority}
	s.mu.Lock()
	s.pendingOverrides[k] = &overrideOp{isDelete: true}
	s.mu.Unlock()
	s.signalFlush()
	return nil
}

// LoadOverrides returns all persisted overrides, keyed by point path then priority.
func (s *Store) LoadOverrides() (map[string]map[uint8]any, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT point_path, priority, value_json FROM point_overrides`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]map[uint8]any)
	for rows.Next() {
		var path string
		var priority int
		var valueJSON string
		if err := rows.Scan(&path, &priority, &valueJSON); err != nil {
			return nil, err
		}
		var v any
		if err := json.Unmarshal([]byte(valueJSON), &v); err != nil {
			continue
		}
		if out[path] == nil {
			out[path] = make(map[uint8]any)
		}
		out[path][uint8(priority)] = v
	}
	return out, rows.Err()
}

// ---- Sheets ----

func (s *Store) SaveSheet(id, name, folderID, payload string) error {
	_, err := s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO sheets(id, name, payload, folder_id) VALUES(?,?,?,?)`,
		id, name, payload, folderID,
	)
	return err
}

// LoadSheets returns all sheet rows as (id, name, payload, folder_id) tuples.
func (s *Store) LoadSheets() ([]SheetRow, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, name, payload, folder_id FROM sheets`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SheetRow
	for rows.Next() {
		var r SheetRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Payload, &r.FolderID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSheet(id string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM sheets WHERE id=?`, id)
	return err
}

// SheetRow is a raw sheet record from the database.
type SheetRow struct {
	ID       string
	Name     string
	Payload  string
	FolderID string
}

// ---- Sheet folders ----
//
// Pure organizational metadata for the wire sheet tree — folders have no
// runtime/execution behavior, so they live in the store only (no engine
// involvement). parent_id "" means root.

// SaveSheetFolder creates or renames/moves a folder (upsert on id).
func (s *Store) SaveSheetFolder(id, name, parentID string) error {
	_, err := s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO sheet_folders(id, name, parent_id) VALUES(?,?,?)`,
		id, name, parentID,
	)
	return err
}

// LoadSheetFolders returns every folder, flat — callers assemble the tree
// client-side (or via descendant-walk helpers in the API handlers) from
// id/parent_id.
func (s *Store) LoadSheetFolders() ([]SheetFolderRow, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, name, parent_id FROM sheet_folders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SheetFolderRow
	for rows.Next() {
		var r SheetFolderRow
		if err := rows.Scan(&r.ID, &r.Name, &r.ParentID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteSheetFolder removes a single folder row. Callers are responsible for
// cascading to descendant folders/sheets first (see makeDeleteSheetFolder).
func (s *Store) DeleteSheetFolder(id string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM sheet_folders WHERE id=?`, id)
	return err
}

// SheetFolderRow is a raw sheet-folder record from the database.
type SheetFolderRow struct {
	ID       string
	Name     string
	ParentID string
}

// ---- Meta ----

// GetMeta retrieves a metadata value by key. Returns ("", false) if not found.
func (s *Store) GetMeta(key string) (string, bool) {
	var value string
	err := s.config.QueryRowContext(context.Background(),
		`SELECT value FROM meta WHERE key=?`, key).Scan(&value)
	if err != nil {
		return "", false
	}
	return value, true
}

// SetMeta persists a metadata key-value pair.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO meta(key, value) VALUES(?,?)`, key, value)
	return err
}

// ClearAll deletes all project data (networks, devices, points, sheets, point_values).
// The meta table (project name etc.) is preserved.
func (s *Store) ClearAll() error {
	// Drop pending async value/override writes first so a flush racing this
	// call can't resurrect a row immediately after it's cleared.
	s.mu.Lock()
	s.pendingValues = make(map[string]*valueOp)
	s.pendingOverrides = make(map[overrideKey]*overrideOp)
	s.mu.Unlock()

	ctx := context.Background()
	for _, tbl := range []string{"networks", "devices", "points", "sheets", "sheet_folders", "point_values", "point_overrides"} {
		if _, err := s.config.ExecContext(ctx, `DELETE FROM `+tbl); err != nil {
			return fmt.Errorf("store: clear %s: %w", tbl, err)
		}
	}
	return nil
}

// ClearHistory deletes all time-series history data.
func (s *Store) ClearHistory() error {
	if _, err := s.history.ExecContext(context.Background(), `DELETE FROM history`); err != nil {
		return fmt.Errorf("store: clear history: %w", err)
	}
	return nil
}
