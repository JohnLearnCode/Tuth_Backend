package signaling

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/utils"
)

// TicketAudience is the JWT audience for signaling tickets.
const TicketAudience = "signaling"

type TicketManager struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

type Ticket struct {
	Token     string    `json:"token"`
	JTI       string    `json:"jti"`
	ExpiresAt time.Time `json:"expires_at"`
}

type TicketClaims struct {
	DeviceID string `json:"did,omitempty"`
	jwt.RegisteredClaims
}

func NewTicketManager(secret, issuer string, ttl time.Duration) *TicketManager {
	return &TicketManager{
		secret: []byte(secret),
		issuer: issuer,
		ttl:    ttl,
	}
}

// Issue creates a short-lived, one-time-intended signaling ticket. The caller
// stores its JTI in Redis for single-use enforcement.
func (m *TicketManager) Issue(userID, deviceID string) (*Ticket, error) {
	now := time.Now()
	expiresAt := now.Add(m.ttl)
	jti := utils.NewID()

	claims := TicketClaims{
		DeviceID: deviceID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{TicketAudience},
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return nil, fmt.Errorf("sign signaling ticket: %w", err)
	}

	return &Ticket{
		Token:     signed,
		JTI:       jti,
		ExpiresAt: expiresAt.UTC(),
	}, nil
}

// Parse verifies a signaling ticket and returns its claims.
func (m *TicketManager) Parse(tokenString string) (*TicketClaims, error) {
	claims := &TicketClaims{}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithAudience(TicketAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, apperror.Unauthorized("signaling ticket has expired")
		}
		return nil, apperror.Unauthorized("invalid signaling ticket")
	}
	if !token.Valid || claims.Subject == "" || claims.ID == "" {
		return nil, apperror.Unauthorized("invalid signaling ticket")
	}
	return claims, nil
}
