package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
)

func currentUser(r *http.Request) (reqctx.AuthUser, error) {
	user, ok := reqctx.User(r.Context())
	if !ok {
		return reqctx.AuthUser{}, apperror.Unauthorized("authentication required")
	}
	return user, nil
}

func mapStoreError(err error, notFoundMsg string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return apperror.NotFound(notFoundMsg)
	}
	if _, ok := apperror.As(err); ok {
		return err
	}
	return apperror.Internal(err)
}

// asAppError returns err unchanged if it is already an *apperror.Error,
// otherwise wraps it as an internal error.
func asAppError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := apperror.As(err); ok {
		return err
	}
	return apperror.Internal(err)
}

func queryLimit(r *http.Request, def, max int) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

func validateExpiresAt(t *time.Time) error {
	if t == nil {
		return nil
	}
	if !t.After(time.Now()) {
		return apperror.Validation(map[string]string{"expires_at": "must be in the future"})
	}
	return nil
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (h *Handler) writeAudit(r *http.Request, entry store.AuditLog, metadata map[string]any) {
	if h.audit == nil {
		return
	}
	if metadata != nil {
		raw, err := json.Marshal(metadata)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to encode audit metadata", "error", err)
			return
		}
		entry.Metadata = raw
	}
	if entry.Metadata == nil {
		entry.Metadata = json.RawMessage(`{}`)
	}
	if entry.IPAddress == "" {
		entry.IPAddress = requestIP(r)
	}
	if entry.UserAgent == "" {
		entry.UserAgent = r.UserAgent()
	}
	if err := h.audit.CreateAuditLog(r.Context(), &entry); err != nil {
		slog.ErrorContext(r.Context(), "failed to write audit log", "error", err, "action", entry.Action)
	}
}

// auditUser logs an action performed by an authenticated user.
func (h *Handler) auditUser(r *http.Request, actor reqctx.AuthUser, orgID, action, resourceType, resourceID string, metadata map[string]any) {
	h.writeAudit(r, store.AuditLog{
		ActorUserID:    actor.ID,
		OrganizationID: orgID,
		Action:         action,
		ResourceType:   resourceType,
		ResourceID:     resourceID,
	}, metadata)
}

func (h *Handler) loadDevice(ctx context.Context, id string) (*store.Device, error) {
	device, err := h.devices.DeviceByID(ctx, id)
	if err != nil {
		return nil, mapStoreError(err, "device not found")
	}
	return device, nil
}
