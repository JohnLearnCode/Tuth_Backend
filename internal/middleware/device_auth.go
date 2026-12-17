package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
)

type DeviceTokenAuthenticator interface {
	AuthenticateDeviceToken(ctx context.Context, tokenHash string) (*store.Device, error)
}

// RequireDeviceToken authenticates host agents using the X-Device-Token header
// and stores the device identity on the request context.
func RequireDeviceToken(authenticator DeviceTokenAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimSpace(r.Header.Get("X-Device-Token"))
			if raw == "" {
				httpx.Error(w, r, apperror.Unauthorized("missing device token"))
				return
			}

			device, err := authenticator.AuthenticateDeviceToken(r.Context(), identity.HashToken(raw))
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					httpx.Error(w, r, apperror.Unauthorized("invalid or expired device token"))
				} else {
					httpx.Error(w, r, apperror.Internal(err))
				}
				return
			}

			ctx := reqctx.WithDevice(r.Context(), reqctx.DeviceAuth{
				ID:      device.ID,
				OwnerID: device.OwnerID,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
