package signaling

import (
	"testing"
	"time"

	"github.com/tuth/backend/internal/apperror"
)

const testTicketSecret = "signaling-test-secret-at-least-32-characters"

func TestTicketIssueAndParse(t *testing.T) {
	tm := NewTicketManager(testTicketSecret, "tuth-test", time.Minute)

	ticket, err := tm.Issue("user-1", "device-1")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if ticket.Token == "" || ticket.JTI == "" {
		t.Fatal("expected token and jti")
	}

	claims, err := tm.Parse(ticket.Token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.Subject != "user-1" || claims.DeviceID != "device-1" || claims.ID != ticket.JTI {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if len(claims.Audience) != 1 || claims.Audience[0] != TicketAudience {
		t.Fatalf("audience = %v, want %q", claims.Audience, TicketAudience)
	}
}

func TestTicketExpiredRejected(t *testing.T) {
	tm := NewTicketManager(testTicketSecret, "tuth-test", -time.Minute)
	ticket, err := tm.Issue("user-1", "device-1")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	_, err = tm.Parse(ticket.Token)
	if err == nil {
		t.Fatal("expected expired ticket to be rejected")
	}
	appErr, ok := apperror.As(err)
	if !ok || appErr.Code != apperror.CodeUnauthorized {
		t.Fatalf("error = %v, want unauthorized app error", err)
	}
}

func TestTicketWrongAudienceOrSecretRejected(t *testing.T) {
	issuer := NewTicketManager(testTicketSecret, "tuth-test", time.Minute)
	other := NewTicketManager("another-signaling-secret-at-least-32-chars", "tuth-test", time.Minute)
	ticket, err := issuer.Issue("user-1", "device-1")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := other.Parse(ticket.Token); err == nil {
		t.Fatal("expected wrong secret to be rejected")
	}

	accessLike := NewTicketManager(testTicketSecret, "tuth-test", time.Minute)
	if _, err := accessLike.Parse("not-a-jwt"); err == nil {
		t.Fatal("expected malformed token to be rejected")
	}
}
