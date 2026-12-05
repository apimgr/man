package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListPagesMacOSAndUnknownSource(t *testing.T) {
	previous := *sectionOnly
	t.Cleanup(func() { *sectionOnly = previous })
	*sectionOnly = ""
	pages, err := listPages("macos")
	if err != nil || len(pages) < 60 {
		t.Fatalf("macOS pages = %d, %v", len(pages), err)
	}
	foundLS := false
	for _, page := range pages {
		if page.Platform != "macos" || page.URL == "" {
			t.Fatalf("incomplete macOS page: %+v", page)
		}
		if page.Name == "ls" && page.Section == "1" {
			foundLS = true
		}
	}
	if !foundLS {
		t.Fatal("macOS command catalogue is missing ls(1)")
	}
	*sectionOnly = "1"
	sectionPages, err := listPages("darwin")
	if err != nil || len(sectionPages) == 0 {
		t.Fatalf("filtered Darwin pages = %d, %v", len(sectionPages), err)
	}
	for _, page := range sectionPages {
		if page.Section != "1" {
			t.Fatalf("section filter returned page %s(%s)", page.Name, page.Section)
		}
	}
	if _, err := listPages("unknown"); err == nil {
		t.Fatal("unknown source was accepted")
	}
}

func TestUbuntuURLsUseLatestStableRelease(t *testing.T) {
	if got, want := ubuntuSectionURL("1"), "https://manpages.ubuntu.com/manpages/stonking/man1/"; got != want {
		t.Fatalf("Ubuntu section URL = %q, want %q", got, want)
	}
	if got, want := ubuntuPageURL("8", "intro"), "https://manpages.ubuntu.com/manpages/stonking/man8/intro.8.html"; got != want {
		t.Fatalf("Ubuntu page URL = %q, want %q", got, want)
	}
}

func TestBSDURLsUseLatestStableReleases(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"FreeBSD index", freeBSDIndexURL("1"), "https://man.freebsd.org/cgi/man.cgi?manpath=FreeBSD+15.1-RELEASE&apropos=2&sektion=1"},
		{"FreeBSD page", freeBSDPageURL("1", "ls"), "https://man.freebsd.org/cgi/man.cgi?query=ls&sektion=1&manpath=FreeBSD+15.1-RELEASE&format=ascii"},
		{"OpenBSD index", openBSDIndexURL("1"), "https://man.openbsd.org/?query=&sec=1&manpath=OpenBSD-8.0&arch=amd64"},
		{"OpenBSD page", openBSDPageURL("1", "ls"), "https://man.openbsd.org/ls.1?query=&sec=1&manpath=OpenBSD-8.0&arch=amd64&format=ascii"},
		{"NetBSD index", netBSDIndexURL("1"), "https://man.netbsd.org/cgi-bin/man-cgi?++NetBSD-11.1+1"},
		{"NetBSD page", netBSDPageURL("1", "ls"), "https://man.netbsd.org/cgi-bin/man-cgi?ls+NetBSD-11.1+1+text"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("URL = %q, want %q", test.got, test.want)
			}
		})
	}
}

func TestNetBSDListingParsesStableManpathLinks(t *testing.T) {
	fixture := []byte(`<a href="man-cgi?ls+NetBSD-11.1+1">ls(1)</a><a href="man-cgi?sh+NetBSD-11.1+1">sh(1)</a>`)
	got := parseNetBSDPageNames(fixture, "1")
	if len(got) != 2 || got[0] != "ls" || got[1] != "sh" {
		t.Fatalf("NetBSD stable page names = %q, want [ls sh]", got)
	}
	if got := parseNetBSDPageNames(fixture, "8"); len(got) != 0 {
		t.Fatalf("NetBSD section 8 names = %q, want none", got)
	}
}

func TestTextExtractionAndGroffFallback(t *testing.T) {
	page := ManPage{Name: "sample", Section: "1"}
	got := extractPlainText([]byte("<html><script>bad()</script><pre>NAME &amp; USE\r\n</pre></html>"), page)
	if got != "NAME & USE\n" {
		t.Fatalf("HTML extraction = %q", got)
	}
	groff := basicGroffToText(".TH SAMPLE 1\n.SH NAME\nsample \\- example\n.TP\n.B -a\n")
	if !strings.Contains(groff, "SAMPLE(1)") || !strings.Contains(groff, "NAME") || !strings.Contains(groff, "sample - example") || !strings.Contains(groff, "-a") {
		t.Fatalf("groff conversion = %q", groff)
	}
	if got := cleanText(" alpha\r\n\r\n\r\nbeta "); got != "alpha\n\nbeta\n" {
		t.Fatalf("cleanText() = %q", got)
	}
}

