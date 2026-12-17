package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

type createInviteRequest struct {
	Email          string `json:"email" validate:"required,email,max=254"`
	Role           string `json:"role" validate:"omitempty,oneof=admin member"`
	ExpiresInHours int    `json:"expires_in_hours" validate:"omitempty,min=1,max=720"`
}

type inviteResponse struct {
	store.OrganizationInvite
	Token string `json:"token"`
}

type acceptInviteRequest struct {
	Token string `json:"token" validate:"required"`
}

func (h *Handler) CreateOrganizationInvite(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgAdmin(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	var req createInviteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	role := req.Role
	if role == "" {
		role = "member"
	}
	hours := req.ExpiresInHours
	if hours == 0 {
		hours = 72
	}

	rawToken, err := identity.GenerateSecureToken()
	if err != nil {
		return apperror.Internal(err)
	}

	invite := &store.OrganizationInvite{
		ID:             utils.NewID(),
		OrganizationID: orgID,
		Email:          strings.ToLower(strings.TrimSpace(req.Email)),
		Role:           role,
		TokenHash:      identity.HashToken(rawToken),
		InvitedBy:      user.ID,
		ExpiresAt:      time.Now().UTC().Add(time.Duration(hours) * time.Hour),
	}
	if err := h.organizations.CreateOrganizationInvite(r.Context(), invite); err != nil {
		return asAppError(err)
	}

	h.auditUser(r, user, orgID, "organization.invite.create", "organization_invite", invite.ID,
		map[string]any{"email": invite.Email, "role": invite.Role})

	httpx.Created(w, r, inviteResponse{OrganizationInvite: *invite, Token: rawToken})
	return nil
}

func (h *Handler) ListOrganizationInvites(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgAdmin(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	invites, err := h.organizations.ListPendingOrganizationInvites(r.Context(), orgID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, invites)
	return nil
}

func (h *Handler) DeleteOrganizationInvite(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgAdmin(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	inviteID := chi.URLParam(r, "inviteId")
	if err := h.organizations.DeleteOrganizationInvite(r.Context(), orgID, inviteID); err != nil {
		return mapStoreError(err, "organization invite not found")
	}
	h.auditUser(r, user, orgID, "organization.invite.revoke", "organization_invite", inviteID, nil)

	httpx.NoContent(w)
	return nil
}

func (h *Handler) AcceptOrganizationInvite(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req acceptInviteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	invite, err := h.organizations.InviteByTokenHash(r.Context(), identity.HashToken(req.Token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.BadRequest("invalid invite token")
		}
		return apperror.Internal(err)
	}
	if invite.AcceptedAt != nil {
		return apperror.BadRequest("invite has already been accepted")
	}
	if !invite.ExpiresAt.After(time.Now()) {
		return apperror.BadRequest("invite has expired")
	}

	account, err := h.users.FindByID(r.Context(), user.ID)
	if err != nil {
		return apperror.Internal(err)
	}
	if !strings.EqualFold(account.Email, invite.Email) {
		return apperror.Forbidden("invite was issued for a different email address")
	}

	if err := h.organizations.AcceptOrganizationInvite(r.Context(), invite, user.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.BadRequest("invite has already been accepted")
		}
		return asAppError(err)
	}

	h.auditUser(r, user, invite.OrganizationID, "organization.invite.accept", "organization_invite", invite.ID,
		map[string]any{"role": invite.Role})

	httpx.OK(w, r, map[string]string{
		"organization_id": invite.OrganizationID,
		"role":            invite.Role,
	})
	return nil
}
