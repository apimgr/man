package httputil

import (
	"strings"
	"testing"
)

func TestHTML2TextConverterFormatsContentAndSkipsInteractiveMarkup(t *testing.T) {
	input := `<!doctype html><html><head><title>ignored title</title></head><body>
<h1>About casman</h1><p>A <strong>universal</strong> man page catalog with <a href="/browse">browse links</a>.</p>
<ul><li>First item</li><li>Second item</li></ul>
<pre>line one
line two</pre>
<table><tr><th>Name</th><th>Value</th></tr><tr><td>pages</td><td>1495</td></tr></table>
<form><p>Do not include form content</p><input value="secret"><button>Submit</button></form>
<script>do not include script content</script><style>.secret { display: none }</style>
</body></html>`
	output := HTML2TextConverter(input, 80)
	for _, expected := range []string{
		"ABOUT CASMAN", "*universal*", "browse links [/browse]", "• First item", "• Second item",
		"    line one", "    line two", "Name", "1495",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("formatted text missing %q: %s", expected, output)
		}
	}
	for _, forbidden := range []string{"ignored title", "Do not include", "secret", "Submit", "do not include script", "display: none", "<html"} {
		if strings.Contains(output, forbidden) {
			t.Errorf("formatted text contains %q: %s", forbidden, output)
		}
	}
	if !strings.HasSuffix(output, "\n") {
		t.Errorf("formatted text does not end with one newline: %q", output)
	}
}

func TestHTML2TextConverterWrapsLongTableCells(t *testing.T) {
	longWord := strings.Repeat("x", 50)
	input := `<table><tr><th>Name</th><th>Title</th></tr><tr><td>tool</td><td>` + longWord + `</td></tr></table>`
	output := HTML2TextConverter(input, 40)
	if strings.Count(output, "x") != len(longWord) {
		t.Fatalf("formatted text lost long table-cell content: %q", output)
	}
	for _, line := range strings.Split(output, "\n") {
		if len([]rune(line)) > 40 {
			t.Errorf("formatted table line exceeds terminal width: %q", line)
		}
	}
}
