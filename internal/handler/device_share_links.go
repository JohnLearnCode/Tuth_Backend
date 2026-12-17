package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

type createShareLinkRequest struct {
	Permission string     `json:"permission" validate:"required,oneof=view control"`
	ExpiresAt  *time.Time `json:"expires_at"`
	MaxUses    int        `json:"max_uses" validate:"omitempty,min=0"`
}

type shareLinkResponse struct {
	store.DeviceShareLink
	Token string `json:"token"`
}

type redeemShareLinkRequest struct {
	Token string `json:"token" validate:"required"`
}

func (h *Handler) CreateDeviceShareLink(w http.ResponseWriter, r *http.Request) error {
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

	var req createShareLinkRequest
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

	link := &store.DeviceShareLink{
		ID:         utils.NewID(),
		DeviceID:   device.ID,
		CreatedBy:  user.ID,
		TokenHash:  identity.HashToken(rawToken),
		Permission: req.Permission,
		ExpiresAt:  req.ExpiresAt,
		MaxUses:    req.MaxUses,
	}
	if err := h.devices.CreateDeviceShareLink(r.Context(), link); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.share_link.create",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"share_link_id": link.ID, "permission": link.Permission})

	httpx.Created(w, r, shareLinkResponse{DeviceShareLink: *link, Token: rawToken})
	return nil
}

func (h *Handler) ListDeviceShareLinks(w http.ResponseWriter, r *http.Request) error {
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

	links, err := h.devices.ListDeviceShareLinks(r.Context(), device.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, links)
	return nil
}

func (h *Handler) RevokeDeviceShareLink(w http.ResponseWriter, r *http.Request) error {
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

	linkID := chi.URLParam(r, "linkId")
	if err := h.devices.RevokeDeviceShareLink(r.Context(), device.ID, linkID); err != nil {
		return mapStoreError(err, "share link not found")
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.share_link.revoke",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"share_link_id": linkID})

	httpx.NoContent(w)
	return nil
}

func (h *Handler) RedeemDeviceShareLink(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req redeemShareLinkRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	device, err := h.devices.RedeemDeviceShareLink(r.Context(), identity.HashToken(req.Token), user.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.BadRequest("invalid or expired share link")
		}
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.share_link.redeem",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, nil)

	httpx.OK(w, r, device)
	return nil
}
