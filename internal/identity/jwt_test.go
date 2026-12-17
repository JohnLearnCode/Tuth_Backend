package identity

import (
	"testing"
	"time"

	"github.com/tuth/backend/internal/apperror"
)

const testSecret = "test-secret-that-is-at-least-32-characters-long"

func newTestManager(accessTTL, refreshTTL time.Duration) *TokenManager {
	return NewTokenManager(testSecret, "tuth-test", accessTTL, refreshTTL)
}

func TestGenerateAndParseTokens(t *testing.T) {
	tm := newTestManager(time.Minute, time.Hour)

	pair, err := tm.GeneratePair("user-1", "alice", "user")
	if err != nil {
		t.Fatalf("GeneratePair() error = %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatal("expected non-empty tokens")
	}
	if pair.TokenType != "Bearer" {
		t.Fatalf("TokenType = %q, want Bearer", pair.TokenType)
	}
	if pair.ExpiresIn != 60 {
		t.Fatalf("ExpiresIn = %d, want 60", pair.ExpiresIn)
	}

	claims, err := tm.ParseAccess(pair.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	if claims.UserID != "user-1" || claims.Username != "alice" || claims.Role != "user" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := tm.ParseRefresh(pair.AccessToken); err == nil {
		t.Fatal("expected access token to be rejected by ParseRefresh")
	}
	if _, err := tm.ParseAccess(pair.RefreshToken); err == nil {
		t.Fatal("expected refresh token to be rejected by ParseAccess")
	}

	if _, err := tm.ParseRefresh(pair.RefreshToken); err != nil {
		t.Fatalf("ParseRefresh() error = %v", err)
	}
}

func TestParseExpiredToken(t *testing.T) {
	tm := newTestManager(-time.Minute, time.Hour)

	pair, err := tm.GeneratePair("user-1", "alice", "user")
	if err != nil {
		t.Fatalf("GeneratePair() error = %v", err)
	}

	_, err = tm.ParseAccess(pair.AccessToken)
	if err == nil {
		t.Fatal("expected error for expired token")
	}
	appErr, ok := apperror.As(err)
	if !ok {
		t.Fatalf("expected *apperror.Error, got %T", err)
	}
	if appErr.Code != apperror.CodeUnauthorized {
		t.Fatalf("error code = %q, want %q", appErr.Code, apperror.CodeUnauthorized)
	}
}

func TestParseTokenWithWrongSecret(t *testing.T) {
	issuerA := newTestManager(time.Minute, time.Hour)
	issuerB := NewTokenManager("another-secret-that-is-at-least-32-chars", "tuth-test", time.Minute, time.Hour)

	pair, err := issuerA.GeneratePair("user-1", "alice", "user")
	if err != nil {
		t.Fatalf("GeneratePair() error = %v", err)
	}

	if _, err := issuerB.ParseAccess(pair.AccessToken); err == nil {
		t.Fatal("expected error for token signed with different secret")
	}
}
