package router

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tuth/backend/internal/config"
	"github.com/tuth/backend/internal/handler"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/store"
)

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details map[string]string `json:"details"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

type authData struct {
	User struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	} `json:"user"`
	Tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
	} `json:"tokens"`
}

func testConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{
			Name:        "tuth-backend",
			Version:     "test",
			Environment: "development",
			LogLevel:    "error",
		},
		Server: config.ServerConfig{
			Host:            "127.0.0.1",
			Port:            8080,
			ReadTimeout:     time.Second,
			WriteTimeout:    time.Second,
			IdleTimeout:     time.Second,
			ShutdownTimeout: time.Second,
			MaxBodyBytes:    1 << 20,
		},
		Security: config.SecurityConfig{
			JWTSecret:       strings.Repeat("s", 32),
			JWTIssuer:       "tuth-test",
			AccessTokenTTL:  time.Minute,
			RefreshTokenTTL: time.Hour,
			BcryptCost:      4,
		},
		CORS: config.CORSConfig{
			AllowedOrigins:   []string{"http://localhost:3000"},
			AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
			AllowedHeaders:   []string{"Authorization", "Content-Type"},
			ExposedHeaders:   []string{"X-Request-ID"},
			AllowCredentials: true,
			MaxAge:           time.Hour,
		},
		RateLimit: config.RateLimitConfig{
			Enabled:           true,
			RequestsPerSecond: 1000,
			Burst:             1000,
		},
	}
}

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	cfg := testConfig()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := identity.NewTokenManager(
		cfg.Security.JWTSecret,
		cfg.Security.JWTIssuer,
		cfg.Security.AccessTokenTTL,
		cfg.Security.RefreshTokenTTL,
	)
	h := handler.New(cfg, handler.Stores{Users: store.NewMemoryStore()}, tokens)
	return New(cfg, logger, tokens, h)
}

func request(t *testing.T, srv http.Handler, method, path, body, token string) (*httptest.ResponseRecorder, apiEnvelope) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	var env apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s: failed to decode response body %q: %v", method, path, rec.Body.String(), err)
	}
	return rec, env
}

func TestAuthFlow(t *testing.T) {
	srv := newTestServer(t)

	// Register with an invalid password -> 422 with field details.
	rec, env := request(t, srv, http.MethodPost, "/api/v1/auth/register",
		`{"username":"alice","email":"alice@example.com","password":"short"}`, "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("register invalid status = %d, want 422", rec.Code)
	}
	if env.Error == nil || env.Error.Details["password"] == "" {
		t.Fatalf("expected password validation detail, got %+v", env.Error)
	}

	// Register valid user.
	rec, env = request(t, srv, http.MethodPost, "/api/v1/auth/register",
		`{"username":"alice","email":"Alice@Example.com","password":"supersecret"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var reg authData
	if err := json.Unmarshal(env.Data, &reg); err != nil {
		t.Fatalf("decode register data: %v", err)
	}
	if reg.User.Email != "alice@example.com" {
		t.Fatalf("email = %q, want normalized lowercase", reg.User.Email)
	}
	if reg.Tokens.AccessToken == "" || reg.Tokens.RefreshToken == "" {
		t.Fatal("expected tokens in register response")
	}
	if env.RequestID == "" {
		t.Fatal("expected request_id in response envelope")
	}

	// Duplicate registration -> 409.
	rec, env = request(t, srv, http.MethodPost, "/api/v1/auth/register",
		`{"username":"alice2","email":"alice@example.com","password":"supersecret"}`, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409", rec.Code)
	}
	if env.Error == nil || env.Error.Code != "CONFLICT" {
		t.Fatalf("duplicate register error = %+v, want CONFLICT", env.Error)
	}

	// Login with wrong password -> 401.
	rec, _ = request(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"alice@example.com","password":"wrong-password"}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login wrong password status = %d, want 401", rec.Code)
	}

	// Login valid.
	rec, env = request(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"alice@example.com","password":"supersecret"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var login authData
	if err := json.Unmarshal(env.Data, &login); err != nil {
		t.Fatalf("decode login data: %v", err)
	}

	// Protected route without token -> 401.
	rec, _ = request(t, srv, http.MethodGet, "/api/v1/auth/me", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me without token status = %d, want 401", rec.Code)
	}

	// Protected route with access token -> 200.
	rec, env = request(t, srv, http.MethodGet, "/api/v1/auth/me", "", login.Tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(env.Data, &me); err != nil {
		t.Fatalf("decode me data: %v", err)
	}
	if me.ID != reg.User.ID {
		t.Fatalf("me id = %q, want %q", me.ID, reg.User.ID)
	}

	// Refresh with refresh token -> 200 with a new pair.
	refreshBody := `{"refresh_token":"` + login.Tokens.RefreshToken + `"}`
	rec, env = request(t, srv, http.MethodPost, "/api/v1/auth/refresh", refreshBody, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var refreshed authData
	if err := json.Unmarshal(env.Data, &refreshed); err != nil {
		t.Fatalf("decode refresh data: %v", err)
	}
	if refreshed.Tokens.AccessToken == "" {
		t.Fatal("expected new access token from refresh")
	}

	// Using a refresh token as access token -> 401.
	rec, _ = request(t, srv, http.MethodGet, "/api/v1/auth/me", "", login.Tokens.RefreshToken)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me with refresh token status = %d, want 401", rec.Code)
	}
}

func TestHealthAndNotFound(t *testing.T) {
	srv := newTestServer(t)

	rec, env := request(t, srv, http.MethodGet, "/healthz", "", "")
	if rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("healthz status = %d, success = %v", rec.Code, env.Success)
	}

	rec, env = request(t, srv, http.MethodGet, "/does-not-exist", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d, want 404", rec.Code)
	}
	if env.Error == nil || env.Error.Code != "NOT_FOUND" {
		t.Fatalf("not found error = %+v, want NOT_FOUND", env.Error)
	}
}

func TestCORS(t *testing.T) {
	srv := newTestServer(t)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("allow origin = %q", got)
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("expected allow credentials header")
	}

	req = httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("disallowed origin status = %d, want 403", rec.Code)
	}
}
