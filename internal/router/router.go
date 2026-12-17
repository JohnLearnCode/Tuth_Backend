package router

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/config"
	"github.com/tuth/backend/internal/handler"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/middleware"
)

func New(cfg *config.Config, logger *slog.Logger, tokens *identity.TokenManager, h *handler.Handler) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recovery(logger))
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.LimitBody(cfg.Server.MaxBodyBytes))
	if cfg.RateLimit.Enabled {
		r.Use(middleware.RateLimit(cfg.RateLimit))
	}

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperror.NotFound("route not found"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperror.MethodNotAllowed("method not allowed"))
	})

	r.Get("/healthz", httpx.Wrap(h.Health))

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", httpx.Wrap(h.Register))
		r.Post("/auth/login", httpx.Wrap(h.Login))
		r.Post("/auth/refresh", httpx.Wrap(h.Refresh))

		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAuth(tokens))

			r.Get("/auth/me", httpx.Wrap(h.Me))

			// Devices
			r.Post("/devices", httpx.Wrap(h.CreateDevice))
			r.Get("/devices", httpx.Wrap(h.ListDevices))
			r.Get("/devices/shared", httpx.Wrap(h.ListSharedDevices))
			r.Get("/devices/{id}", httpx.Wrap(h.GetDevice))
			r.Patch("/devices/{id}", httpx.Wrap(h.UpdateDevice))
			r.Delete("/devices/{id}", httpx.Wrap(h.DeleteDevice))
			r.Post("/devices/{id}/heartbeat", httpx.Wrap(h.HeartbeatDevice))
			r.Post("/devices/{id}/organization", httpx.Wrap(h.AttachDeviceOrganization))
			r.Delete("/devices/{id}/organization", httpx.Wrap(h.DetachDeviceOrganization))
			r.Put("/devices/{id}/favorite", httpx.Wrap(h.AddDeviceFavorite))
			r.Delete("/devices/{id}/favorite", httpx.Wrap(h.RemoveDeviceFavorite))
			r.Get("/devices/{id}/grants", httpx.Wrap(h.ListDeviceGrants))
			r.Post("/devices/{id}/grants", httpx.Wrap(h.CreateDeviceGrant))
			r.Delete("/devices/{id}/grants/{userId}", httpx.Wrap(h.RevokeDeviceGrant))
			r.Get("/devices/{id}/share-links", httpx.Wrap(h.ListDeviceShareLinks))
			r.Post("/devices/{id}/share-links", httpx.Wrap(h.CreateDeviceShareLink))
			r.Delete("/devices/{id}/share-links/{linkId}", httpx.Wrap(h.RevokeDeviceShareLink))
			r.Post("/share-links/redeem", httpx.Wrap(h.RedeemDeviceShareLink))
			r.Get("/devices/{id}/tokens", httpx.Wrap(h.ListDeviceTokens))
			r.Post("/devices/{id}/tokens", httpx.Wrap(h.CreateDeviceToken))
			r.Delete("/devices/{id}/tokens/{tokenId}", httpx.Wrap(h.RevokeDeviceToken))
			r.Get("/favorites", httpx.Wrap(h.ListFavoriteDevices))

			// Organizations
			r.Post("/organizations", httpx.Wrap(h.CreateOrganization))
			r.Get("/organizations", httpx.Wrap(h.ListOrganizations))
			r.Get("/organizations/{id}", httpx.Wrap(h.GetOrganization))
			r.Patch("/organizations/{id}", httpx.Wrap(h.UpdateOrganization))
			r.Delete("/organizations/{id}", httpx.Wrap(h.DeleteOrganization))
			r.Get("/organizations/{id}/members", httpx.Wrap(h.ListOrganizationMembers))
			r.Patch("/organizations/{id}/members/{userId}", httpx.Wrap(h.UpdateOrganizationMemberRole))
			r.Delete("/organizations/{id}/members/{userId}", httpx.Wrap(h.RemoveOrganizationMember))
			r.Get("/organizations/{id}/invites", httpx.Wrap(h.ListOrganizationInvites))
			r.Post("/organizations/{id}/invites", httpx.Wrap(h.CreateOrganizationInvite))
			r.Delete("/organizations/{id}/invites/{inviteId}", httpx.Wrap(h.DeleteOrganizationInvite))
			r.Get("/organizations/{id}/devices", httpx.Wrap(h.ListOrganizationDevices))
			r.Post("/invites/accept", httpx.Wrap(h.AcceptOrganizationInvite))

			// Remote sessions
			r.Post("/sessions", httpx.Wrap(h.CreateSession))
			r.Get("/sessions", httpx.Wrap(h.ListSessions))
			r.Get("/sessions/{id}", httpx.Wrap(h.GetSession))
			r.Post("/sessions/{id}/accept", httpx.Wrap(h.AcceptSession))
			r.Post("/sessions/{id}/deny", httpx.Wrap(h.DenySession))
			r.Post("/sessions/{id}/connect", httpx.Wrap(h.ConnectSession))
			r.Post("/sessions/{id}/end", httpx.Wrap(h.EndSession))
			r.Get("/sessions/{id}/events", httpx.Wrap(h.ListSessionEvents))

			// Relay network (read)
			r.Get("/relay/regions", httpx.Wrap(h.ListRelayRegions))
			r.Get("/relay/nodes", httpx.Wrap(h.ListRelayNodes))

			// Friends
			r.Get("/friends", httpx.Wrap(h.ListFriends))
			r.Get("/friends/requests", httpx.Wrap(h.ListIncomingFriendRequests))
			r.Post("/friends/requests", httpx.Wrap(h.CreateFriendRequest))
			r.Post("/friends/requests/{userId}/accept", httpx.Wrap(h.AcceptFriendRequest))
			r.Delete("/friends/{userId}", httpx.Wrap(h.DeleteFriendship))

			// Admin
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireAdmin)
				r.Get("/admin/audit-logs", httpx.Wrap(h.ListAuditLogs))
				r.Post("/admin/relay/regions", httpx.Wrap(h.AdminCreateRelayRegion))
				r.Post("/admin/relay/nodes", httpx.Wrap(h.AdminCreateRelayNode))
				r.Patch("/admin/relay/nodes/{id}", httpx.Wrap(h.AdminUpdateRelayNode))
			})
		})

		// Host agent routes (device token auth)
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireDeviceToken(h))
			r.Post("/agent/heartbeat", httpx.Wrap(h.AgentHeartbeat))
		})
	})

	return r
}
