package store

import (
	"bas-supervisor/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// HistoryPoint is a single time-series sample returned by QueryHistory.
type HistoryPoint struct {
	Timestamp time.Time
	Value     any
	Status    model.StatusFlag
}

// RecordValue buffers a point value for batch insertion into the history database.
// This is non-blocking; rows are flushed every ~1 second.
func (s *Store) RecordValue(pointPath string, v model.Value) {
	raw, err := json.Marshal(v.Raw)
	if err != nil {
		return
	}
	row := historyRow{
		pointPath: pointPath,
		ts:        v.Timestamp.UnixMilli(),
		value:     string(raw),
		status:    uint8(v.Status),
	}
	s.mu.Lock()
	s.buf = append(s.buf, row)
	shouldFlush := len(s.buf) >= maxHistoryBatchSize
	s.mu.Unlock()

	if shouldFlush {
		select {
		case s.flushCh <- struct{}{}:
		default:
		}
	}
}

// QueryHistory returns time-ordered samples for a point within [start, end].
// Pass a zero time.Time for start/end to omit that bound.
func (s *Store) QueryHistory(pointPath string, start, end time.Time, limit int) ([]HistoryPoint, error) {
	query := `SELECT ts, value, status FROM history WHERE point_path=?`
	args := []any{pointPath}

	if !start.IsZero() {
		query += ` AND ts >= ?`
		args = append(args, start.UnixMilli())
	}
	if !end.IsZero() {
		query += ` AND ts <= ?`
		args = append(args, end.UnixMilli())
	}
	query += ` ORDER BY ts ASC`
	if limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, limit)
	}

	rows, err := s.history.QueryContext(context.Background(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []HistoryPoint
	for rows.Next() {
		var tsMs int64
		var valueJSON string
		var status uint8
		if err := rows.Scan(&tsMs, &valueJSON, &status); err != nil {
			return nil, err
		}
		var raw any
		if err := json.Unmarshal([]byte(valueJSON), &raw); err != nil {
			return nil, fmt.Errorf("store: unmarshal history value: %w", err)
		}
		out = append(out, HistoryPoint{
			Timestamp: time.UnixMilli(tsMs).UTC(),
			Value:     raw,
			Status:    model.StatusFlag(status),
		})
	}
	return out, rows.Err()
}

// TrimHistory deletes history rows older than the given cutoff for a specific point.
// Pass an empty pointPath to trim across all points.
func (s *Store) TrimHistory(pointPath string, before time.Time) error {
	if pointPath == "" {
		_, err := s.history.ExecContext(context.Background(),
			`DELETE FROM history WHERE ts < ?`, before.UnixMilli())
		return err
	}
	_, err := s.history.ExecContext(context.Background(),
		`DELETE FROM history WHERE point_path=? AND ts < ?`, pointPath, before.UnixMilli())
	return err
}
