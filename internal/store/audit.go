package store

import (
	"context"
	"encoding/json"
	"time"
)

type AuditLog struct {
	ID             int64           `json:"id"`
	ActorUserID    string          `json:"actor_user_id,omitempty"`
	ActorDeviceID  string          `json:"actor_device_id,omitempty"`
	OrganizationID string          `json:"organization_id,omitempty"`
	Action         string          `json:"action"`
	ResourceType   string          `json:"resource_type,omitempty"`
	ResourceID     string          `json:"resource_id,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	IPAddress      string          `json:"ip_address,omitempty"`
	UserAgent      string          `json:"user_agent,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

type AuditStore interface {
	CreateAuditLog(ctx context.Context, log *AuditLog) error
	ListAuditLogs(ctx context.Context, limit int, action, resourceType string) ([]AuditLog, error)
}
