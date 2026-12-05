package httputil

import (
	"strings"
	"testing"
)

func TestRenderNoJSHTMLKeepsServerFormsAndRemovesExecutableCode(t *testing.T) {
	input := `<!doctype html><html><head><script src="/static/js/app.js"></script></head><body>
<header><input id="nav-toggle"><label class="nav-toggle">Menu</label><nav id="navigation" class="nav-links" aria-label="Main"><a href="/">Home</a><a href="/browse">Browse</a></nav><nav id="nav-panel"><a href="/hidden">Hidden</a></nav><label class="nav-overlay">Close</label></header>
<form action="/search" method="get" onsubmit="evil()"><label>Search <input name="q"></label><button type="submit">Go</button></form>
<main><nav class="toc-sidebar"><details open><summary class="toc-toggle">Contents</summary><ol id="tocList" hidden><li><a href="#intro">Intro</a></li></ol></details></nav><p id="intro">Page text remains selectable.</p><button data-js-copy data-copy="Visible copy value">Copy</button><div class="copy-control"><p class="copy-value">Visible credential</p><button data-js-copy-visible>Copy credential</button></div><button data-js-bookmark>Bookmark</button></main>
<a href="/about" onclick="evil()">About</a><a href="javascript:evil()">Bad</a><script>evil()</script>
</body></html>`
	output := RenderNoJSHTML(input)
	for _, expected := range []string{
		`data-render-mode="no-js"`, `data-no-js-alternative="navigation"`,
		`class="nav-links"`, `href="/browse"`, `data-render-mode="no-js"`,
		`action="/search"`, `method="get"`, `name="q"`, `href="/about"`,
		`class="no-js-copy-fallback"`, `Visible copy value`, `Visible credential`, `Page text remains selectable.`,
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("no-JS HTML missing %q: %s", expected, output)
		}
	}
	for _, forbidden := range []string{
		`<script`, `evil()`, `onsubmit`, `onclick`, `javascript:`,
		`id="nav-toggle"`, `id="nav-panel"`, `class="nav-overlay"`,
		`data-js-copy`, `data-js-copy-visible`, `data-js-bookmark`, `hidden=""`,
	} {
		if strings.Contains(output, forbidden) {
			t.Errorf("no-JS HTML contains %q: %s", forbidden, output)
		}
	}
}
