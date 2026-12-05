package requestinfo

import (
	"context"
	"net/netip"
)

type (
	originalPeerKey struct{}
	torCircuitIDKey struct{}
	torRequestKey   struct{}
	geoContentKey   struct{}
	trustedProxyKey struct{}
	clientIPKey     struct{}
)

func WithOriginalPeer(ctx context.Context, peer string) context.Context {
	return context.WithValue(ctx, originalPeerKey{}, peer)
}

func OriginalPeer(ctx context.Context) string {
	peer, _ := ctx.Value(originalPeerKey{}).(string)
	return peer
}

func WithTrustedProxy(ctx context.Context, trusted bool) context.Context {
	return context.WithValue(ctx, trustedProxyKey{}, trusted)
}

func HasTrustedProxyDecision(ctx context.Context) bool {
	_, exists := ctx.Value(trustedProxyKey{}).(bool)
	return exists
}

func IsTrustedProxy(ctx context.Context) bool {
	trusted, _ := ctx.Value(trustedProxyKey{}).(bool)
	return trusted
}

func WithClientIP(ctx context.Context, address netip.Addr) context.Context {
	return context.WithValue(ctx, clientIPKey{}, address)
}

func ClientIP(ctx context.Context) (netip.Addr, bool) {
	address, ok := ctx.Value(clientIPKey{}).(netip.Addr)
	return address, ok && address.IsValid()
}

func WithTorCircuitID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, torCircuitIDKey{}, id)
}

func TorCircuitID(ctx context.Context) string {
	id, _ := ctx.Value(torCircuitIDKey{}).(string)
	return id
}

func WithTorRequest(ctx context.Context) context.Context {
	return context.WithValue(ctx, torRequestKey{}, true)
}

func IsTorRequest(ctx context.Context) bool {
	isTor, _ := ctx.Value(torRequestKey{}).(bool)
	return isTor
}

func WithGeoIPContentRestrictions(ctx context.Context, ids map[string]struct{}) context.Context {
	return context.WithValue(ctx, geoContentKey{}, ids)
}

func GeoIPContentRestrictions(ctx context.Context) map[string]struct{} {
	ids, _ := ctx.Value(geoContentKey{}).(map[string]struct{})
	return ids
}
