package store

import (
	"context"
	"fmt"

	"github.com/tuth/backend/internal/apperror"
)

func (s *PostgresStore) AddDeviceFavorite(ctx context.Context, userID, deviceID string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO device_favorites (user_id, device_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, userID, deviceID)
	if err != nil {
		if foreignKeyViolation(err) {
			return apperror.BadRequest("device does not exist")
		}
		return fmt.Errorf("add device favorite: %w", err)
	}
	return nil
}

func (s *PostgresStore) RemoveDeviceFavorite(ctx context.Context, userID, deviceID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM device_favorites WHERE user_id = $1 AND device_id = $2`, userID, deviceID)
	if err != nil {
		return fmt.Errorf("remove device favorite: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListFavoriteDevices(ctx context.Context, userID string) ([]Device, error) {
	return s.queryDevices(ctx,
		`SELECT `+deviceColumnsQualified+`
		 FROM device_favorites f
		 JOIN devices d ON d.id = f.device_id
		 WHERE f.user_id = $1
		 ORDER BY f.created_at DESC`, userID)
}
