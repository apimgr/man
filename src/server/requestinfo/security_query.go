package requestinfo

import "context"

type (
	securityIDKey          struct{}
	securityStatusTokenKey struct{}
)

func WithSecurityID(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, securityIDKey{}, value)
}

func SecurityID(ctx context.Context) string {
	value, _ := ctx.Value(securityIDKey{}).(string)
	return value
}

func WithSecurityStatusToken(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, securityStatusTokenKey{}, value)
}

func SecurityStatusToken(ctx context.Context) string {
	value, _ := ctx.Value(securityStatusTokenKey{}).(string)
	return value
}
