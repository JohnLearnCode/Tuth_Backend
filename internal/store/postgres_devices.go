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

const deviceColumnsQualified = `d.id, d.owner_id, COALESCE(d.organization_id, ''), d.name, d.fingerprint,
	COALESCE(d.hostname, ''), COALESCE(d.os, ''), COALESCE(d.os_version, ''), COALESCE(d.arch, ''),
	COALESCE(d.app_version, ''), COALESCE(d.cpu_model, ''), COALESCE(d.gpu_model, ''),
	COALESCE(d.ram_mb, 0), d.status, d.last_seen_at, d.created_at, d.updated_at`

func scanDeviceRow(row scanner) (*Device, error) {
	var d Device
	err := row.Scan(
		&d.ID, &d.OwnerID, &d.OrganizationID, &d.Name, &d.Fingerprint,
		&d.Hostname, &d.OS, &d.OSVersion, &d.Arch,
		&d.AppVersion, &d.CPUModel, &d.GPUModel,
		&d.RAMMB, &d.Status, &d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan device: %w", err)
	}
	return &d, nil
}

func (s *PostgresStore) queryDevices(ctx context.Context, query string, args ...any) ([]Device, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query devices: %w", err)
	}
	defer rows.Close()

	devices := make([]Device, 0)
	for rows.Next() {
		d, err := scanDeviceRow(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

func (s *PostgresStore) CreateDevice(ctx context.Context, device *Device) error {
	if device.ID == "" {
		device.ID = utils.NewID()
	}
	if device.Status == "" {
		device.Status = "offline"
	}
	now := time.Now().UTC()
	if device.CreatedAt.IsZero() {
		device.CreatedAt = now
	}
	if device.UpdatedAt.IsZero() {
		device.UpdatedAt = now
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO devices (
			id, owner_id, organization_id, name, fingerprint,
			hostname, os, os_version, arch, app_version, cpu_model, gpu_model,
			ram_mb, status, last_seen_at, created_at, updated_at
		) VALUES (
			$1, $2, NULLIF($3, ''), $4, $5,
			NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''),
			NULLIF($11, ''), NULLIF($12, ''),
			NULLIF($13, 0), $14, $15, $16, $17
		)`,
		device.ID, device.OwnerID, device.OrganizationID, device.Name, device.Fingerprint,
		device.Hostname, device.OS, device.OSVersion, device.Arch, device.AppVersion,
		device.CPUModel, device.GPUModel, device.RAMMB, device.Status, device.LastSeenAt,
		device.CreatedAt, device.UpdatedAt,
	)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"devices_owner_fingerprint_unique": "a device with this fingerprint is already registered",
		}); conflict != nil {
			return conflict
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("organization does not exist")
		}
		return fmt.Errorf("insert device: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeviceByID(ctx context.Context, id string) (*Device, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+deviceColumnsQualified+` FROM devices d WHERE d.id = $1`, id)
	return scanDeviceRow(row)
}

func (s *PostgresStore) ListDevicesByOwner(ctx context.Context, ownerID string) ([]Device, error) {
	return s.queryDevices(ctx,
		`SELECT `+deviceColumnsQualified+`
		 FROM devices d
		 WHERE d.owner_id = $1
		 ORDER BY d.created_at DESC`, ownerID)
}

func (s *PostgresStore) ListSharedDevices(ctx context.Context, userID string) ([]Device, error) {
	return s.queryDevices(ctx,
		`SELECT DISTINCT `+deviceColumnsQualified+`
		 FROM devices d
		 LEFT JOIN device_access_grants g
		   ON g.device_id = d.id
		  AND g.user_id = $1
		  AND g.revoked_at IS NULL
		  AND (g.expires_at IS NULL OR g.expires_at > now())
		 LEFT JOIN organization_members om
		   ON om.organization_id = d.organization_id
		  AND om.user_id = $1
		  AND om.status = 'active'
		 WHERE d.owner_id <> $1
		   AND (g.id IS NOT NULL OR om.user_id IS NOT NULL)
		 ORDER BY d.created_at DESC`, userID)
}

func (s *PostgresStore) ListDevicesByOrganization(ctx context.Context, orgID string) ([]Device, error) {
	return s.queryDevices(ctx,
		`SELECT `+deviceColumnsQualified+`
		 FROM devices d
		 WHERE d.organization_id = $1
		 ORDER BY d.created_at DESC`, orgID)
}

func (s *PostgresStore) UpdateDevice(ctx context.Context, device *Device) error {
	row := s.pool.QueryRow(ctx, `
		UPDATE devices SET
			name = $2,
			hostname = NULLIF($3, ''),
			os = NULLIF($4, ''),
			os_version = NULLIF($5, ''),
			arch = NULLIF($6, ''),
			app_version = NULLIF($7, ''),
			cpu_model = NULLIF($8, ''),
			gpu_model = NULLIF($9, ''),
			ram_mb = NULLIF($10, 0),
			organization_id = NULLIF($11, ''),
			status = $12,
			last_seen_at = $13
		WHERE id = $1
		RETURNING updated_at`,
		device.ID, device.Name, device.Hostname, device.OS, device.OSVersion, device.Arch,
		device.AppVersion, device.CPUModel, device.GPUModel, device.RAMMB, device.OrganizationID,
		device.Status, device.LastSeenAt,
	)
	if err := row.Scan(&device.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("organization does not exist")
		}
		return fmt.Errorf("update device: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeleteDevice(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete device: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) HeartbeatDevice(ctx context.Context, id, status string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE devices SET status = $2, last_seen_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("heartbeat device: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
