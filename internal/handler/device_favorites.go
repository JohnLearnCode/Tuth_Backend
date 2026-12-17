package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/tuth/backend/internal/httpx"
)

func (h *Handler) AddDeviceFavorite(w http.ResponseWriter, r *http.Request) error {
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

	if err := h.devices.AddDeviceFavorite(r.Context(), user.ID, device.ID); err != nil {
		return asAppError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (h *Handler) RemoveDeviceFavorite(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	if err := h.devices.RemoveDeviceFavorite(r.Context(), user.ID, chi.URLParam(r, "id")); err != nil {
		return asAppError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (h *Handler) ListFavoriteDevices(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	devices, err := h.devices.ListFavoriteDevices(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, devices)
	return nil
}
