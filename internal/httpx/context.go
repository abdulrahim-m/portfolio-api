package httpx

import "context"

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyClientIP
	keyAdmin
)

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyRequestID, id)
}

func RequestID(ctx context.Context) string {
	s, _ := ctx.Value(keyRequestID).(string)
	return s
}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, keyClientIP, ip)
}

func ClientIP(ctx context.Context) string {
	s, _ := ctx.Value(keyClientIP).(string)
	return s
}

// WithAdmin marks the request as carrying a valid admin token.
func WithAdmin(ctx context.Context) context.Context {
	return context.WithValue(ctx, keyAdmin, true)
}

func IsAdmin(ctx context.Context) bool {
	b, _ := ctx.Value(keyAdmin).(bool)
	return b
}
