package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sort"
	"time"
)

const hotCounterFlushInterval = 30 * time.Second

type hotRateCounter struct {
	count       int64
	previous    int64
	windowStart int64
	updatedAt   int64
	version     uint64
	dirty       bool
}

type hotPageView struct {
	pageID int64
	at     time.Time
}

type hotTokenActivity struct {
	ownerID   string
	tokenAt   int64
	ownerAt   int64
	version   uint64
	needsSave bool
}

func (db *DB) startHotCounterFlusher() {
	go func() {
		defer close(db.flushDone)
		ticker := time.NewTicker(hotCounterFlushInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := db.FlushHotCounters(context.Background()); err != nil {
					log.Printf("ERROR db.hot_counters_flush error=%q", err.Error())
				}
			case <-db.flushStop:
				return
			}
		}
	}()
}

func (db *DB) queueTokenActivity(tokenID, ownerID string, at int64) {
	db.hotMu.Lock()
	defer db.hotMu.Unlock()
	activity := db.tokenActivity[tokenID]
	if activity.tokenAt != 0 && at-activity.tokenAt < 60 {
		return
	}
	activity.tokenAt = at
	activity.ownerID = ownerID
	activity.ownerAt = at
	activity.version++
	activity.needsSave = true
	db.tokenActivity[tokenID] = activity
}

// FlushHotCounters persists queued request bookkeeping in one writer transaction.
func (db *DB) FlushHotCounters(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	db.hotMu.Lock()
	rates := make([]rateFlush, 0)
	for key, counter := range db.rateCounters {
		if counter.dirty {
			rates = append(rates, rateFlush{key: key, counter: counter})
		}
	}
	views := append([]hotPageView(nil), db.pendingViews...)
	activity := make([]tokenFlush, 0, len(db.tokenActivity))
	for id, item := range db.tokenActivity {
		if item.needsSave {
			activity = append(activity, tokenFlush{id: id, item: item})
		}
	}
	db.hotMu.Unlock()
	if len(rates)+len(views)+len(activity) == 0 {
		return nil
	}
	sort.Slice(rates, func(i, j int) bool { return rates[i].key < rates[j].key })
	sort.Slice(activity, func(i, j int) bool { return activity[i].id < activity[j].id })
	err := db.write(ctx, func(tx *sql.Tx) error {
		for _, item := range rates {
			if _, err := tx.ExecContext(ctx, `INSERT INTO rate_limits (key, count, prev_count, window_start, updated_at)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET count=excluded.count, prev_count=excluded.prev_count,
				window_start=excluded.window_start, updated_at=excluded.updated_at`,
				item.key, item.counter.count, item.counter.previous, item.counter.windowStart, item.counter.updatedAt); err != nil {
				return fmt.Errorf("upserting rate-limit counter: %w", err)
			}
		}
		for _, view := range views {
			if _, err := tx.ExecContext(ctx, "INSERT INTO page_views (manpage_id, viewed_at) VALUES (?, ?)", view.pageID, view.at.UTC().Format(time.RFC3339)); err != nil {
				return fmt.Errorf("recording page view: %w", err)
			}
		}
		for _, item := range activity {
			if _, err := tx.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`, item.item.tokenAt, item.id, item.item.tokenAt-60); err != nil {
				return fmt.Errorf("updating token last-used timestamp: %w", err)
			}
			if _, err := tx.ExecContext(ctx, "UPDATE owners SET last_seen_at = ? WHERE id = ?", item.item.ownerAt, item.item.ownerID); err != nil {
				return fmt.Errorf("updating owner last-seen timestamp: %w", err)
			}
		}
		return nil
	}, true)
	if err != nil {
		return err
	}
	db.hotMu.Lock()
	for _, item := range rates {
		current := db.rateCounters[item.key]
		if current.version == item.counter.version {
			current.dirty = false
			db.rateCounters[item.key] = current
		}
	}
	if len(views) > 0 && len(views) <= len(db.pendingViews) {
		db.pendingViews = db.pendingViews[len(views):]
	}
	for _, item := range activity {
		current, ok := db.tokenActivity[item.id]
		if ok && current.version == item.item.version {
			delete(db.tokenActivity, item.id)
		}
	}
	db.hotMu.Unlock()
	if db.remote && db.cache != nil {
		db.cache.wakeSync()
	}
	return nil
}

type rateFlush struct {
	key     string
	counter hotRateCounter
}

type tokenFlush struct {
	id   string
	item hotTokenActivity
}

func (db *DB) rateCounterLocked(key string, currentStart int64) (hotRateCounter, error) {
	if counter, ok := db.rateCounters[key]; ok {
		return counter, nil
	}
	var counter hotRateCounter
	err := db.QueryRow("SELECT count, prev_count, window_start, updated_at FROM rate_limits WHERE key = ?", key).Scan(&counter.count, &counter.previous, &counter.windowStart, &counter.updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		counter.windowStart = currentStart
	} else if err != nil {
		return hotRateCounter{}, err
	}
	db.rateCounters[key] = counter
	return counter, nil
}

func advanceRateCounter(counter hotRateCounter, currentStart, windowSeconds int64) hotRateCounter {
	if currentStart > counter.windowStart {
		if currentStart-counter.windowStart >= windowSeconds*2 {
			counter.previous = 0
		} else {
			counter.previous = counter.count
		}
		counter.count = 0
		counter.windowStart = currentStart
	}
	return counter
}

func effectiveRateCount(counter hotRateCounter, nowUnix, windowSeconds int64) float64 {
	elapsed := nowUnix - counter.windowStart
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > windowSeconds {
		elapsed = windowSeconds
	}
	return float64(counter.previous)*(1-float64(elapsed)/float64(windowSeconds)) + float64(counter.count)
}
