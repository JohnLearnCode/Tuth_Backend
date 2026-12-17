package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/reqctx"
)

type Envelope struct {
	Success   bool       `json:"success"`
	Data      any        `json:"data,omitempty"`
	Error     *ErrorBody `json:"error,omitempty"`
	RequestID string     `json:"request_id,omitempty"`
	Timestamp time.Time  `json:"timestamp"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Handler is an HTTP handler that returns an error instead of writing an error
// response itself. Wrap converts it into a standard http.HandlerFunc.
type Handler func(w http.ResponseWriter, r *http.Request) error

func Wrap(h Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			Error(w, r, err)
		}
	}
}

func JSON(w http.ResponseWriter, r *http.Request, status int, env Envelope) {
	env.RequestID = reqctx.RequestID(r.Context())
	env.Timestamp = time.Now().UTC()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if status == http.StatusNoContent {
		return
	}
	if err := json.NewEncoder(w).Encode(env); err != nil {
		slog.ErrorContext(r.Context(), "failed to encode response", "error", err, "request_id", env.RequestID)
	}
}

func OK(w http.ResponseWriter, r *http.Request, data any) {
	JSON(w, r, http.StatusOK, Envelope{Success: true, Data: data})
}

func Created(w http.ResponseWriter, r *http.Request, data any) {
	JSON(w, r, http.StatusCreated, Envelope{Success: true, Data: data})
}

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func Error(w http.ResponseWriter, r *http.Request, err error) {
	appErr, ok := apperror.As(err)
	if !ok {
		appErr = apperror.Internal(err)
	}

	if appErr.Status >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "request failed",
			"error", err,
			"code", appErr.Code,
			"request_id", reqctx.RequestID(r.Context()),
		)
	}

	body := &ErrorBody{
		Code:    string(appErr.Code),
		Message: appErr.Message,
	}
	if appErr.Status < http.StatusInternalServerError {
		body.Details = appErr.Details
	}

	JSON(w, r, appErr.Status, Envelope{Success: false, Error: body})
}
