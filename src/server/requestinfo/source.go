package requestinfo

import "context"

type sourceKey struct{}

// WithSource marks the entry point responsible for a request.
func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

// Source returns the request entry point when one was explicitly set.
func Source(ctx context.Context) string {
	source, _ := ctx.Value(sourceKey{}).(string)
	return source
}
