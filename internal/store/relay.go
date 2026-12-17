package store

import (
	"context"
	"time"
)

type RelayRegion struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Continent string    `json:"continent,omitempty"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
}

type RelayNode struct {
	ID              string     `json:"id"`
	RegionCode      string     `json:"region_code"`
	Hostname        string     `json:"hostname"`
	PublicIP        string     `json:"public_ip,omitempty"`
	Port            int        `json:"port"`
	Status          string     `json:"status"`
	Capacity        int        `json:"capacity"`
	ActiveSessions  int        `json:"active_sessions"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type RelayStore interface {
	CreateRelayRegion(ctx context.Context, region *RelayRegion) error
	ListRelayRegions(ctx context.Context, onlyEnabled bool) ([]RelayRegion, error)
	RelayRegionByCode(ctx context.Context, code string) (*RelayRegion, error)

	CreateRelayNode(ctx context.Context, node *RelayNode) error
	ListRelayNodes(ctx context.Context, regionCode string) ([]RelayNode, error)
	RelayNodeByID(ctx context.Context, id string) (*RelayNode, error)
	UpdateRelayNode(ctx context.Context, node *RelayNode) error
}
