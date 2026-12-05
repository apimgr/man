package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"time"
)

type IPBlockType string

const (
	IPBlockTemporary IPBlockType = "temporary"
	IPBlockPermanent IPBlockType = "permanent"
)

// IPBlock represents a persisted temporary or configured permanent IP block.
type IPBlock struct {
	IP           string
	CIDR         string
	Type         IPBlockType
	Reason       string
	BlockedAt    time.Time
	ExpiresAt    *time.Time
	OffenseCount int
	AutoBlocked  bool
}

// UpsertIPBlock persists a block and increments the offense count when the IP
// already has a temporary block.
func (db *DB) UpsertIPBlock(ctx context.Context, block IPBlock) error {
	address, err := netip.ParseAddr(block.IP)
	if err != nil {
		return fmt.Errorf("invalid blocked IP: %w", err)
	}
	block.IP = address.Unmap().String()
	if block.Type != IPBlockTemporary && block.Type != IPBlockPermanent {
		return errors.New("invalid IP block type")
	}
	if block.BlockedAt.IsZero() {
		block.BlockedAt = time.Now().UTC()
	}
	if block.OffenseCount < 1 {
		block.OffenseCount = 1
	}
	if block.Type == IPBlockTemporary && (block.ExpiresAt == nil || !block.ExpiresAt.After(block.BlockedAt)) {
		return errors.New("temporary IP block requires a future expiry")
	}
	var expires any
	if block.ExpiresAt != nil {
		expires = block.ExpiresAt.UTC().Unix()
	}
	autoBlocked := 0
	if block.AutoBlocked {
		autoBlocked = 1
	}
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ip_blocks (ip, cidr, block_type, reason, blocked_at, expires_at, offense_count, auto_blocked)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(ip) DO UPDATE SET cidr=excluded.cidr, block_type=excluded.block_type, reason=excluded.reason,
			blocked_at=excluded.blocked_at, expires_at=excluded.expires_at,
			offense_count=ip_blocks.offense_count+1, auto_blocked=excluded.auto_blocked`,
			block.IP, block.CIDR, string(block.Type), block.Reason, block.BlockedAt.UTC().Unix(), expires, block.OffenseCount, autoBlocked)
		return err
	})
}

// ListIPBlocks returns current temporary blocks, excluding expired entries.
func (db *DB) ListIPBlocks(ctx context.Context, now time.Time) ([]IPBlock, error) {
	if now.IsZero() {
		now = time.Now()
	}
	rows, err := db.readConn.QueryContext(ctx, `SELECT ip, cidr, block_type, reason, blocked_at, expires_at, offense_count, auto_blocked
		FROM ip_blocks WHERE expires_at IS NULL OR expires_at > ? ORDER BY ip`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	blocks := make([]IPBlock, 0)
	for rows.Next() {
		var block IPBlock
		var kind string
		var blockedAt int64
		var expiresAt sql.NullInt64
		var autoBlocked int
		if err := rows.Scan(&block.IP, &block.CIDR, &kind, &block.Reason, &blockedAt, &expiresAt, &block.OffenseCount, &autoBlocked); err != nil {
			return nil, err
		}
		block.Type = IPBlockType(kind)
		block.BlockedAt = time.Unix(blockedAt, 0).UTC()
		if expiresAt.Valid {
			expiry := time.Unix(expiresAt.Int64, 0).UTC()
			block.ExpiresAt = &expiry
		}
		block.AutoBlocked = autoBlocked != 0
		blocks = append(blocks, block)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return blocks, nil
}

// DeleteIPBlock removes one block and reports whether a row was deleted.
func (db *DB) DeleteIPBlock(ctx context.Context, ip string) (bool, error) {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return false, fmt.Errorf("invalid blocked IP: %w", err)
	}
	var affected int64
	err = db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.Exec(`DELETE FROM ip_blocks WHERE ip = ?`, address.Unmap().String())
		if err != nil {
			return err
		}
		affected, err = result.RowsAffected()
		return err
	})
	return affected > 0, err
}

// DeleteExpiredIPBlocks removes temporary blocks whose expiry has passed.
func (db *DB) DeleteExpiredIPBlocks(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		now = time.Now()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var expired int
	err := db.readConn.QueryRowContext(ctx, `SELECT 1 FROM ip_blocks WHERE expires_at IS NOT NULL AND expires_at <= ? LIMIT 1`, now.Unix()).Scan(&expired)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var affected int64
	err = db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.Exec(`DELETE FROM ip_blocks WHERE expires_at IS NOT NULL AND expires_at <= ?`, now.Unix())
		if err != nil {
			return err
		}
		affected, err = result.RowsAffected()
		return err
	})
	return affected, err
}

// ListExpiredIPBlocks returns temporary blocks that have expired by now.
func (db *DB) ListExpiredIPBlocks(ctx context.Context, now time.Time) ([]IPBlock, error) {
	if now.IsZero() {
		now = time.Now()
	}
	rows, err := db.readConn.QueryContext(ctx, `SELECT ip, cidr, block_type, reason, blocked_at, expires_at, offense_count, auto_blocked
		FROM ip_blocks WHERE expires_at IS NOT NULL AND expires_at <= ? ORDER BY ip`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	blocks := make([]IPBlock, 0)
	for rows.Next() {
		var block IPBlock
		var kind string
		var blockedAt, expiresAt int64
		var autoBlocked int
		if err := rows.Scan(&block.IP, &block.CIDR, &kind, &block.Reason, &blockedAt, &expiresAt, &block.OffenseCount, &autoBlocked); err != nil {
			return nil, err
		}
		block.Type = IPBlockType(kind)
		block.BlockedAt = time.Unix(blockedAt, 0).UTC()
		expiry := time.Unix(expiresAt, 0).UTC()
		block.ExpiresAt = &expiry
		block.AutoBlocked = autoBlocked != 0
		blocks = append(blocks, block)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return blocks, nil
}

// DeleteIPBlocksMatching removes active temporary blocks covered by any of
// the supplied allowlist prefixes and returns the rows that were removed.
func (db *DB) DeleteIPBlocksMatching(ctx context.Context, prefixes []netip.Prefix, now time.Time) ([]IPBlock, error) {
	blocks, err := db.ListIPBlocks(ctx, now)
	if err != nil {
		return nil, err
	}
	removed := make([]IPBlock, 0)
	for _, block := range blocks {
		if block.Type != IPBlockTemporary || !block.AutoBlocked {
			continue
		}
		address, parseErr := netip.ParseAddr(block.IP)
		if parseErr != nil {
			continue
		}
		matched := false
		for _, prefix := range prefixes {
			if prefix.Contains(address) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		removed = append(removed, block)
	}
	if len(removed) == 0 {
		return removed, nil
	}
	err = db.Write(ctx, func(tx *sql.Tx) error {
		for _, block := range removed {
			if _, err := tx.Exec(`DELETE FROM ip_blocks WHERE ip = ? AND auto_blocked = 1`, block.IP); err != nil {
				return err
			}
		}
		return nil
	})
	return removed, err
}
