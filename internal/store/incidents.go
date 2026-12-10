package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// OpenIncident records a new open incident for a monitor if none is already open.
func (s *Store) OpenIncident(ctx context.Context, monitorID, monitorName, cause string, startedAt time.Time) (Incident, bool, error) {
	var existingID int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM incidents WHERE monitor_id = ? AND status = 'open' LIMIT 1
	`, monitorID).Scan(&existingID)
	if err == nil {
		inc, getErr := s.getIncident(ctx, existingID)
		return inc, false, getErr
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Incident{}, false, err
	}

	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO incidents (monitor_id, monitor_name, status, cause, started_at)
		VALUES (?, ?, 'open', ?, ?)
	`, monitorID, monitorName, cause, startedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return Incident{}, false, err
	}
	id, _ := res.LastInsertId()
	inc, err := s.getIncident(ctx, id)
	return inc, true, err
}

// ResolveOpenIncident marks the active incident for monitorID as resolved.
func (s *Store) ResolveOpenIncident(ctx context.Context, monitorID string, resolvedAt time.Time) (*Incident, error) {
	var (
		id         int64
		startedRaw sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, started_at FROM incidents WHERE monitor_id = ? AND status = 'open' ORDER BY started_at DESC LIMIT 1
	`, monitorID).Scan(&id, &startedRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if resolvedAt.IsZero() {
		resolvedAt = time.Now().UTC()
	}
	var dur int64
	if started := parseTime(startedRaw); started != nil {
		dur = max(int64(resolvedAt.Sub(*started).Seconds()), 0)
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE incidents
		SET status = 'resolved', resolved_at = ?, duration_seconds = ?
		WHERE id = ?
	`, resolvedAt.UTC().Format(time.RFC3339Nano), dur, id)
	if err != nil {
		return nil, err
	}
	inc, err := s.getIncident(ctx, id)
	if err != nil {
		return nil, err
	}
	return &inc, nil
}

// ListIncidents returns recent incidents (optionally restricted to public monitors).
func (s *Store) ListIncidents(ctx context.Context, publicOnly bool, limit int) ([]Incident, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `
		SELECT i.id, i.monitor_id, i.monitor_name, i.status, i.cause, i.started_at, i.resolved_at, i.duration_seconds
		FROM incidents i
	`
	if publicOnly {
		query += ` JOIN monitors m ON m.id = i.monitor_id WHERE m.public = 1 `
	}
	query += ` ORDER BY i.started_at DESC LIMIT ?`

	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Incident, 0)
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *Store) getIncident(ctx context.Context, id int64) (Incident, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, monitor_id, monitor_name, status, cause, started_at, resolved_at, duration_seconds
		FROM incidents WHERE id = ?
	`, id)
	return scanIncident(row)
}

func scanIncident(row scannable) (Incident, error) {
	var (
		inc                    Incident
		startedRaw, resolvedAt sql.NullString
	)
	if err := row.Scan(
		&inc.ID, &inc.MonitorID, &inc.MonitorName, &inc.Status,
		&inc.Cause, &startedRaw, &resolvedAt, &inc.DurationSeconds,
	); err != nil {
		return Incident{}, err
	}
	if t := parseTime(startedRaw); t != nil {
		inc.StartedAt = *t
	}
	inc.ResolvedAt = parseTime(resolvedAt)
	return inc, nil
}
