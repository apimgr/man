package main

import "testing"

func TestBuildMetadataParsingAndDate(t *testing.T) {
	oldEpoch := BuildEpoch
	t.Cleanup(func() { BuildEpoch = oldEpoch })
	BuildEpoch = "1795701080"
	if got := buildEpoch(); got != 1795701080 {
		t.Fatalf("buildEpoch() = %d, want 1795701080", got)
	}
	if got := buildDate(buildEpoch()); got != "2026-11-26T13:51:20Z" {
		t.Errorf("buildDate() = %q", got)
	}
	if got := buildDate(0); got != "N/A" {
		t.Errorf("buildDate(0) = %q, want N/A", got)
	}
}
