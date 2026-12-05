package store

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

func TestIPBlockPersistenceAndExpiry(t *testing.T) {
	db := newTestDB(t)
	now := time.Now().UTC().Truncate(time.Second)
	expires := now.Add(time.Hour)
	block := IPBlock{IP: "192.0.2.8", Type: IPBlockTemporary, Reason: "request_flood", BlockedAt: now, ExpiresAt: &expires, AutoBlocked: true}
	if err := db.UpsertIPBlock(context.Background(), block); err != nil {
		t.Fatalf("insert temporary block: %v", err)
	}
	block.Reason = "repeat_flood"
	if err := db.UpsertIPBlock(context.Background(), block); err != nil {
		t.Fatalf("update temporary block: %v", err)
	}
	blocks, err := db.ListIPBlocks(context.Background(), now)
	if err != nil {
		t.Fatalf("list blocks: %v", err)
	}
	if len(blocks) != 1 || blocks[0].IP != "192.0.2.8" || blocks[0].OffenseCount != 2 || blocks[0].Reason != "repeat_flood" || !blocks[0].AutoBlocked {
		t.Fatalf("stored blocks = %#v", blocks)
	}
	removed, err := db.DeleteExpiredIPBlocks(context.Background(), expires.Add(time.Second))
	if err != nil || removed != 1 {
		t.Fatalf("delete expired blocks = %d, %v; want 1 row", removed, err)
	}
	blocks, err = db.ListIPBlocks(context.Background(), expires.Add(time.Second))
	if err != nil || len(blocks) != 0 {
		t.Fatalf("blocks after expiry = %#v, %v; want empty", blocks, err)
	}
}

func TestDeleteExpiredIPBlocksSkipsWritesWhenNoneExpired(t *testing.T) {
	db := newTestDB(t)
	writes := 0
	db.SetWriteObserver(func(time.Duration, int) { writes++ })
	removed, err := db.DeleteExpiredIPBlocks(context.Background(), time.Now().UTC())
	if err != nil || removed != 0 {
		t.Fatalf("delete expired blocks = %d, %v; want no rows", removed, err)
	}
	if writes != 0 {
		t.Fatalf("write observer called %d times, want no write for an empty cleanup", writes)
	}
}

func TestIPBlockAllowlistRemoval(t *testing.T) {
	db := newTestDB(t)
	now := time.Now().UTC().Truncate(time.Second)
	expires := now.Add(time.Hour)
	for _, ip := range []string{"198.51.100.7", "2001:db8::7", "203.0.113.9"} {
		if err := db.UpsertIPBlock(context.Background(), IPBlock{IP: ip, Type: IPBlockTemporary, Reason: "request_flood", BlockedAt: now, ExpiresAt: &expires, AutoBlocked: true}); err != nil {
			t.Fatalf("insert temporary block %s: %v", ip, err)
		}
	}
	removed, err := db.DeleteIPBlocksMatching(context.Background(), []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("2001:db8::/32")}, now)
	if err != nil {
		t.Fatalf("remove allowlisted blocks: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed blocks = %#v, want IPv4 and IPv6 matches", removed)
	}
	remaining, err := db.ListIPBlocks(context.Background(), now)
	if err != nil || len(remaining) != 1 || remaining[0].IP != "203.0.113.9" {
		t.Fatalf("remaining blocks = %#v, %v", remaining, err)
	}
}
