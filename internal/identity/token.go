package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/tuth/backend/internal/utils"
)

// GenerateSecureToken returns a 256-bit random token encoded as hex (64 chars).
func GenerateSecureToken() (string, error) {
	token, err := utils.RandomHex(32)
	if err != nil {
		return "", fmt.Errorf("generate secure token: %w", err)
	}
	return token, nil
}

// HashToken returns the SHA-256 hex digest of a raw token for safe storage.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
