package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *PostgresStore) CreateAuditLog(ctx context.Context, log *AuditLog) error {
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now().UTC()
	}
	metadata := string(log.Metadata)
	if metadata == "" {
		metadata = "{}"
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO audit_logs (
			actor_user_id, actor_device_id, organization_id, action,
			resource_type, resource_id, metadata, ip_address, user_agent, created_at
		) VALUES (
			NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4,
			NULLIF($5, ''), NULLIF($6, ''), $7::jsonb, NULLIF($8, '')::inet, NULLIF($9, ''), $10
		)
		RETURNING id`,
		log.ActorUserID, log.ActorDeviceID, log.OrganizationID, log.Action,
		log.ResourceType, log.ResourceID, metadata, log.IPAddress, log.UserAgent, log.CreatedAt,
	).Scan(&log.ID)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListAuditLogs(ctx context.Context, limit int, action, resourceType string) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 50
	}

	var (
		conditions []string
		args       []any
	)
	if action != "" {
		args = append(args, action)
		conditions = append(conditions, fmt.Sprintf("action = $%d", len(args)))
	}
	if resourceType != "" {
		args = append(args, resourceType)
		conditions = append(conditions, fmt.Sprintf("resource_type = $%d", len(args)))
	}
	args = append(args, limit)

	query := `
		SELECT id, COALESCE(actor_user_id, ''), COALESCE(actor_device_id, ''), COALESCE(organization_id, ''),
		       action, COALESCE(resource_type, ''), COALESCE(resource_id, ''),
		       metadata::text, COALESCE(ip_address::text, ''), COALESCE(user_agent, ''), created_at
		FROM audit_logs`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	logs := make([]AuditLog, 0)
	for rows.Next() {
		var (
			entry    AuditLog
			metadata string
		)
		if err := rows.Scan(
			&entry.ID, &entry.ActorUserID, &entry.ActorDeviceID, &entry.OrganizationID,
			&entry.Action, &entry.ResourceType, &entry.ResourceID,
			&metadata, &entry.IPAddress, &entry.UserAgent, &entry.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan audit log: %w", err)
		}
		entry.Metadata = json.RawMessage(metadata)
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit logs: %w", err)
	}
	return logs, nil
}
