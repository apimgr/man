package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestUpdateCheckStateSaveAndReplace(t *testing.T) {
	db := newTestDB(t)
	checkedAt := time.Date(2026, time.November, 30, 18, 45, 12, 987654321, time.FixedZone("test", -5*60*60))
	state := UpdateCheckState{
		Channel:        "stable",
		CurrentVersion: "1.2.3",
		LatestVersion:  "1.2.4",
		Available:      true,
		CheckedAt:      checkedAt,
	}
	if err := db.SaveUpdateCheckState(context.Background(), state); err != nil {
		t.Fatalf("save update check state: %v", err)
	}
	got, err := db.GetUpdateCheckState(context.Background())
	if err != nil {
		t.Fatalf("get update check state: %v", err)
	}
	if got.Channel != state.Channel || got.CurrentVersion != state.CurrentVersion ||
		got.LatestVersion != state.LatestVersion || got.Available != state.Available ||
		!got.CheckedAt.Equal(checkedAt.Truncate(time.Second)) || got.CheckedAt.Location() != time.UTC {
		t.Fatalf("stored update check state = %#v, want %#v", got, state)
	}

	replacement := UpdateCheckState{
		Channel:        "beta",
		CurrentVersion: "1.2.3",
		LatestVersion:  "20261130183000-beta",
		CheckedAt:      checkedAt.Add(time.Hour),
	}
	if err := db.SaveUpdateCheckState(context.Background(), replacement); err != nil {
		t.Fatalf("replace update check state: %v", err)
	}
	got, err = db.GetUpdateCheckState(context.Background())
	if err != nil {
		t.Fatalf("get replaced update check state: %v", err)
	}
	if got.Channel != replacement.Channel || got.LatestVersion != replacement.LatestVersion ||
		got.Available || !got.CheckedAt.Equal(replacement.CheckedAt.Truncate(time.Second)) {
		t.Fatalf("replaced update check state = %#v, want %#v", got, replacement)
	}
}

func TestUpdateCheckStateRejectsInvalidInput(t *testing.T) {
	db := newTestDB(t)
	valid := UpdateCheckState{
		Channel: "stable", CurrentVersion: "1.2.3", LatestVersion: "1.2.4",
		Available: true, CheckedAt: time.Date(2026, time.November, 30, 18, 45, 12, 0, time.UTC),
	}
	cases := []struct {
		name   string
		mutate func(*UpdateCheckState)
	}{
		{name: "unknown channel", mutate: func(state *UpdateCheckState) { state.Channel = "daily" }},
		{name: "empty current version", mutate: func(state *UpdateCheckState) { state.CurrentVersion = "" }},
		{name: "untrimmed latest version", mutate: func(state *UpdateCheckState) { state.LatestVersion = " 1.2.4" }},
		{name: "multiline version", mutate: func(state *UpdateCheckState) { state.LatestVersion = "1.2.4\nmalicious" }},
		{name: "zero timestamp", mutate: func(state *UpdateCheckState) { state.CheckedAt = time.Time{} }},
		{name: "pre-epoch timestamp", mutate: func(state *UpdateCheckState) { state.CheckedAt = time.Unix(0, 0) }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			state := valid
			test.mutate(&state)
			if err := db.SaveUpdateCheckState(context.Background(), state); err == nil {
				t.Fatal("SaveUpdateCheckState() accepted invalid state")
			}
		})
	}
}

func TestUpdateCheckStateMissing(t *testing.T) {
	db := newTestDB(t)
	_, err := db.GetUpdateCheckState(context.Background())
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetUpdateCheckState() error = %v, want sql.ErrNoRows", err)
	}
}
