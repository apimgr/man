package manpage

import (
	"strings"
	"testing"
)

func TestParseRenderedText(t *testing.T) {
	input := "TOOL(1) User Commands\n\nUse <input> safely.\n"
	page := ParseRenderedText(input, "tool", "1")
	if page.Name != "tool" || page.Section != "1" {
		t.Fatalf("identity = %q(%s), want tool(1)", page.Name, page.Section)
	}
	if page.SourceFormat != "text" || page.SourceRaw != input {
		t.Fatalf("source metadata = %q, %q; want original rendered text source", page.SourceFormat, page.SourceRaw)
	}
	if !strings.Contains(page.ContentHTML, "&lt;input&gt;") {
		t.Fatalf("HTML was not escaped: %s", page.ContentHTML)
	}
	if page.ContentText != "TOOL(1) User Commands\n\nUse <input> safely." || page.SearchText != page.ContentText {
		t.Fatalf("rendered content mismatch: %q", page.ContentText)
	}
}

func TestParseRenderedTextNormalizesTerminalOverstrikes(t *testing.T) {
	input := "TOOL(1) User Commands\n\nN\bNA\bAM\bME\bE\n\n_\bit\b_\n"
	page := ParseRenderedText(input, "tool", "1")
	want := "TOOL(1) User Commands\n\nNAME\n\nit"
	if page.SourceRaw != input {
		t.Fatalf("raw source = %q, want exact input %q", page.SourceRaw, input)
	}
	if page.ContentText != want || page.ContentMarkdown != want || page.SearchText != want {
		t.Fatalf("normalized content = %q, want %q", page.ContentText, want)
	}
	if strings.Contains(page.ContentHTML, "\b") || !strings.Contains(page.ContentHTML, "NAME") || !strings.Contains(page.ContentHTML, "it") {
		t.Fatalf("HTML contains terminal overstrikes or missing visible text: %q", page.ContentHTML)
	}
}
