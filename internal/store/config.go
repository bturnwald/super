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
		`INSERT OR REPLACE INTO points(id, path, name, desc, device_path, value_type, direction, units, enum_set, scan_rate, props)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.Path, p.Name, p.Desc, p.DevicePath,
		string(p.ValueType), string(p.Direction),
		p.Units, string(enumSet),
		p.ScanRate.Milliseconds(),
		string(props),
	)
	return err
}

func (s *Store) LoadPoints() ([]*model.Point, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, path, name, desc, device_path, value_type, direction, units, enum_set, scan_rate, props FROM points`)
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
			&vt, &dir, &p.Units, &enumSetJSON, &scanRateMs, &propsJSON,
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

// SavePointValue persists the current value for a point so it survives restarts.
func (s *Store) SavePointValue(path string, raw any) error {
	b, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("store: marshal point value: %w", err)
	}
	_, err = s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO point_values(path, value_json) VALUES(?,?)`,
		path, string(b),
	)
	return err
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

// DeletePointValue removes the persisted value for a point.
func (s *Store) DeletePointValue(path string) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM point_values WHERE path=?`, path)
	return err
}

// ---- Sheets ----

func (s *Store) SaveSheet(id, name, payload string) error {
	_, err := s.config.ExecContext(context.Background(),
		`INSERT OR REPLACE INTO sheets(id, name, payload) VALUES(?,?,?)`,
		id, name, payload,
	)
	return err
}

// LoadSheets returns all sheet rows as (id, name, payload) triples.
func (s *Store) LoadSheets() ([]SheetRow, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT id, name, payload FROM sheets`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SheetRow
	for rows.Next() {
		var r SheetRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Payload); err != nil {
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
	ID      string
	Name    string
	Payload string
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
	ctx := context.Background()
	for _, tbl := range []string{"networks", "devices", "points", "sheets", "point_values"} {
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
