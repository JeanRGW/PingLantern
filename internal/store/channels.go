package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// CreateChannel inserts a new notification channel.
func (s *Store) CreateChannel(ctx context.Context, c NotificationChannel) (NotificationChannel, error) {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Config == nil {
		c.Config = map[string]any{}
	}
	cfgJSON, err := json.Marshal(c.Config)
	if err != nil {
		return NotificationChannel{}, fmt.Errorf("marshal channel config: %w", err)
	}
	now := time.Now().UTC()
	c.CreatedAt = now
	c.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO notification_channels (id, name, type, config_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.Name, c.Type, string(cfgJSON), boolToInt(c.Enabled),
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return NotificationChannel{}, err
	}
	return c, nil
}

// UpdateChannel modifies an existing notification channel.
func (s *Store) UpdateChannel(ctx context.Context, c NotificationChannel) (NotificationChannel, error) {
	if _, err := s.GetChannel(ctx, c.ID); err != nil {
		return NotificationChannel{}, err
	}
	if c.Config == nil {
		c.Config = map[string]any{}
	}
	cfgJSON, err := json.Marshal(c.Config)
	if err != nil {
		return NotificationChannel{}, err
	}
	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `
		UPDATE notification_channels
		SET name = ?, type = ?, config_json = ?, enabled = ?, updated_at = ?
		WHERE id = ?
	`, c.Name, c.Type, string(cfgJSON), boolToInt(c.Enabled), now.Format(time.RFC3339Nano), c.ID)
	if err != nil {
		return NotificationChannel{}, err
	}
	return s.GetChannel(ctx, c.ID)
}

// DeleteChannel deletes a notification channel by ID.
func (s *Store) DeleteChannel(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM notification_channels WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetChannel fetches a single notification channel.
func (s *Store) GetChannel(ctx context.Context, id string) (NotificationChannel, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, type, config_json, enabled, created_at, updated_at
		FROM notification_channels WHERE id = ?
	`, id)
	c, err := scanChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return NotificationChannel{}, ErrNotFound
	}
	return c, err
}

// ListChannels returns all notification channels (optionally only enabled ones).
func (s *Store) ListChannels(ctx context.Context, enabledOnly bool) ([]NotificationChannel, error) {
	query := `SELECT id, name, type, config_json, enabled, created_at, updated_at FROM notification_channels`
	if enabledOnly {
		query += ` WHERE enabled = 1`
	}
	query += ` ORDER BY created_at ASC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]NotificationChannel, 0)
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanChannel(row scannable) (NotificationChannel, error) {
	var (
		c                 NotificationChannel
		cfgRaw            string
		enabled           int
		createdRaw, updAt sql.NullString
	)
	if err := row.Scan(&c.ID, &c.Name, &c.Type, &cfgRaw, &enabled, &createdRaw, &updAt); err != nil {
		return NotificationChannel{}, err
	}
	c.Enabled = enabled == 1
	c.Config = map[string]any{}
	if cfgRaw != "" {
		_ = json.Unmarshal([]byte(cfgRaw), &c.Config)
	}
	if t := parseTime(createdRaw); t != nil {
		c.CreatedAt = *t
	}
	if t := parseTime(updAt); t != nil {
		c.UpdatedAt = *t
	}
	return c, nil
}
