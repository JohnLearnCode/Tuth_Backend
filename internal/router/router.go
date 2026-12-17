package router

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/config"
	"github.com/tuth/backend/internal/handler"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/middleware"
	"github.com/tuth/backend/internal/utils"
)

func New(cfg *config.Config, logger *slog.Logger, tokens *utils.TokenManager, h *handler.Handler) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recovery(logger))
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.LimitBody(cfg.Server.MaxBodyBytes))
	if cfg.RateLimit.Enabled {
		r.Use(middleware.RateLimit(cfg.RateLimit))
	}

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperror.NotFound("route not found"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperror.MethodNotAllowed("method not allowed"))
	})

	r.Get("/healthz", httpx.Wrap(h.Health))

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", httpx.Wrap(h.Register))
		r.Post("/auth/login", httpx.Wrap(h.Login))
		r.Post("/auth/refresh", httpx.Wrap(h.Refresh))

		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAuth(tokens))
			r.Get("/auth/me", httpx.Wrap(h.Me))
		})
	})

	return r
}
