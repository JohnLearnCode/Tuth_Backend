package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/utils"
)

func (s *PostgresStore) CreateDeviceToken(ctx context.Context, token *DeviceToken) error {
	if token.ID == "" {
		token.ID = utils.NewID()
	}
	if token.Label == "" {
		token.Label = "default"
	}
	now := time.Now().UTC()
	if token.CreatedAt.IsZero() {
		token.CreatedAt = now
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO device_tokens (id, device_id, label, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at`,
		token.ID, token.DeviceID, token.Label, token.TokenHash, token.ExpiresAt, token.CreatedAt,
	)
	if err := row.Scan(&token.CreatedAt); err != nil {
		if foreignKeyViolation(err) {
			return apperror.BadRequest("device does not exist")
		}
		if uniqueViolation(err, nil) != nil {
			return apperror.Conflict("device token already exists")
		}
		return fmt.Errorf("insert device token: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListDeviceTokens(ctx context.Context, deviceID string) ([]DeviceToken, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, device_id, label, expires_at, last_used_at, revoked_at, created_at
		FROM device_tokens
		WHERE device_id = $1
		ORDER BY created_at DESC`, deviceID)
	if err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	defer rows.Close()

	tokens := make([]DeviceToken, 0)
	for rows.Next() {
		var t DeviceToken
		if err := rows.Scan(&t.ID, &t.DeviceID, &t.Label, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan device token: %w", err)
		}
		tokens = append(tokens, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate device tokens: %w", err)
	}
	return tokens, nil
}

func (s *PostgresStore) RevokeDeviceToken(ctx context.Context, deviceID, tokenID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE device_tokens SET revoked_at = now()
		WHERE id = $1 AND device_id = $2 AND revoked_at IS NULL`, tokenID, deviceID)
	if err != nil {
		return fmt.Errorf("revoke device token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) AuthenticateDeviceToken(ctx context.Context, tokenHash string) (*Device, error) {
	var tokenID, deviceID string
	err := s.pool.QueryRow(ctx, `
		SELECT id, device_id
		FROM device_tokens
		WHERE token_hash = $1
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > now())`, tokenHash,
	).Scan(&tokenID, &deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("authenticate device token: %w", err)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE device_tokens SET last_used_at = now() WHERE id = $1`, tokenID); err != nil {
		return nil, fmt.Errorf("touch device token: %w", err)
	}

	return s.DeviceByID(ctx, deviceID)
}
