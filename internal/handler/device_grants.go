package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

type createGrantRequest struct {
	Email      string     `json:"email" validate:"required,email,max=254"`
	Permission string     `json:"permission" validate:"required,oneof=view control admin"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

func (h *Handler) ListDeviceGrants(w http.ResponseWriter, r *http.Request) error {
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

	grants, err := h.devices.ListDeviceGrants(r.Context(), device.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, grants)
	return nil
}

func (h *Handler) CreateDeviceGrant(w http.ResponseWriter, r *http.Request) error {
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

	var req createGrantRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if err := validateExpiresAt(req.ExpiresAt); err != nil {
		return err
	}

	target, err := h.users.FindByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.NotFound("user not found")
		}
		return apperror.Internal(err)
	}
	if target.ID == device.OwnerID {
		return apperror.BadRequest("cannot grant access to the device owner")
	}
	if target.ID == user.ID {
		return apperror.BadRequest("cannot grant access to yourself")
	}

	grant := &store.DeviceAccessGrant{
		ID:              utils.NewID(),
		DeviceID:        device.ID,
		UserID:          target.ID,
		Permission:      req.Permission,
		GrantedBy:       user.ID,
		ExpiresAt:       req.ExpiresAt,
		GranteeUsername: target.Username,
		GranteeEmail:    target.Email,
	}
	if err := h.devices.UpsertDeviceGrant(r.Context(), grant); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.grant.create",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"user_id": target.ID, "permission": req.Permission})

	httpx.Created(w, r, grant)
	return nil
}

func (h *Handler) RevokeDeviceGrant(w http.ResponseWriter, r *http.Request) error {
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

	targetUserID := chi.URLParam(r, "userId")
	if err := h.devices.RevokeDeviceGrant(r.Context(), device.ID, targetUserID); err != nil {
		return mapStoreError(err, "device grant not found")
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.grant.revoke",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"user_id": targetUserID})

	httpx.NoContent(w)
	return nil
}
