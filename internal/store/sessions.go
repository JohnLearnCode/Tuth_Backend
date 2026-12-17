package store

import (
	"context"
	"encoding/json"
	"time"
)

type RemoteSession struct {
	ID              string     `json:"id"`
	HostDeviceID    string     `json:"host_device_id"`
	HostDeviceName  string     `json:"host_device_name,omitempty"`
	GuestUserID     string     `json:"guest_user_id,omitempty"`
	GuestUsername   string     `json:"guest_username,omitempty"`
	OrganizationID  string     `json:"organization_id,omitempty"`
	RelayRegionCode string     `json:"relay_region_code,omitempty"`
	RelayNodeID     string     `json:"relay_node_id,omitempty"`
	Permission      string     `json:"permission"`
	Status          string     `json:"status"`
	Transport       string     `json:"transport,omitempty"`
	EndReason       string     `json:"end_reason,omitempty"`
	ClientName      string     `json:"client_name,omitempty"`
	ClientVersion   string     `json:"client_version,omitempty"`
	GuestIP         string     `json:"guest_ip,omitempty"`
	RequestedAt     time.Time  `json:"requested_at"`
	ConnectedAt     *time.Time `json:"connected_at,omitempty"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	DurationSeconds int        `json:"duration_seconds"`
	AvgFPS          float64    `json:"avg_fps,omitempty"`
	AvgBitrateKbps  int        `json:"avg_bitrate_kbps,omitempty"`
	AvgRTTMs        float64    `json:"avg_rtt_ms,omitempty"`
	PacketLossPct   float64    `json:"packet_loss_pct,omitempty"`
	BytesSent       int64      `json:"bytes_sent,omitempty"`
	BytesReceived   int64      `json:"bytes_received,omitempty"`
	VideoCodec      string     `json:"video_codec,omitempty"`
	Resolution      string     `json:"resolution,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type SessionEvent struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"session_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

type SessionStore interface {
	CreateSession(ctx context.Context, session *RemoteSession) error
	SessionByID(ctx context.Context, id string) (*RemoteSession, error)
	ListSessionsForUser(ctx context.Context, userID string, limit int) ([]RemoteSession, error)
	UpdateSession(ctx context.Context, session *RemoteSession) error
	AddSessionEvent(ctx context.Context, sessionID, eventType string, payload any) error
	ListSessionEvents(ctx context.Context, sessionID string, limit int) ([]SessionEvent, error)
}
