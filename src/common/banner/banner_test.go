package banner

import (
	"strings"
	"testing"
)

func TestRenderAtWidthSelectsSharedLayouts(t *testing.T) {
	b := Banner{Groups: [][]Line{{{Plain: "name · version", Fancy: "🚀 name · 📦 version"}}, {{Plain: "Server: https://example.test", Fancy: "📡 Server: https://example.test"}}}, Micro: "cli https://example.test", After: []string{"token: once"}}
	cases := []struct {
		width        int
		plain        bool
		want, absent string
	}{
		{39, false, "cli https://example.test", "📡"},
		{40, false, "Server: https://example.test", "🚀"},
		{60, false, "🚀 name", "╭"},
		{80, false, "╭", ""},
		{80, true, "name · version", "🚀"},
	}
	for _, tc := range cases {
		got := RenderAtWidth(b, tc.width, tc.plain)
		if !strings.Contains(got, tc.want) {
			t.Errorf("width %d plain %v missing %q: %s", tc.width, tc.plain, tc.want, got)
		}
		if tc.absent != "" && strings.Contains(got, tc.absent) {
			t.Errorf("width %d plain %v contains %q: %s", tc.width, tc.plain, tc.absent, got)
		}
		if !strings.HasSuffix(got, "token: once\n") {
			t.Errorf("width %d lost after line: %s", tc.width, got)
		}
	}
}

func TestWriteEmitsOneCompleteBanner(t *testing.T) {
	calls := 0
	err := Write(Banner{Groups: [][]Line{{{Plain: "one"}, {Plain: "two"}}}}, 40, true, func(data []byte) error {
		calls++
		if string(data) != "one\ntwo\n" {
			t.Errorf("Write() payload = %q", data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("write count = %d, want 1", calls)
	}
}
