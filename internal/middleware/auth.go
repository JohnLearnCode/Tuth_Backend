package middleware

import (
	"net/http"
	"strings"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/reqctx"
)

// RequireAuth rejects requests without a valid access token and stores the
// authenticated user on the request context.
func RequireAuth(tokens *identity.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := authenticate(r, tokens)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}

			ctx := reqctx.WithUser(r.Context(), reqctx.AuthUser{
				ID:       claims.UserID,
				Username: claims.Username,
				Role:     claims.Role,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func authenticate(r *http.Request, tokens *identity.TokenManager) (*identity.Claims, error) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return nil, apperror.Unauthorized("missing authorization header")
	}

	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return nil, apperror.Unauthorized("invalid authorization header format")
	}

	return tokens.ParseAccess(strings.TrimSpace(token))
}
