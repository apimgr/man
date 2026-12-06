package template

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/casapps/casman/src/server/model"
)

func TestNew(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if tmpl == nil || tmpl.templates == nil {
		t.Fatal("New returned nil templates")
	}
}

func TestOwnerTokenStatusesUseResolvedLocale(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var output bytes.Buffer
	data := OwnerTokensData{
		Lang: "es", Title: "Tokens", HasOwner: true,
		Linked: []OwnerTokenItem{
			{Name: "Active token", Status: "active", Scope: "read"},
			{Name: "Revoked token", Status: "revoked", Scope: "read"},
			{Name: "Expired token", Status: "expired", Scope: "read"},
		},
	}
	if err := tmpl.Render(&output, "owner_tokens.html", data); err != nil {
		t.Fatalf("Render(owner_tokens.html): %v", err)
	}
	for _, expected := range []string{"Activo", "Revocado", "Caducado"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("localized token status %q missing from output", expected)
		}
	}
	for _, untranslated := range []string{">active</span>", ">revoked</span>", ">expired</span>"} {
		if strings.Contains(output.String(), untranslated) {
			t.Errorf("token status leaked internal value %q", untranslated)
		}
	}
}

func TestRender_Home(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var buf bytes.Buffer
	data := HomeData{
		Title:    "casman",
		Homepage: model.HomepageData{Title: "casman", Description: "Browse manuals"},
	}
	if err := tmpl.Render(&buf, "home.html", data); err != nil {
		t.Fatalf("Render(home.html): %v", err)
	}
	if !strings.Contains(buf.String(), "casman") {
		t.Errorf("rendered output missing title: %q", buf.String())
	}
	if !regexp.MustCompile(`name="submit_id" value="[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+"`).Match(buf.Bytes()) {
		t.Fatal("rendered POST forms do not have a cryptographically random submit ID")
	}
	if !strings.Contains(buf.String(), `data-loading-text="Loading..."`) {
		t.Fatal("rendered submit controls do not include localized loading text")
	}
}

func TestInjectSubmitIDsOnlyAddsKeysToPostForms(t *testing.T) {
	document := []byte(`<form method="post" action="/save"><button type="submit">Save</button></form><form method="get" action="/search"><button type="submit">Search</button></form><form method="dialog"><button type="submit">Close</button></form>`)
	got, err := InjectSubmitIDs(document)
	if err != nil {
		t.Fatalf("injectSubmitIDs: %v", err)
	}
	if count := strings.Count(string(got), `name="submit_id"`); count != 1 {
		t.Fatalf("submit_id field count = %d, want 1: %s", count, got)
	}
	if !regexp.MustCompile(`name="submit_id" value="[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+"`).Match(got) {
		t.Fatalf("submit_id field is malformed: %s", got)
	}
	if !strings.Contains(string(got), `data-loading-text="Loading..."`) {
		t.Fatalf("submit button has no loading text: %s", got)
	}
}

func TestRenderWithBaseURLPrefixesInternalLinks(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := tmpl.RenderWithBaseURL(&output, "home.html", HomeData{Title: "Home"}, "/manuals"); err != nil {
		t.Fatalf("RenderWithBaseURL() error = %v", err)
	}
	for _, expected := range []string{`data-baseurl="/manuals/"`, `href="/manuals/"`, `href="/manuals/browse"`, `href="/manuals/static/css/common.css`} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("rendered page missing %q", expected)
		}
	}
	if strings.Contains(output.String(), `href="/browse"`) || strings.Contains(output.String(), `href="/static/css/`) {
		t.Fatal("rendered page contains an unprefixed internal link")
	}
}

func TestRender_HomepageSectionsUseValidatedContentModel(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var buf bytes.Buffer
	data := HomeData{Homepage: model.HomepageData{
		Title: "casman", Description: "Browse manuals",
		Sections: []model.HomepageSection{{
			ID: "getting-started", Title: "Getting started", Description: "Find a page",
			Items: []model.HomepageItem{{ID: "search", Label: "Search", URL: "/search", Description: "Search the catalog"}},
		}},
	}}
	if err := tmpl.Render(&buf, "home.html", data); err != nil {
		t.Fatalf("Render(home.html): %v", err)
	}
	for _, expected := range []string{
		`<main id="main-content" class="site-main page-home">`, `<h1 class="page-title">casman</h1>`, `id="homepage-section-getting-started"`, `aria-labelledby="homepage-section-title-getting-started"`,
		`id="homepage-item-getting-started-search"`, `<a class="hub-link" id="homepage-item-getting-started-search" href="/search">`, `<span class="hub-title">Search</span>`, "Search the catalog",
	} {
		if !strings.Contains(buf.String(), expected) {
			t.Errorf("rendered homepage is missing %q", expected)
		}
	}
	if strings.Contains(buf.String(), `class="stats-grid"`) || strings.Contains(buf.String(), `Popular Pages`) {
		t.Fatal("homepage rendered content outside the validated homepage model")
	}
}

func TestRender_EmptyStatesIncludeNextActions(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		template string
		data     any
		want     []string
	}{
		{
			name:     "bookmarks",
			template: "bookmarks.html",
			data:     BookmarkData{Lang: "en", Title: "Bookmarks"},
			want:     []string{`class="empty-state"`, `href="/browse"`, "Browse"},
		},
		{
			name:     "linked tokens",
			template: "owner_tokens.html",
			data:     OwnerTokensData{Lang: "en", Title: "Tokens", HasOwner: true},
			want:     []string{`class="empty-state"`, `href="#create-linked-heading"`, "Create token"},
		},
		{
			name:     "token action flash",
			template: "owner_tokens.html",
			data:     OwnerTokensData{Lang: "en", Title: "Tokens", NoticeKey: "server_ui.token_rotated"},
			want:     []string{`class="alert alert-success"`, `data-js-toast-flash="success"`, "Token rotated successfully."},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := tmpl.Render(&output, test.template, test.data); err != nil {
				t.Fatal(err)
			}
			for _, expected := range test.want {
				if !strings.Contains(output.String(), expected) {
					t.Errorf("empty state is missing next-action contract %q", expected)
				}
			}
		})
	}
}

func TestRender_Error(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var buf bytes.Buffer
	data := ErrorData{Code: 404, Message: "not found"}
	if err := tmpl.Render(&buf, "error.html", data); err != nil {
		t.Fatalf("Render(error.html): %v", err)
	}
	if !strings.Contains(buf.String(), "not found") {
		t.Errorf("rendered output missing message: %q", buf.String())
	}
}

func TestRender_UnknownTemplate(t *testing.T) {
	tmpl, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Render(&buf, "does-not-exist.html", nil); err == nil {
		t.Error("expected error for unknown template, got nil")
	}
}
