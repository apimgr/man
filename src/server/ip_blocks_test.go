package server

import (
	"net/netip"
	"testing"
	"time"
)

func TestRequestFloodCreatesTemporaryBlock(t *testing.T) {
	manager, err := NewIPBlockManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for count := 1; count <= 3; count++ {
		block, triggered, err := manager.ObserveRequest("192.0.2.3", "read", 1, 100, 2, time.Minute, time.Hour, true, now.Add(time.Duration(count)*time.Second))
		if err != nil {
			t.Fatalf("observe request %d: %v", count, err)
		}
		if count < 3 && triggered {
			t.Fatalf("request %d unexpectedly triggered a flood", count)
		}
		if count == 3 && (!triggered || block.Type != "temporary" || block.Reason != "request_flood" || block.ExpiresAt == nil) {
			t.Fatalf("flood result = %#v, triggered=%t", block, triggered)
		}
	}
	if _, blocked := manager.IsBlocked("192.0.2.3", now.Add(4*time.Second)); !blocked {
		t.Fatal("new temporary block was not active")
	}
}

func TestAllowlistAdditionRemovesMatchingTemporaryBlock(t *testing.T) {
	manager, err := NewIPBlockManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for count := 1; count <= 3; count++ {
		_, _, err := manager.ObserveRequest("2001:db8::5", "write", 1, 100, 2, time.Minute, time.Hour, true, now.Add(time.Duration(count)*time.Second))
		if err != nil {
			t.Fatalf("observe request %d: %v", count, err)
		}
	}
	removed, err := manager.RemoveAllowlisted([]netip.Prefix{netip.MustParsePrefix("2001:db8::/32")}, now.Add(4*time.Second))
	if err != nil || len(removed) != 1 {
		t.Fatalf("allowlist removal = %#v, %v; want one block", removed, err)
	}
	if _, blocked := manager.IsBlocked("2001:db8::5", now.Add(4*time.Second)); blocked {
		t.Fatal("allowlisted IP remained temporarily blocked")
	}
}

func TestExpiredTemporaryBlockIsNoLongerEnforced(t *testing.T) {
	manager, _ := NewIPBlockManager(nil)
	start := time.Now().UTC()
	for count := 1; count <= 3; count++ {
		_, _, _ = manager.ObserveRequest("198.51.100.3", "read", 1, 100, 2, time.Minute, time.Second, true, start.Add(time.Duration(count)*time.Second))
	}
	if _, blocked := manager.IsBlocked("198.51.100.3", start.Add(5*time.Second)); blocked {
		t.Fatal("expired temporary block was still enforced")
	}
}
