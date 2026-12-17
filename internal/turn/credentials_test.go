package turn

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestGenerateCredentials(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	creds, err := GenerateCredentials("test-secret", "device-1", []string{"turn:turn.example.com:3478"}, 10*time.Minute, now)
	if err != nil {
		t.Fatalf("GenerateCredentials() error = %v", err)
	}

	wantUsername := "1700000600:device-1"
	if creds.Username != wantUsername {
		t.Fatalf("username = %q, want %q", creds.Username, wantUsername)
	}
	if !creds.ExpiresAt.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("expires_at = %v", creds.ExpiresAt)
	}
	if len(creds.URLs) != 1 || creds.URLs[0] != "turn:turn.example.com:3478" {
		t.Fatalf("urls = %v", creds.URLs)
	}

	mac := hmac.New(sha1.New, []byte("test-secret"))
	mac.Write([]byte(wantUsername))
	wantPassword := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if creds.Password != wantPassword {
		t.Fatalf("password = %q, want %q", creds.Password, wantPassword)
	}
	if !strings.HasSuffix(creds.Username, ":device-1") {
		t.Fatalf("username must embed device id, got %q", creds.Username)
	}
}

func TestGenerateCredentialsValidation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	urls := []string{"turn:turn.example.com:3478"}

	if _, err := GenerateCredentials("", "device-1", urls, time.Minute, now); err == nil {
		t.Fatal("expected error for empty secret")
	}
	if _, err := GenerateCredentials("secret", "", urls, time.Minute, now); err == nil {
		t.Fatal("expected error for empty device id")
	}
	if _, err := GenerateCredentials("secret", "device-1", urls, 0, now); err == nil {
		t.Fatal("expected error for non-positive ttl")
	}
}

func TestGenerateCredentialsPerDevice(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	urls := []string{"turn:turn.example.com:3478"}

	a, err := GenerateCredentials("secret", "device-a", urls, time.Minute, now)
	if err != nil {
		t.Fatalf("GenerateCredentials() error = %v", err)
	}
	b, err := GenerateCredentials("secret", "device-b", urls, time.Minute, now)
	if err != nil {
		t.Fatalf("GenerateCredentials() error = %v", err)
	}
	if a.Password == b.Password {
		t.Fatal("expected different passwords for different devices")
	}
}
