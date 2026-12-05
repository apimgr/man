package requestinfo

import (
	"context"
	"testing"
)

func TestOriginalPeerContext(t *testing.T) {
	ctx := context.Background()
	if got := OriginalPeer(ctx); got != "" {
		t.Fatalf("OriginalPeer(empty) = %q", got)
	}
	ctx = WithOriginalPeer(ctx, "127.0.0.1:8080")
	if got, want := OriginalPeer(ctx), "127.0.0.1:8080"; got != want {
		t.Fatalf("OriginalPeer = %q, want %q", got, want)
	}
}

func TestTrustedProxyDecisionContextDistinguishesFalseFromUnset(t *testing.T) {
	ctx := context.Background()
	if HasTrustedProxyDecision(ctx) || IsTrustedProxy(ctx) {
		t.Fatal("empty context should have no trusted proxy decision")
	}
	ctx = WithTrustedProxy(ctx, false)
	if !HasTrustedProxyDecision(ctx) || IsTrustedProxy(ctx) {
		t.Fatal("explicit untrusted decision was not preserved")
	}
	ctx = WithTrustedProxy(ctx, true)
	if !HasTrustedProxyDecision(ctx) || !IsTrustedProxy(ctx) {
		t.Fatal("trusted decision was not preserved")
	}
}

func TestTorCircuitIDContext(t *testing.T) {
	ctx := context.Background()
	if got := TorCircuitID(ctx); got != "" {
		t.Fatalf("TorCircuitID(empty) = %q", got)
	}
	ctx = WithTorCircuitID(ctx, "tor:1234")
	if got, want := TorCircuitID(ctx), "tor:1234"; got != want {
		t.Fatalf("TorCircuitID = %q, want %q", got, want)
	}
}

func TestTorRequestContext(t *testing.T) {
	ctx := context.Background()
	if IsTorRequest(ctx) {
		t.Fatal("IsTorRequest(empty) = true")
	}
	ctx = WithTorRequest(ctx)
	if !IsTorRequest(ctx) {
		t.Fatal("IsTorRequest(WithTorRequest) = false")
	}
}
