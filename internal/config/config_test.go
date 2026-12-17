package config

import (
	"strings"
	"testing"
)

var allEnvKeys = []string{
	"APP_NAME", "APP_VERSION", "APP_ENV", "LOG_LEVEL",
	"SERVER_HOST", "SERVER_PORT", "SERVER_READ_TIMEOUT", "SERVER_WRITE_TIMEOUT",
	"SERVER_IDLE_TIMEOUT", "SERVER_SHUTDOWN_TIMEOUT", "SERVER_MAX_BODY_BYTES",
	"JWT_SECRET", "JWT_ISSUER", "JWT_ACCESS_TTL", "JWT_REFRESH_TTL", "BCRYPT_COST",
	"DATABASE_URL", "DATABASE_CONNECT_TIMEOUT",
	"SIGNALING_ADDR", "SIGNALING_NODE_ID", "SIGNALING_TICKET_TTL",
	"REDIS_URL", "NATS_URL",
	"TURN_ENABLED", "TURN_URLS", "TURN_SECRET", "TURN_REALM", "TURN_TTL", "TURN_QUOTA_PER_DEVICE",
	"CORS_ALLOWED_ORIGINS", "CORS_ALLOWED_METHODS", "CORS_ALLOWED_HEADERS",
	"CORS_EXPOSED_HEADERS", "CORS_ALLOW_CREDENTIALS", "CORS_MAX_AGE",
	"RATE_LIMIT_ENABLED", "RATE_LIMIT_RPS", "RATE_LIMIT_BURST",
}

func setupEnv(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, key := range allEnvKeys {
		t.Setenv(key, "")
	}
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("DATABASE_URL", "postgres://tuth:tuth@localhost:5432/tuth?sslmode=disable")
}

func TestLoadDefaults(t *testing.T) {
	setupEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Fatalf("default port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.App.Environment != "development" {
		t.Fatalf("default environment = %q, want development", cfg.App.Environment)
	}
	if cfg.Addr() != "0.0.0.0:8080" {
		t.Fatalf("Addr() = %q, want 0.0.0.0:8080", cfg.Addr())
	}
	if cfg.RateLimit.Enabled != true {
		t.Fatal("rate limit should be enabled by default")
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	setupEnv(t)
	t.Setenv("JWT_SECRET", "too-short")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for short JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("error = %q, want mention of JWT_SECRET", err)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	setupEnv(t)
	t.Setenv("DATABASE_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("error = %q, want mention of DATABASE_URL", err)
	}
}

func TestLoadRejectsTURNEnabledWithoutSecret(t *testing.T) {
	setupEnv(t)
	t.Setenv("TURN_ENABLED", "true")
	t.Setenv("TURN_URLS", "turn:turn.example.com:3478")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for TURN_ENABLED without TURN_SECRET")
	}
	if !strings.Contains(err.Error(), "TURN_SECRET") {
		t.Fatalf("error = %q, want mention of TURN_SECRET", err)
	}
}

func TestLoadRejectsInvalidNumber(t *testing.T) {
	setupEnv(t)
	t.Setenv("SERVER_PORT", "not-a-number")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for invalid SERVER_PORT")
	}
	if !strings.Contains(err.Error(), "SERVER_PORT") {
		t.Fatalf("error = %q, want mention of SERVER_PORT", err)
	}
}

func TestLoadRejectsWildcardOriginWithCredentials(t *testing.T) {
	setupEnv(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	t.Setenv("CORS_ALLOW_CREDENTIALS", "true")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for wildcard origin with credentials")
	}
	if !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
		t.Fatalf("error = %q, want mention of CORS_ALLOWED_ORIGINS", err)
	}
}
