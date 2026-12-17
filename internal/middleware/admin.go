package middleware

import (
	"net/http"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/reqctx"
)

// RequireAdmin must be used after RequireAuth. It allows only users with the
// admin role.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := reqctx.User(r.Context())
		if !ok {
			httpx.Error(w, r, apperror.Unauthorized("authentication required"))
			return
		}
		if user.Role != "admin" {
			httpx.Error(w, r, apperror.Forbidden("admin role required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
