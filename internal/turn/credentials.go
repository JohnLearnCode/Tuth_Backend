// Package turn implements TURN/STUN control-plane helpers.
//
// Files in this layer:
//   - credentials.go: ephemeral coturn REST API credentials (HMAC-SHA1, TTL)
//   - (Phase 5) node selection / quota / provider integration
package turn

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"strconv"
	"time"
)

// Credentials are ephemeral TURN credentials for a single device/session.
type Credentials struct {
	URLs      []string  `json:"urls"`
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	ExpiresAt time.Time `json:"expires_at"`
	TTL       time.Duration `json:"-"`
}

// GenerateCredentials creates coturn static-auth-secret credentials using the
// standard REST API algorithm: username = "<unix-expiry>:<deviceID>",
// password = base64(hmac-sha1(secret, username)).
func GenerateCredentials(secret, deviceID string, urls []string, ttl time.Duration, now time.Time) (*Credentials, error) {
	if secret == "" {
		return nil, errors.New("turn: secret is required")
	}
	if deviceID == "" {
		return nil, errors.New("turn: device id is required")
	}
	if ttl <= 0 {
		return nil, errors.New("turn: ttl must be positive")
	}

	expiresAt := now.Add(ttl)
	username := strconv.FormatInt(expiresAt.Unix(), 10) + ":" + deviceID
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(username))
	password := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	copied := make([]string, len(urls))
	copy(copied, urls)

	return &Credentials{
		URLs:      copied,
		Username:  username,
		Password:  password,
		ExpiresAt: expiresAt.UTC(),
		TTL:       ttl,
	}, nil
}
