package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/validate"
)

type createDeviceRequest struct {
	Name           string `json:"name" validate:"required,min=1,max=100"`
	Fingerprint    string `json:"fingerprint" validate:"required,min=8,max=128"`
	Hostname       string `json:"hostname" validate:"omitempty,max=255"`
	OS             string `json:"os" validate:"omitempty,max=32"`
	OSVersion      string `json:"os_version" validate:"omitempty,max=64"`
	Arch           string `json:"arch" validate:"omitempty,max=16"`
	AppVersion     string `json:"app_version" validate:"omitempty,max=32"`
	CPUModel       string `json:"cpu_model" validate:"omitempty,max=128"`
	GPUModel       string `json:"gpu_model" validate:"omitempty,max=128"`
	RAMMB          int    `json:"ram_mb" validate:"omitempty,min=0"`
	OrganizationID string `json:"organization_id" validate:"omitempty"`
}

type updateDeviceRequest struct {
	Name       string `json:"name" validate:"omitempty,min=1,max=100"`
	Hostname   string `json:"hostname" validate:"omitempty,max=255"`
	OS         string `json:"os" validate:"omitempty,max=32"`
	OSVersion  string `json:"os_version" validate:"omitempty,max=64"`
	Arch       string `json:"arch" validate:"omitempty,max=16"`
	AppVersion string `json:"app_version" validate:"omitempty,max=32"`
	CPUModel   string `json:"cpu_model" validate:"omitempty,max=128"`
	GPUModel   string `json:"gpu_model" validate:"omitempty,max=128"`
	RAMMB      *int   `json:"ram_mb"`
}

type heartbeatRequest struct {
	Status string `json:"status" validate:"omitempty,oneof=online busy"`
}

type attachOrganizationRequest struct {
	OrganizationID string `json:"organization_id" validate:"required"`
}

func (h *Handler) devicePermission(ctx context.Context, user reqctx.AuthUser, device *store.Device) (string, bool, error) {
	if device.OwnerID == user.ID {
		return "admin", true, nil
	}

	grant, err := h.devices.ActiveDeviceGrant(ctx, device.ID, user.ID)
	if err == nil {
		return grant.Permission, false, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return "", false, apperror.Internal(err)
	}

	if device.OrganizationID != "" {
		member, err := h.organizations.OrganizationMember(ctx, device.OrganizationID, user.ID)
		if err == nil && member.Status == "active" {
			if member.Role == "owner" || member.Role == "admin" {
				return "admin", false, nil
			}
			return "control", false, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", false, apperror.Internal(err)
		}
	}

	return "", false, apperror.Forbidden("you do not have access to this device")
}

func (h *Handler) requireDeviceAdmin(ctx context.Context, user reqctx.AuthUser, device *store.Device) error {
	permission, _, err := h.devicePermission(ctx, user, device)
	if err != nil {
		return err
	}
	if permission != "admin" {
		return apperror.Forbidden("device admin permission required")
	}
	return nil
}

func ensureDeviceOwner(device *store.Device, userID string) error {
	if device.OwnerID != userID {
		return apperror.Forbidden("only the device owner can perform this action")
	}
	return nil
}

func (h *Handler) CreateDevice(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req createDeviceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	if req.OrganizationID != "" {
		if _, err := h.requireOrgAdmin(r.Context(), req.OrganizationID, user.ID); err != nil {
			return err
		}
	}

	device := &store.Device{
		OwnerID:        user.ID,
		OrganizationID: req.OrganizationID,
		Name:           req.Name,
		Fingerprint:    req.Fingerprint,
		Hostname:       req.Hostname,
		OS:             req.OS,
		OSVersion:      req.OSVersion,
		Arch:           req.Arch,
		AppVersion:     req.AppVersion,
		CPUModel:       req.CPUModel,
		GPUModel:       req.GPUModel,
		RAMMB:          req.RAMMB,
		Status:         "offline",
	}
	if err := h.devices.CreateDevice(r.Context(), device); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.create",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"name": device.Name, "fingerprint": device.Fingerprint})

	httpx.Created(w, r, device)
	return nil
}

func (h *Handler) ListDevices(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	devices, err := h.devices.ListDevicesByOwner(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, devices)
	return nil
}

func (h *Handler) ListSharedDevices(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	devices, err := h.devices.ListSharedDevices(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, devices)
	return nil
}

func (h *Handler) GetDevice(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if _, _, err := h.devicePermission(r.Context(), user, device); err != nil {
		return err
	}

	httpx.OK(w, r, device)
	return nil
}

func (h *Handler) UpdateDevice(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := ensureDeviceOwner(device, user.ID); err != nil {
		return err
	}

	var req updateDeviceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if req.RAMMB != nil && *req.RAMMB < 0 {
		return apperror.Validation(map[string]string{"ram_mb": "must be at least 0"})
	}

	if req.Name != "" {
		device.Name = req.Name
	}
	if req.Hostname != "" {
		device.Hostname = req.Hostname
	}
	if req.OS != "" {
		device.OS = req.OS
	}
	if req.OSVersion != "" {
		device.OSVersion = req.OSVersion
	}
	if req.Arch != "" {
		device.Arch = req.Arch
	}
	if req.AppVersion != "" {
		device.AppVersion = req.AppVersion
	}
	if req.CPUModel != "" {
		device.CPUModel = req.CPUModel
	}
	if req.GPUModel != "" {
		device.GPUModel = req.GPUModel
	}
	if req.RAMMB != nil {
		device.RAMMB = *req.RAMMB
	}

	if err := h.devices.UpdateDevice(r.Context(), device); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.update",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, nil)

	httpx.OK(w, r, device)
	return nil
}

func (h *Handler) DeleteDevice(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := ensureDeviceOwner(device, user.ID); err != nil {
		return err
	}

	if err := h.devices.DeleteDevice(r.Context(), device.ID); err != nil {
		return mapStoreError(err, "device not found")
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.delete",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, nil)

	httpx.NoContent(w)
	return nil
}

func (h *Handler) HeartbeatDevice(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := ensureDeviceOwner(device, user.ID); err != nil {
		return err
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

	if err := h.devices.HeartbeatDevice(r.Context(), device.ID, req.Status); err != nil {
		return mapStoreError(err, "device not found")
	}

	updated, err := h.loadDevice(r.Context(), device.ID)
	if err != nil {
		return err
	}
	httpx.OK(w, r, updated)
	return nil
}

func (h *Handler) AttachDeviceOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := ensureDeviceOwner(device, user.ID); err != nil {
		return err
	}

	var req attachOrganizationRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if _, err := h.requireOrgAdmin(r.Context(), req.OrganizationID, user.ID); err != nil {
		return err
	}

	device.OrganizationID = req.OrganizationID
	if err := h.devices.UpdateDevice(r.Context(), device); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "device.organization.attach",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, map[string]any{"organization_id": device.OrganizationID})

	httpx.OK(w, r, device)
	return nil
}

func (h *Handler) DetachDeviceOrganization(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	device, err := h.loadDevice(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if err := ensureDeviceOwner(device, user.ID); err != nil {
		return err
	}

	previousOrg := device.OrganizationID
	device.OrganizationID = ""
	if err := h.devices.UpdateDevice(r.Context(), device); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: previousOrg,
		Action:         "device.organization.detach",
		ResourceType:   "device",
		ResourceID:     device.ID,
	}, nil)

	httpx.OK(w, r, device)
	return nil
}