func TestBasicGroffHandlesBSDAndFormattingMacros(t *testing.T) {
	input := ".\\\" comment\n.Dt SAMPLE 1\n.Sh DESCRIPTION\nA \\fBbold\\fP line.\n.SS \"Details\"\n.Pp\n.BR NAME \"description\"\n.I italic\n.IR mixed roman\n.LP\n.unknown ignored\n"
	got := basicGroffToText(input)
	for _, expected := range []string{"SAMPLE(1)", "DESCRIPTION", "A bold line.", "Details", "NAME \"description\"", "italic", "mixed roman"} {
		if !strings.Contains(got, expected) {
			t.Errorf("groff output %q missing %q", got, expected)
		}
	}
	if strings.Contains(got, "comment") || strings.Contains(got, "ignored") {
		t.Fatalf("groff comments or unknown macros leaked into output: %q", got)
	}
}

func TestDownloadSourceListOnlyAndUnknownSource(t *testing.T) {
	previousDir, previousSection, previousListOnly := *outputDir, *sectionOnly, *listOnly
	previousStdout := os.Stdout
	t.Cleanup(func() {
		*outputDir, *sectionOnly, *listOnly = previousDir, previousSection, previousListOnly
		os.Stdout = previousStdout
	})
	*outputDir = t.TempDir()
	*sectionOnly = "1"
	*listOnly = true
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	stats := downloadSource("macos")
	_ = write.Close()
	os.Stdout = previousStdout
	output, err := io.ReadAll(read)
	_ = read.Close()
	if err != nil || stats.Total == 0 || stats.Downloaded != 0 || !strings.Contains(string(output), "macos/1/ls") {
		t.Fatalf("list-only result stats=%+v output=%q err=%v", stats, output, err)
	}
	if _, err := os.Stat(filepath.Join(*outputDir, "macos")); !os.IsNotExist(err) {
		t.Fatalf("list-only mode created a platform directory: %v", err)
	}
	failed := downloadSource("unknown")
	if failed.Total != 0 || failed.Failed != 0 {
		t.Fatalf("unknown source stats = %+v", failed)
	}
}

func TestDownloadPageWritesDeduplicatesAndSkips(t *testing.T) {
	previousDir, previousSkip := *outputDir, *skipExist
	defer func() { *outputDir, *skipExist = previousDir, previousSkip }()
	*outputDir = t.TempDir()
	*skipExist = true
	if err := os.MkdirAll(filepath.Join(*outputDir, "_shared"), 0755); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<pre>sample page\n</pre>"))
	}))
	defer server.Close()
	page := ManPage{Name: "sample", Section: "1", Platform: "linux", URL: server.URL}
	if got := downloadPage(server.Client(), page); got != "downloaded" {
		t.Fatalf("first download = %q", got)
	}
	target := filepath.Join(*outputDir, "linux", "1", "sample")
	content, err := os.ReadFile(target)
	if err != nil || string(content) != "sample page\n" {
		t.Fatalf("downloaded link content = %q, %v", content, err)
	}
	if got := downloadPage(server.Client(), page); got != "skipped" {
		t.Fatalf("existing page = %q", got)
	}
	page.Name = "sample-copy"
	if got := downloadPage(server.Client(), page); got != "deduped" {
		t.Fatalf("identical page = %q", got)
	}
	if _, err := os.Stat(filepath.Join(*outputDir, "linux", "1", "sample-copy")); err != nil {
		t.Fatalf("deduplicated page link missing: %v", err)
	}
}

func TestDownloadPageRejectsUnsuccessfulAndEmptyResponses(t *testing.T) {
	previousDir := *outputDir
	defer func() { *outputDir = previousDir }()
	*outputDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(*outputDir, "_shared"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		status int
		body   string
	}{
		{status: http.StatusNotFound, body: "missing"},
		{status: http.StatusOK, body: "  "},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = w.Write([]byte(test.body))
		}))
		got := downloadPage(server.Client(), ManPage{Name: "invalid", Section: "1", Platform: "linux", URL: server.URL})
		server.Close()
		if got != "failed" {
			t.Errorf("status %d body %q returned %q", test.status, test.body, got)
		}
	}
}
