package repository

import (
	"context"
	"database/sql"
	"time"

	"timecapsule/internal/domain"
)

type PostgresRepo struct {
	db *sql.DB
}

func NewPostgresRepo(db *sql.DB) *PostgresRepo {
	return &PostgresRepo{db: db}
}

func toNullTime(t time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{Valid: false}
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

func fromNullTime(nt sql.NullTime) time.Time {
	if !nt.Valid {
		return time.Time{}
	}
	return nt.Time.UTC()
}

func (r *PostgresRepo) EnsureSchema(ctx context.Context) error {
	query := `
	CREATE TABLE IF NOT EXISTS capsules (
		id            TEXT PRIMARY KEY,
		ciphertext    TEXT NOT NULL,
		nonce         TEXT NOT NULL,
		unlock_at     TIMESTAMPTZ,
		heartbeat_sec INTEGER NOT NULL DEFAULT 0,
		last_ping_at  TIMESTAMPTZ,
		condition_url TEXT NOT NULL DEFAULT '',
		is_public     BOOLEAN NOT NULL DEFAULT FALSE,
		webhook_url   TEXT NOT NULL DEFAULT '',
		delivered     BOOLEAN NOT NULL DEFAULT FALSE
	);`
	_, err := r.db.ExecContext(ctx, query)
	return err
}

func (r *PostgresRepo) Create(ctx context.Context, c domain.Capsule) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO capsules (
			id, ciphertext, nonce, unlock_at, heartbeat_sec, last_ping_at,
			condition_url, is_public, webhook_url, delivered
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, FALSE)
	`,
		c.ID, c.Ciphertext, c.Nonce, toNullTime(c.UnlockAt), c.HeartbeatSec, toNullTime(c.LastPingAt),
		c.ConditionURL, c.IsPublic, c.WebhookURL,
	)
	return err
}

func (r *PostgresRepo) GetByID(ctx context.Context, id string) (domain.Capsule, error) {
	var c domain.Capsule
	var unlockAt, lastPing sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, ciphertext, nonce, unlock_at, heartbeat_sec, last_ping_at,
		       condition_url, is_public, webhook_url, delivered
		FROM capsules WHERE id = $1
	`, id).Scan(
		&c.ID, &c.Ciphertext, &c.Nonce, &unlockAt, &c.HeartbeatSec, &lastPing,
		&c.ConditionURL, &c.IsPublic, &c.WebhookURL, &c.Delivered,
	)
	if err == sql.ErrNoRows {
		return domain.Capsule{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Capsule{}, err
	}
	c.UnlockAt = fromNullTime(unlockAt)
	c.LastPingAt = fromNullTime(lastPing)
	return c, nil
}

func (r *PostgresRepo) ListPublic(ctx context.Context) ([]domain.Capsule, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, ciphertext, nonce, unlock_at, heartbeat_sec, last_ping_at,
		       condition_url, is_public, webhook_url, delivered
		FROM capsules WHERE is_public = TRUE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.Capsule, 0)
	for rows.Next() {
		var c domain.Capsule
		var unlockAt, lastPing sql.NullTime
		if err := rows.Scan(
			&c.ID, &c.Ciphertext, &c.Nonce, &unlockAt, &c.HeartbeatSec, &lastPing,
			&c.ConditionURL, &c.IsPublic, &c.WebhookURL, &c.Delivered,
		); err != nil {
			continue
		}
		c.UnlockAt = fromNullTime(unlockAt)
		c.LastPingAt = fromNullTime(lastPing)
		list = append(list, c)
	}
	return list, rows.Err()
}

func (r *PostgresRepo) Ping(ctx context.Context, id string, pingTime time.Time) error {
	var delivered bool
	err := r.db.QueryRowContext(ctx, `SELECT delivered FROM capsules WHERE id = $1`, id).Scan(&delivered)
	if err == sql.ErrNoRows {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	if delivered {
		return domain.ErrAlreadyUnlocked
	}
	_, err = r.db.ExecContext(ctx, `UPDATE capsules SET last_ping_at = $1 WHERE id = $2`, pingTime.UTC(), id)
	return err
}

func (r *PostgresRepo) FindPending(ctx context.Context) ([]domain.Capsule, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, ciphertext, nonce, unlock_at, heartbeat_sec, last_ping_at,
		       condition_url, is_public, webhook_url, delivered
		FROM capsules
		WHERE delivered = FALSE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pending []domain.Capsule
	for rows.Next() {
		var c domain.Capsule
		var unlockAt, lastPing sql.NullTime
		if err := rows.Scan(
			&c.ID, &c.Ciphertext, &c.Nonce, &unlockAt, &c.HeartbeatSec, &lastPing,
			&c.ConditionURL, &c.IsPublic, &c.WebhookURL, &c.Delivered,
		); err != nil {
			continue
		}
		c.UnlockAt = fromNullTime(unlockAt)
		c.LastPingAt = fromNullTime(lastPing)
		pending = append(pending, c)
	}
	return pending, rows.Err()
}

func (r *PostgresRepo) MarkDelivered(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE capsules SET delivered = TRUE WHERE id = $1`, id)
	return err
}