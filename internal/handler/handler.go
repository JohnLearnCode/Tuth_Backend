package handler

import (
	"context"
	"time"

	"github.com/tuth/backend/internal/config"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/store"
)

type Stores struct {
	Users         store.UserStore
	Devices       store.DeviceStore
	Organizations store.OrganizationStore
	Sessions      store.SessionStore
	Relay         store.RelayStore
	Friendships   store.FriendshipStore
	Audit         store.AuditStore
}

type Handler struct {
	cfg           *config.Config
	tokens        *identity.TokenManager
	startedAt     time.Time
	users         store.UserStore
	devices       store.DeviceStore
	organizations store.OrganizationStore
	sessions      store.SessionStore
	relay         store.RelayStore
	friendships   store.FriendshipStore
	audit         store.AuditStore
}

func New(cfg *config.Config, stores Stores, tokens *identity.TokenManager) *Handler {
	return &Handler{
		cfg:           cfg,
		tokens:        tokens,
		startedAt:     time.Now(),
		users:         stores.Users,
		devices:       stores.Devices,
		organizations: stores.Organizations,
		sessions:      stores.Sessions,
		relay:         stores.Relay,
		friendships:   stores.Friendships,
		audit:         stores.Audit,
	}
}

// AuthenticateDeviceToken implements middleware.DeviceTokenAuthenticator.
func (h *Handler) AuthenticateDeviceToken(ctx context.Context, tokenHash string) (*store.Device, error) {
	return h.devices.AuthenticateDeviceToken(ctx, tokenHash)
}
