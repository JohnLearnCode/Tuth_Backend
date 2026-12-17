package handler

import (
	"net/http"
	"time"

	"github.com/tuth/backend/internal/httpx"
)

type HealthResponse struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	Version   string    `json:"version"`
	Uptime    string    `json:"uptime"`
	Timestamp time.Time `json:"timestamp"`
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) error {
	httpx.OK(w, r, HealthResponse{
		Status:    "ok",
		Service:   h.cfg.App.Name,
		Version:   h.cfg.App.Version,
		Uptime:    time.Since(h.startedAt).Round(time.Second).String(),
		Timestamp: time.Now().UTC(),
	})
	return nil
}
