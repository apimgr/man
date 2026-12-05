package template

import (
	"bytes"
	"reflect"
	"testing"
)

func TestRegisteredHubPagesAndSitemap(t *testing.T) {
	preferences := RegisteredHubPages("/server/preferences", "en", nil)
	wantPreferences := []string{"/server/preferences/sync", "/server/preferences/tokens", "/server/preferences/bookmarks"}
	gotPreferences := make([]string, len(preferences))
	for i, page := range preferences {
		gotPreferences[i] = page.Path
		if page.Title == "" || page.Description == "" {
			t.Errorf("registry page %q has empty translated content", page.Path)
		}
	}
	if !reflect.DeepEqual(gotPreferences, wantPreferences) {
		t.Fatalf("preference pages = %v, want %v", gotPreferences, wantPreferences)
	}
	help := RegisteredHubPages("/server/help", "en", nil)
	if len(help) != 1 || help[0].Path != "/server/help/mcp" {
		t.Fatalf("help pages = %#v", help)
	}
	if got := RegisteredSitemapPaths(nil); !reflect.DeepEqual(got, []string{"/server/help/mcp"}) {
		t.Fatalf("registered sitemap pages = %v", got)
	}
	if RegisteredHubPath("/server/help") != "/server/help" || RegisteredHubPath("/server/preferences") != "/server/preferences" {
		t.Fatal("registered hub path is missing")
	}
}

func TestPublicIndexablePathsUseRegisteredHelpPages(t *testing.T) {
	for _, test := range []struct {
		path string
		want bool
	}{
		{"/server/help", true},
		{"/server/help/mcp", true},
		{"/server/dpo", true},
		{"/server/help/unknown", false},
		{"/server/preferences/sync", false},
		{"/server/docs/swagger", true},
		{"/browse/1", true},
		{"/browse/os/linux", true},
		{"/compare/ls", true},
		{"/compare/1/ls", true},
		{"/whatis/ls", true},
		{"/debug/pprof", false},
	} {
		if got := IsPublicIndexablePath(test.path, nil); got != test.want {
			t.Errorf("IsPublicIndexablePath(%q) = %t, want %t", test.path, got, test.want)
		}
	}
}

func TestHelpHubRendersRegisteredPagesOnce(t *testing.T) {
	page, ok := ServerPageContentFor("help", "1.0.0", "https://example.test", "en", nil)
	if !ok {
		t.Fatal("help page was not found")
	}
	templates, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := templates.Render(&output, "server_page.html", page); err != nil {
		t.Fatal(err)
	}
	if got := bytes.Count(output.Bytes(), []byte(`href="/server/help/mcp"`)); got != 1 {
		t.Fatalf("help hub lists MCP page %d times, want once", got)
	}
}
