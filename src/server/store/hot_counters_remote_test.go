package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestFlushHotCountersDefersRemoteCacheRefresh(t *testing.T) {
	root := t.TempDir()
	remote, err := sql.Open("sqlite", filepath.Join(root, "remote.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = remote.Close() }()
	if _, err := remote.Exec(`CREATE TABLE rate_limits (
		key TEXT PRIMARY KEY, count INTEGER NOT NULL, prev_count INTEGER NOT NULL,
		window_start INTEGER NOT NULL, updated_at INTEGER NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	cache, err := openRemoteSQLiteCache(DatabaseCacheConfig{
		Path: filepath.Join(root, "cache", "cache.db"), SyncInterval: "1m", MaxAge: "1h",
	}, configuredConnectionPool(0, 0, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cache.readConn.Close()
		_ = cache.writeConn.Close()
	}()
	db := &DB{
		conn: remote, readConn: remote, writeConn: remote, remote: true, cache: cache,
		rateCounters: map[string]hotRateCounter{
			"remote-probe": {count: 3, previous: 1, windowStart: 10, updatedAt: 20, version: 1, dirty: true},
		},
	}
	if err := db.FlushHotCounters(context.Background()); err != nil {
		t.Fatalf("flush remote hot counters: %v", err)
	}
	var count int
	if err := remote.QueryRow(`SELECT count FROM rate_limits WHERE key='remote-probe'`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("remote counter count = %d, %v; want 3", count, err)
	}
	if !cache.allDirty.Load() || cache.generation.Load() == 0 {
		t.Fatal("remote hot-counter flush did not invalidate the cache before background refresh")
	}
	select {
	case <-cache.wake:
	default:
		t.Fatal("remote hot-counter flush did not wake background cache synchronization")
	}
}
