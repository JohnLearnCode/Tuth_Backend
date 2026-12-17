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

const shareLinkColumns = `id, device_id, COALESCE(created_by, ''), permission, expires_at,
	COALESCE(max_uses, 0), use_count, revoked_at, created_at`

func scanShareLinkRow(row scanner) (*DeviceShareLink, error) {
	var l DeviceShareLink
	err := row.Scan(&l.ID, &l.DeviceID, &l.CreatedBy, &l.Permission, &l.ExpiresAt,
		&l.MaxUses, &l.UseCount, &l.RevokedAt, &l.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan share link: %w", err)
	}
	return &l, nil
}

func (s *PostgresStore) CreateDeviceShareLink(ctx context.Context, link *DeviceShareLink) error {
	if link.ID == "" {
		link.ID = utils.NewID()
	}
	if link.Permission == "" {
		link.Permission = "control"
	}
	now := time.Now().UTC()
	if link.CreatedAt.IsZero() {
		link.CreatedAt = now
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO device_share_links (id, device_id, created_by, token_hash, permission, expires_at, max_uses, created_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, NULLIF($7, 0), $8)
		RETURNING created_at`,
		link.ID, link.DeviceID, link.CreatedBy, link.TokenHash, link.Permission,
		link.ExpiresAt, link.MaxUses, link.CreatedAt,
	)
	if err := row.Scan(&link.CreatedAt); err != nil {
		if foreignKeyViolation(err) {
			return apperror.BadRequest("device does not exist")
		}
		if uniqueViolation(err, nil) != nil {
			return apperror.Conflict("share link already exists")
		}
		return fmt.Errorf("insert share link: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListDeviceShareLinks(ctx context.Context, deviceID string) ([]DeviceShareLink, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+shareLinkColumns+`
		FROM device_share_links
		WHERE device_id = $1
		ORDER BY created_at DESC`, deviceID)
	if err != nil {
		return nil, fmt.Errorf("list share links: %w", err)
	}
	defer rows.Close()

	links := make([]DeviceShareLink, 0)
	for rows.Next() {
		l, err := scanShareLinkRow(rows)
		if err != nil {
			return nil, err
		}
		links = append(links, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate share links: %w", err)
	}
	return links, nil
}

func (s *PostgresStore) RevokeDeviceShareLink(ctx context.Context, deviceID, linkID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE device_share_links SET revoked_at = now()
		WHERE id = $1 AND device_id = $2 AND revoked_at IS NULL`, linkID, deviceID)
	if err != nil {
		return fmt.Errorf("revoke share link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) RedeemDeviceShareLink(ctx context.Context, tokenHash, userID string) (*Device, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin redeem share link: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		linkID, deviceID, permission, createdBy string
		expiresAt                               *time.Time
		maxUses, useCount                       int
	)
	err = tx.QueryRow(ctx, `
		SELECT id, device_id, permission, COALESCE(created_by, ''), expires_at,
		       COALESCE(max_uses, 0), use_count
		FROM device_share_links
		WHERE token_hash = $1 AND revoked_at IS NULL
		FOR UPDATE`, tokenHash,
	).Scan(&linkID, &deviceID, &permission, &createdBy, &expiresAt, &maxUses, &useCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load share link: %w", err)
	}

	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return nil, apperror.BadRequest("share link has expired")
	}
	if maxUses > 0 && useCount >= maxUses {
		return nil, apperror.BadRequest("share link has reached its maximum uses")
	}

	var ownerID string
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM devices WHERE id = $1`, deviceID).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load share link device: %w", err)
	}
	if ownerID == userID {
		return nil, apperror.BadRequest("cannot redeem your own share link")
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO device_access_grants (id, device_id, user_id, permission, granted_by, created_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), now())
		ON CONFLICT (device_id, user_id) DO UPDATE SET
			permission = EXCLUDED.permission,
			revoked_at = NULL,
			expires_at = NULL,
			granted_by = EXCLUDED.granted_by`,
		utils.NewID(), deviceID, userID, permission, createdBy,
	)
	if err != nil {
		return nil, fmt.Errorf("create grant from share link: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE device_share_links SET use_count = use_count + 1 WHERE id = $1`, linkID,
	); err != nil {
		return nil, fmt.Errorf("increment share link use_count: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit redeem share link: %w", err)
	}

	return s.DeviceByID(ctx, deviceID)
}
