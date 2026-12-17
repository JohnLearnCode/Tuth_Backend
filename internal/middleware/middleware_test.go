package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tuth/backend/internal/reqctx"
)

func TestRequestIDPassesThroughValidHeader(t *testing.T) {
	var got string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = reqctx.RequestID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc-123")

	h.ServeHTTP(rec, req)

	if got != "abc-123" {
		t.Fatalf("context request id = %q, want abc-123", got)
	}
	if rec.Header().Get("X-Request-ID") != "abc-123" {
		t.Fatalf("response request id = %q, want abc-123", rec.Header().Get("X-Request-ID"))
	}
}

func TestRequestIDReplacesInvalidHeader(t *testing.T) {
	var got string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = reqctx.RequestID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "bad id!!")

	h.ServeHTTP(rec, req)

	if got == "" || got == "bad id!!" {
		t.Fatalf("expected generated request id, got %q", got)
	}
	if rec.Header().Get("X-Request-ID") != got {
		t.Fatalf("response request id = %q, want %q", rec.Header().Get("X-Request-ID"), got)
	}
}

func TestRecoveryReturnsJSON500(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	h := Recovery(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("body = %q, want INTERNAL_ERROR", rec.Body.String())
	}
}
