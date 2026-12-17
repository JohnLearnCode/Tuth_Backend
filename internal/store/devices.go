package store

import (
	"context"
	"time"
)

type Device struct {
	ID             string     `json:"id"`
	OwnerID        string     `json:"owner_id"`
	OrganizationID string     `json:"organization_id,omitempty"`
	Name           string     `json:"name"`
	Fingerprint    string     `json:"fingerprint"`
	Hostname       string     `json:"hostname,omitempty"`
	OS             string     `json:"os,omitempty"`
	OSVersion      string     `json:"os_version,omitempty"`
	Arch           string     `json:"arch,omitempty"`
	AppVersion     string     `json:"app_version,omitempty"`
	CPUModel       string     `json:"cpu_model,omitempty"`
	GPUModel       string     `json:"gpu_model,omitempty"`
	RAMMB          int        `json:"ram_mb,omitempty"`
	Status         string     `json:"status"`
	LastSeenAt     *time.Time `json:"last_seen_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type DeviceAccessGrant struct {
	ID              string     `json:"id"`
	DeviceID        string     `json:"device_id"`
	UserID          string     `json:"user_id"`
	Permission      string     `json:"permission"`
	GrantedBy       string     `json:"granted_by,omitempty"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	GranteeUsername string     `json:"grantee_username,omitempty"`
	GranteeEmail    string     `json:"grantee_email,omitempty"`
}

type DeviceShareLink struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"device_id"`
	CreatedBy  string     `json:"created_by,omitempty"`
	TokenHash  string     `json:"-"`
	Permission string     `json:"permission"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	MaxUses    int        `json:"max_uses"`
	UseCount   int        `json:"use_count"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type DeviceToken struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"device_id"`
	Label      string     `json:"label"`
	TokenHash  string     `json:"-"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type DeviceStore interface {
	CreateDevice(ctx context.Context, device *Device) error
	DeviceByID(ctx context.Context, id string) (*Device, error)
	ListDevicesByOwner(ctx context.Context, ownerID string) ([]Device, error)
	ListSharedDevices(ctx context.Context, userID string) ([]Device, error)
	ListDevicesByOrganization(ctx context.Context, orgID string) ([]Device, error)
	UpdateDevice(ctx context.Context, device *Device) error
	DeleteDevice(ctx context.Context, id string) error
	HeartbeatDevice(ctx context.Context, id, status string) error

	UpsertDeviceGrant(ctx context.Context, grant *DeviceAccessGrant) error
	ListDeviceGrants(ctx context.Context, deviceID string) ([]DeviceAccessGrant, error)
	ActiveDeviceGrant(ctx context.Context, deviceID, userID string) (*DeviceAccessGrant, error)
	RevokeDeviceGrant(ctx context.Context, deviceID, userID string) error

	CreateDeviceShareLink(ctx context.Context, link *DeviceShareLink) error
	ListDeviceShareLinks(ctx context.Context, deviceID string) ([]DeviceShareLink, error)
	RevokeDeviceShareLink(ctx context.Context, deviceID, linkID string) error
	RedeemDeviceShareLink(ctx context.Context, tokenHash, userID string) (*Device, error)

	CreateDeviceToken(ctx context.Context, token *DeviceToken) error
	ListDeviceTokens(ctx context.Context, deviceID string) ([]DeviceToken, error)
	RevokeDeviceToken(ctx context.Context, deviceID, tokenID string) error
	AuthenticateDeviceToken(ctx context.Context, tokenHash string) (*Device, error)

	AddDeviceFavorite(ctx context.Context, userID, deviceID string) error
	RemoveDeviceFavorite(ctx context.Context, userID, deviceID string) error
	ListFavoriteDevices(ctx context.Context, userID string) ([]Device, error)
}
