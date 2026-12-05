package main

import "testing"

func TestBuildMetadataParsingAndDate(t *testing.T) {
	oldEpoch := BuildEpoch
	t.Cleanup(func() { BuildEpoch = oldEpoch })
	for _, test := range []struct {
		value string
		want  int64
	}{
		{"1795701080", 1795701080},
		{"0", 0},
		{"invalid", 0},
	} {
		BuildEpoch = test.value
		if got := buildEpoch(); got != test.want {
			t.Errorf("buildEpoch(%q) = %d, want %d", test.value, got, test.want)
		}
	}
	if got := buildDate(1795701080); got != "2026-11-26T13:51:20Z" {
		t.Errorf("buildDate() = %q", got)
	}
	if got := buildDate(0); got != "N/A" {
		t.Errorf("buildDate(0) = %q, want N/A", got)
	}
}
