package store

import (
	"context"
	"database/sql"
	"math"
	"time"
)

// InsertCheckResult appends a check execution record.
func (s *Store) InsertCheckResult(ctx context.Context, r CheckResult) (CheckResult, error) {
	if r.CheckedAt.IsZero() {
		r.CheckedAt = time.Now().UTC()
	}
	var sslDays any
	if r.SSLDaysLeft != nil {
		sslDays = *r.SSLDaysLeft
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO check_results (
			monitor_id, status, status_code, latency_ms, dns_ms, tls_ms, ttfb_ms,
			error_message, ssl_days_left, checked_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		r.MonitorID, r.Status, r.StatusCode, r.LatencyMs, r.DNSMs, r.TLSMs, r.TTFBMs,
		r.ErrorMessage, sslDays, r.CheckedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return CheckResult{}, err
	}
	id, _ := res.LastInsertId()
	r.ID = id
	return r, nil
}

// ListCheckResults returns the most recent check results for a monitor.
func (s *Store) ListCheckResults(ctx context.Context, monitorID string, limit int) ([]CheckResult, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, monitor_id, status, status_code, latency_ms, dns_ms, tls_ms, ttfb_ms,
		       error_message, ssl_days_left, checked_at
		FROM check_results
		WHERE monitor_id = ?
		ORDER BY checked_at DESC
		LIMIT ?
	`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CheckResult, 0, limit)
	for rows.Next() {
		var (
			r          CheckResult
			sslDays    sql.NullInt64
			checkedRaw sql.NullString
		)
		if err := rows.Scan(
			&r.ID, &r.MonitorID, &r.Status, &r.StatusCode, &r.LatencyMs,
			&r.DNSMs, &r.TLSMs, &r.TTFBMs, &r.ErrorMessage, &sslDays, &checkedRaw,
		); err != nil {
			return nil, err
		}
		if sslDays.Valid {
			v := int(sslDays.Int64)
			r.SSLDaysLeft = &v
		}
		if t := parseTime(checkedRaw); t != nil {
			r.CheckedAt = *t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UptimePercentage calculates the percentage of UP checks since the given timestamp.
func (s *Store) UptimePercentage(ctx context.Context, monitorID string, since time.Time) (float64, error) {
	var total, up int
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(1),
			COALESCE(SUM(CASE WHEN status = 'up' THEN 1 ELSE 0 END), 0)
		FROM check_results
		WHERE monitor_id = ? AND checked_at >= ?
	`, monitorID, since.UTC().Format(time.RFC3339Nano)).Scan(&total, &up)
	if err != nil {
		return 0, err
	}
	if total == 0 {
		return 100.0, nil
	}
	pct := (float64(up) / float64(total)) * 100.0
	return math.Round(pct*100) / 100, nil
}

// HeartbeatBars aggregates check results into evenly sized time buckets for status page sparklines.
func (s *Store) HeartbeatBars(ctx context.Context, monitorID string, count int, bucketSize time.Duration) ([]HeartbeatBar, error) {
	if count <= 0 {
		count = 30
	}
	now := time.Now().UTC()
	start := now.Add(-time.Duration(count) * bucketSize)

	rows, err := s.db.QueryContext(ctx, `
		SELECT status, latency_ms, checked_at
		FROM check_results
		WHERE monitor_id = ? AND checked_at >= ?
		ORDER BY checked_at ASC
	`, monitorID, start.Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bars := make([]HeartbeatBar, count)
	latencySums := make([]int64, count)
	for i := 0; i < count; i++ {
		bars[i] = HeartbeatBar{
			BucketStart: start.Add(time.Duration(i) * bucketSize),
			Status:      "empty",
		}
	}

	for rows.Next() {
		var (
			status     string
			latency    int64
			checkedRaw sql.NullString
		)
		if err := rows.Scan(&status, &latency, &checkedRaw); err != nil {
			return nil, err
		}
		ts := parseTime(checkedRaw)
		if ts == nil {
			continue
		}
		idx := int(ts.Sub(start) / bucketSize)
		if idx < 0 {
			continue
		}
		if idx >= count {
			idx = count - 1
		}
		bars[idx].Total++
		latencySums[idx] += latency
		if status == StatusUp {
			bars[idx].Up++
		} else {
			bars[idx].Down++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range bars {
		if bars[i].Total == 0 {
			continue
		}
		bars[i].AvgLatency = latencySums[i] / int64(bars[i].Total)
		switch {
		case bars[i].Down == 0:
			bars[i].Status = "up"
		case bars[i].Up == 0:
			bars[i].Status = "down"
		default:
			bars[i].Status = "degraded"
		}
	}
	return bars, nil
}

// PurgeOlderThan deletes check results older than the cutoff timestamp.
func (s *Store) PurgeOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM check_results WHERE checked_at < ?
	`, cutoff.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
