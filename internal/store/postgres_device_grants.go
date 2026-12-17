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

const grantColumns = `g.id, g.device_id, g.user_id, g.permission, COALESCE(g.granted_by, ''),
	g.expires_at, g.revoked_at, g.created_at, g.updated_at, u.username, u.email`

func scanGrantRow(row scanner) (*DeviceAccessGrant, error) {
	var g DeviceAccessGrant
	err := row.Scan(
		&g.ID, &g.DeviceID, &g.UserID, &g.Permission, &g.GrantedBy,
		&g.ExpiresAt, &g.RevokedAt, &g.CreatedAt, &g.UpdatedAt, &g.GranteeUsername, &g.GranteeEmail,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan device grant: %w", err)
	}
	return &g, nil
}

func (s *PostgresStore) UpsertDeviceGrant(ctx context.Context, grant *DeviceAccessGrant) error {
	if grant.ID == "" {
		grant.ID = utils.NewID()
	}
	now := time.Now().UTC()
	if grant.CreatedAt.IsZero() {
		grant.CreatedAt = now
	}
	if grant.UpdatedAt.IsZero() {
		grant.UpdatedAt = now
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO device_access_grants (id, device_id, user_id, permission, granted_by, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8)
		ON CONFLICT (device_id, user_id) DO UPDATE SET
			permission = EXCLUDED.permission,
			granted_by = EXCLUDED.granted_by,
			expires_at = EXCLUDED.expires_at,
			revoked_at = NULL
		RETURNING id, created_at, updated_at`,
		grant.ID, grant.DeviceID, grant.UserID, grant.Permission, grant.GrantedBy,
		grant.ExpiresAt, grant.CreatedAt, grant.UpdatedAt,
	)
	if err := row.Scan(&grant.ID, &grant.CreatedAt, &grant.UpdatedAt); err != nil {
		if foreignKeyViolation(err) {
			return apperror.BadRequest("device or user does not exist")
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid device grant")
		}
		return fmt.Errorf("upsert device grant: %w", err)
	}
	grant.RevokedAt = nil
	return nil
}

func (s *PostgresStore) ListDeviceGrants(ctx context.Context, deviceID string) ([]DeviceAccessGrant, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+grantColumns+`
		FROM device_access_grants g
		JOIN users u ON u.id = g.user_id
		WHERE g.device_id = $1
		  AND g.revoked_at IS NULL
		  AND (g.expires_at IS NULL OR g.expires_at > now())
		ORDER BY g.created_at DESC`, deviceID)
	if err != nil {
		return nil, fmt.Errorf("list device grants: %w", err)
	}
	defer rows.Close()

	grants := make([]DeviceAccessGrant, 0)
	for rows.Next() {
		g, err := scanGrantRow(rows)
		if err != nil {
			return nil, err
		}
		grants = append(grants, *g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate device grants: %w", err)
	}
	return grants, nil
}

func (s *PostgresStore) ActiveDeviceGrant(ctx context.Context, deviceID, userID string) (*DeviceAccessGrant, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+grantColumns+`
		FROM device_access_grants g
		JOIN users u ON u.id = g.user_id
		WHERE g.device_id = $1
		  AND g.user_id = $2
		  AND g.revoked_at IS NULL
		  AND (g.expires_at IS NULL OR g.expires_at > now())`, deviceID, userID)
	return scanGrantRow(row)
}

func (s *PostgresStore) RevokeDeviceGrant(ctx context.Context, deviceID, userID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE device_access_grants SET revoked_at = now()
		WHERE device_id = $1 AND user_id = $2 AND revoked_at IS NULL`, deviceID, userID)
	if err != nil {
		return fmt.Errorf("revoke device grant: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
