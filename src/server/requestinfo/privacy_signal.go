package requestinfo

import (
	"context"
	"net/http"
)

type privacySignalKey struct{}

func WithPrivacySignal(ctx context.Context, signal string) context.Context {
	return context.WithValue(ctx, privacySignalKey{}, signal)
}

func PrivacySignal(ctx context.Context) string {
	signal, _ := ctx.Value(privacySignalKey{}).(string)
	return signal
}

func PrivacyOptOut(ctx context.Context) bool {
	return PrivacySignal(ctx) != ""
}

func WithoutOptionalPreferenceCookies(r *http.Request) *http.Request {
	if r == nil || !PrivacyOptOut(r.Context()) {
		return r
	}
	request := r.Clone(r.Context())
	request.Header = r.Header.Clone()
	request.Header.Del("Cookie")
	return request
}
