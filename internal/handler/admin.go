package handler

import (
	"net/http"

	"github.com/tuth/backend/internal/httpx"
)

func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) error {
	limit := queryLimit(r, 50, 200)
	action := r.URL.Query().Get("action")
	resourceType := r.URL.Query().Get("resource_type")

	logs, err := h.audit.ListAuditLogs(r.Context(), limit, action, resourceType)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, logs)
	return nil
}
