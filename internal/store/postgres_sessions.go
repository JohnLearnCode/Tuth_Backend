package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/utils"
)

const sessionSelect = `
	SELECT s.id, s.host_device_id, d.name, COALESCE(s.guest_user_id, ''), COALESCE(u.username, ''),
	       COALESCE(s.organization_id, ''), COALESCE(s.relay_region_code, ''), COALESCE(s.relay_node_id, ''),
	       s.permission, s.status, COALESCE(s.transport, ''), COALESCE(s.end_reason, ''),
	       COALESCE(s.client_name, ''), COALESCE(s.client_version, ''), COALESCE(s.guest_ip::text, ''),
	       s.requested_at, s.connected_at, s.ended_at, COALESCE(s.duration_seconds, 0),
	       COALESCE(s.avg_fps, 0), COALESCE(s.avg_bitrate_kbps, 0), COALESCE(s.avg_rtt_ms, 0),
	       COALESCE(s.packet_loss_pct, 0), COALESCE(s.bytes_sent, 0), COALESCE(s.bytes_received, 0),
	       COALESCE(s.video_codec, ''), COALESCE(s.resolution, ''), s.updated_at
	FROM remote_sessions s
	JOIN devices d ON d.id = s.host_device_id
	LEFT JOIN users u ON u.id = s.guest_user_id`

func scanSessionRow(row scanner) (*RemoteSession, error) {
	var s RemoteSession
	err := row.Scan(
		&s.ID, &s.HostDeviceID, &s.HostDeviceName, &s.GuestUserID, &s.GuestUsername,
		&s.OrganizationID, &s.RelayRegionCode, &s.RelayNodeID,
		&s.Permission, &s.Status, &s.Transport, &s.EndReason,
		&s.ClientName, &s.ClientVersion, &s.GuestIP,
		&s.RequestedAt, &s.ConnectedAt, &s.EndedAt, &s.DurationSeconds,
		&s.AvgFPS, &s.AvgBitrateKbps, &s.AvgRTTMs,
		&s.PacketLossPct, &s.BytesSent, &s.BytesReceived,
		&s.VideoCodec, &s.Resolution, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan session: %w", err)
	}
	return &s, nil
}

func (s *PostgresStore) CreateSession(ctx context.Context, session *RemoteSession) error {
	if session.ID == "" {
		session.ID = utils.NewID()
	}
	if session.Permission == "" {
		session.Permission = "control"
	}
	if session.Status == "" {
		session.Status = "pending"
	}
	now := time.Now().UTC()
	if session.RequestedAt.IsZero() {
		session.RequestedAt = now
	}
	if session.UpdatedAt.IsZero() {
		session.UpdatedAt = now
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO remote_sessions (
			id, host_device_id, guest_user_id, organization_id, permission, status,
			client_name, client_version, guest_ip, requested_at, updated_at
		) VALUES (
			$1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6,
			NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, '')::inet, $10, $11
		)
		RETURNING requested_at, updated_at`,
		session.ID, session.HostDeviceID, session.GuestUserID, session.OrganizationID,
		session.Permission, session.Status, session.ClientName, session.ClientVersion,
		session.GuestIP, session.RequestedAt, session.UpdatedAt,
	).Scan(&session.RequestedAt, &session.UpdatedAt)
	if err != nil {
		if foreignKeyViolation(err) {
			return apperror.BadRequest("host device does not exist")
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid session")
		}
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *PostgresStore) SessionByID(ctx context.Context, id string) (*RemoteSession, error) {
	row := s.pool.QueryRow(ctx, sessionSelect+` WHERE s.id = $1`, id)
	return scanSessionRow(row)
}

func (s *PostgresStore) ListSessionsForUser(ctx context.Context, userID string, limit int) ([]RemoteSession, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		sessionSelect+`
		WHERE s.guest_user_id = $1 OR d.owner_id = $1
		ORDER BY s.requested_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]RemoteSession, 0)
	for rows.Next() {
		session, err := scanSessionRow(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, *session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}
	return sessions, nil
}

func (s *PostgresStore) UpdateSession(ctx context.Context, session *RemoteSession) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE remote_sessions SET
			relay_region_code = NULLIF($2, ''),
			relay_node_id = NULLIF($3, ''),
			transport = NULLIF($4, ''),
			status = $5,
			end_reason = NULLIF($6, ''),
			connected_at = $7,
			ended_at = $8,
			duration_seconds = $9,
			avg_fps = $10,
			avg_bitrate_kbps = $11,
			avg_rtt_ms = $12,
			packet_loss_pct = $13,
			bytes_sent = $14,
			bytes_received = $15,
			video_codec = NULLIF($16, ''),
			resolution = NULLIF($17, '')
		WHERE id = $1
		RETURNING updated_at`,
		session.ID, session.RelayRegionCode, session.RelayNodeID, session.Transport,
		session.Status, session.EndReason, session.ConnectedAt, session.EndedAt,
		session.DurationSeconds, session.AvgFPS, session.AvgBitrateKbps, session.AvgRTTMs,
		session.PacketLossPct, session.BytesSent, session.BytesReceived,
		session.VideoCodec, session.Resolution,
	).Scan(&session.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("referenced session resource does not exist")
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid session state or metrics")
		}
		return fmt.Errorf("update session: %w", err)
	}
	return nil
}

func (s *PostgresStore) AddSessionEvent(ctx context.Context, sessionID, eventType string, payload any) error {
	raw := []byte("{}")
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal session event payload: %w", err)
		}
		raw = encoded
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO session_events (session_id, event_type, payload)
		VALUES ($1, $2, $3::jsonb)`, sessionID, eventType, string(raw))
	if err != nil {
		if foreignKeyViolation(err) {
			return ErrNotFound
		}
		return fmt.Errorf("insert session event: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListSessionEvents(ctx context.Context, sessionID string, limit int) ([]SessionEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, session_id, event_type, payload::text, created_at
		FROM session_events
		WHERE session_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, fmt.Errorf("list session events: %w", err)
	}
	defer rows.Close()

	events := make([]SessionEvent, 0)
	for rows.Next() {
		var (
			e       SessionEvent
			payload string
		)
		if err := rows.Scan(&e.ID, &e.SessionID, &e.EventType, &payload, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan session event: %w", err)
		}
		e.Payload = json.RawMessage(payload)
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session events: %w", err)
	}
	return events, nil
}
