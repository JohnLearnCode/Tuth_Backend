package handler

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

type createDeviceTokenRequest struct {
	Label     string     `json:"label" validate:"omitempty,max=64"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type deviceTokenResponse struct {
	store.DeviceToken
	Token string `json:"token"`
}

// devicePermission returns the caller's effective permission on a device and

func (h *Handler) CreateDeviceToken(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := h.requireDeviceAdmin(r.Context(), user, device); err != nil {
		return err
	}

	var req createDeviceTokenRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if err := validateExpiresAt(req.ExpiresAt); err != nil {
		return err
	}

	rawToken, err := identity.GenerateSecureToken()
	if err != nil {
		return apperror.Internal(err)
	}

	token := &store.DeviceToken{
		ID:        utils.NewID(),
		DeviceID:  device.ID,
		Label:     req.Label,
		TokenHash: identity.HashToken(rawToken),
		ExpiresAt: req.ExpiresAt,
	}
	if err := h.devices.CreateDeviceToken(r.Context(), token); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.token.create",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"token_id": token.ID})

	httpx.Created(w, r, deviceTokenResponse{DeviceToken: *token, Token: rawToken})
	return nil
}

func (h *Handler) ListDeviceTokens(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := h.requireDeviceAdmin(r.Context(), user, device); err != nil {
		return err
	}

	tokens, err := h.devices.ListDeviceTokens(r.Context(), device.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, tokens)
	return nil
}

func (h *Handler) RevokeDeviceToken(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := h.requireDeviceAdmin(r.Context(), user, device); err != nil {
		return err
	}

	tokenID := chi.URLParam(r, "tokenId")
	if err := h.devices.RevokeDeviceToken(r.Context(), device.ID, tokenID); err != nil {
		return mapStoreError(err, "device token not found")
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.token.revoke",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"token_id": tokenID})

	httpx.NoContent(w)
	return nil
}

func (h *Handler) AgentHeartbeat(w http.ResponseWriter, r *http.Request) error {
	deviceAuth, ok := reqctx.Device(r.Context())
	if !ok {
		return apperror.Unauthorized("device authentication required")
	}

	var req heartbeatRequest
	if err := httpx.DecodeJSONOptional(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if req.Status == "" {
		req.Status = "online"
	}

	if err := h.devices.HeartbeatDevice(r.Context(), deviceAuth.ID, req.Status); err != nil {
		return mapStoreError(err, "device not found")
	}

	device, err := h.devices.DeviceByID(r.Context(), deviceAuth.ID)
	if err != nil {
		return mapStoreError(err, "device not found")
	}
	httpx.OK(w, r, device)
	return nil
}
