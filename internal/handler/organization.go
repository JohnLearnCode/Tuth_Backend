package handler

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}[a-z0-9]$`)

type createOrganizationRequest struct {
	Name string `json:"name" validate:"required,min=1,max=100"`
	Slug string `json:"slug" validate:"required,min=2,max=64"`
}

type updateOrganizationRequest struct {
	Name string `json:"name" validate:"omitempty,min=1,max=100"`
	Slug string `json:"slug" validate:"omitempty,min=2,max=64"`
}

type updateMemberRoleRequest struct {
	Role string `json:"role" validate:"required,oneof=admin member"`
}

func validateSlug(slug string) error {
	if !slugPattern.MatchString(slug) {
		return apperror.Validation(map[string]string{
			"slug": "must contain only lowercase letters, numbers and hyphens",
		})
	}
	return nil
}

func (h *Handler) requireOrgMember(ctx context.Context, orgID, userID string) (*store.OrganizationMember, error) {
	member, err := h.organizations.OrganizationMember(ctx, orgID, userID)
	if err != nil {
		return nil, mapStoreError(err, "organization not found")
	}
	if member.Status != "active" {
		return nil, apperror.Forbidden("organization membership is not active")
	}
	return member, nil
}

func (h *Handler) requireOrgAdmin(ctx context.Context, orgID, userID string) (*store.OrganizationMember, error) {
	member, err := h.requireOrgMember(ctx, orgID, userID)
	if err != nil {
		return nil, err
	}
	if member.Role != "owner" && member.Role != "admin" {
		return nil, apperror.Forbidden("organization admin role required")
	}
	return member, nil
}

func (h *Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req createOrganizationRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if err := validateSlug(slug); err != nil {
		return err
	}

	org := &store.Organization{
		ID:      utils.NewID(),
		Name:    strings.TrimSpace(req.Name),
		Slug:    slug,
		OwnerID: user.ID,
	}
	if err := h.organizations.CreateOrganization(r.Context(), org); err != nil {
		return asAppError(err)
	}

	h.auditUser(r, user, org.ID, "organization.create", "organization", org.ID, map[string]any{"slug": org.Slug})

	httpx.Created(w, r, org)
	return nil
}

func (h *Handler) ListOrganizations(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgs, err := h.organizations.ListOrganizationsByUser(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, orgs)
	return nil
}

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgMember(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	org, err := h.organizations.OrganizationByID(r.Context(), orgID)
	if err != nil {
		return mapStoreError(err, "organization not found")
	}
	httpx.OK(w, r, org)
	return nil
}

func (h *Handler) UpdateOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgAdmin(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	var req updateOrganizationRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	org, err := h.organizations.OrganizationByID(r.Context(), orgID)
	if err != nil {
		return mapStoreError(err, "organization not found")
	}
	if req.Name != "" {
		org.Name = strings.TrimSpace(req.Name)
	}
	if req.Slug != "" {
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		if err := validateSlug(slug); err != nil {
			return err
		}
		org.Slug = slug
	}

	if err := h.organizations.UpdateOrganization(r.Context(), org); err != nil {
		return asAppError(err)
	}
	h.auditUser(r, user, org.ID, "organization.update", "organization", org.ID, nil)

	httpx.OK(w, r, org)
	return nil
}

func (h *Handler) DeleteOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	member, err := h.requireOrgMember(r.Context(), orgID, user.ID)
	if err != nil {
		return err
	}
	if member.Role != "owner" {
		return apperror.Forbidden("only the organization owner can delete the organization")
	}

	if err := h.organizations.DeleteOrganization(r.Context(), orgID); err != nil {
		return mapStoreError(err, "organization not found")
	}
	h.auditUser(r, user, orgID, "organization.delete", "organization", orgID, nil)

	httpx.NoContent(w)
	return nil
}

func (h *Handler) ListOrganizationMembers(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgMember(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	members, err := h.organizations.ListOrganizationMembers(r.Context(), orgID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, members)
	return nil
}

func (h *Handler) UpdateOrganizationMemberRole(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgAdmin(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	var req updateMemberRoleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	targetUserID := chi.URLParam(r, "userId")
	org, err := h.organizations.OrganizationByID(r.Context(), orgID)
	if err != nil {
		return mapStoreError(err, "organization not found")
	}
	if org.OwnerID == targetUserID {
		return apperror.BadRequest("cannot change the organization owner's role")
	}

	if err := h.organizations.UpdateOrganizationMemberRole(r.Context(), orgID, targetUserID, req.Role); err != nil {
		return mapStoreError(err, "organization member not found")
	}

	member, err := h.organizations.OrganizationMember(r.Context(), orgID, targetUserID)
	if err != nil {
		return mapStoreError(err, "organization member not found")
	}

	h.auditUser(r, user, orgID, "organization.member.role_update", "organization_member", targetUserID,
		map[string]any{"role": req.Role})

	httpx.OK(w, r, member)
	return nil
}

func (h *Handler) RemoveOrganizationMember(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	actor, err := h.requireOrgMember(r.Context(), orgID, user.ID)
	if err != nil {
		return err
	}

	targetUserID := chi.URLParam(r, "userId")
	org, err := h.organizations.OrganizationByID(r.Context(), orgID)
	if err != nil {
		return mapStoreError(err, "organization not found")
	}
	if org.OwnerID == targetUserID {
		return apperror.BadRequest("cannot remove the organization owner")
	}
	if targetUserID != user.ID && actor.Role != "owner" && actor.Role != "admin" {
		return apperror.Forbidden("organization admin role required")
	}

	if err := h.organizations.RemoveOrganizationMember(r.Context(), orgID, targetUserID); err != nil {
		return mapStoreError(err, "organization member not found")
	}
	h.auditUser(r, user, orgID, "organization.member.remove", "organization_member", targetUserID, nil)

	httpx.NoContent(w)
	return nil
}

func (h *Handler) ListOrganizationDevices(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	orgID := chi.URLParam(r, "id")
	if _, err := h.requireOrgMember(r.Context(), orgID, user.ID); err != nil {
		return err
	}

	devices, err := h.devices.ListDevicesByOrganization(r.Context(), orgID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, devices)
	return nil
}
