package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// UpdateCheckState is the last successful server release-channel check.
type UpdateCheckState struct {
	Channel        string
	CurrentVersion string
	LatestVersion  string
	Available      bool
	CheckedAt      time.Time
}

// SaveUpdateCheckState replaces the singleton result only after the caller has
// completed a successful release check.
func (db *DB) SaveUpdateCheckState(ctx context.Context, state UpdateCheckState) error {
	if db == nil {
		return errors.New("update check state database is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateUpdateCheckState(state); err != nil {
		return err
	}
	available := 0
	if state.Available {
		available = 1
	}
	checkedAt := state.CheckedAt.UTC().Unix()
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO update_check_state
			(id, channel, current_version, latest_version, available, checked_at)
			VALUES ('server', ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
			channel=excluded.channel,
			current_version=excluded.current_version,
			latest_version=excluded.latest_version,
			available=excluded.available,
			checked_at=excluded.checked_at`,
			state.Channel, state.CurrentVersion, state.LatestVersion, available, checkedAt)
		return err
	})
}

// GetUpdateCheckState returns the last successful server release-channel check.
// It returns sql.ErrNoRows until a successful check has been stored.
func (db *DB) GetUpdateCheckState(ctx context.Context) (UpdateCheckState, error) {
	if db == nil {
		return UpdateCheckState{}, errors.New("update check state database is nil")
	}
	var state UpdateCheckState
	var available int
	var checkedAt int64
	err := db.Read(ctx, func(readContext context.Context, connection *sql.DB) error {
		return connection.QueryRowContext(readContext, `SELECT channel, current_version,
			latest_version, available, checked_at FROM update_check_state WHERE id = 'server'`).
			Scan(&state.Channel, &state.CurrentVersion, &state.LatestVersion, &available, &checkedAt)
	})
	if err != nil {
		return UpdateCheckState{}, err
	}
	if available != 0 && available != 1 {
		return UpdateCheckState{}, fmt.Errorf("stored update availability has invalid value %d", available)
	}
	state.Available = available == 1
	state.CheckedAt = time.Unix(checkedAt, 0).UTC()
	if err := validateUpdateCheckState(state); err != nil {
		return UpdateCheckState{}, fmt.Errorf("stored update check state is invalid: %w", err)
	}
	return state, nil
}

func validateUpdateCheckState(state UpdateCheckState) error {
	if state.Channel != "stable" && state.Channel != "beta" && state.Channel != "devel" {
		return fmt.Errorf("invalid update channel %q", state.Channel)
	}
	if !validUpdateVersion(state.CurrentVersion) {
		return errors.New("current update version must be non-empty, trimmed, and single-line")
	}
	if !validUpdateVersion(state.LatestVersion) {
		return errors.New("latest update version must be non-empty, trimmed, and single-line")
	}
	if state.CheckedAt.IsZero() || state.CheckedAt.Unix() <= 0 {
		return errors.New("update check time must be a positive timestamp")
	}
	return nil
}

func validUpdateVersion(value string) bool {
	return strings.TrimSpace(value) == value && value != "" && !strings.ContainsAny(value, "\x00\r\n")
}
