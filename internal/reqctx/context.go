package reqctx

import "context"

type contextKey int

const (
	requestIDKey contextKey = iota
	userKey
	deviceKey
)

type AuthUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type DeviceAuth struct {
	ID      string
	OwnerID string
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func WithUser(ctx context.Context, user AuthUser) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func User(ctx context.Context) (AuthUser, bool) {
	user, ok := ctx.Value(userKey).(AuthUser)
	return user, ok
}

func WithDevice(ctx context.Context, device DeviceAuth) context.Context {
	return context.WithValue(ctx, deviceKey, device)
}

func Device(ctx context.Context) (DeviceAuth, bool) {
	device, ok := ctx.Value(deviceKey).(DeviceAuth)
	return device, ok
}
