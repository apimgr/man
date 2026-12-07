package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/casapps/casman/src/client/cmd"
	"github.com/casapps/casman/src/paths"
)

func TestResolveServerAddressAcceptsMissingInitialConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "cli.yml")
	t.Setenv("CASMAN_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")
	previous := OfficialSite
	OfficialSite = ""
	t.Cleanup(func() { OfficialSite = previous })
	cfg := &cmd.Config{ConfigPath: configPath, Timeout: time.Second}
	tried, err := resolveServerAddress(cfg, clientFlags{})
	if err != nil || cfg.ServerURL != "" || len(tried) != 0 {
		t.Fatalf("resolve missing config = (%q, %#v, %v), want no candidate and no error", cfg.ServerURL, tried, err)
	}
	if _, err := os.Stat(configPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing config stat error = %v, want no file", err)
	}
}

func TestResolveServerAddressSkipsUnverifiedConfiguredServer(t *testing.T) {
	configured := newAutodiscoverServer(t, `{"ok":true,"data":{"name":"somewhere-else"}}`, http.StatusOK)
	official := newAutodiscoverServer(t, fmt.Sprintf(`{"ok":true,"data":{"name":%q}}`, paths.ProjectName), http.StatusOK)
	configPath := filepath.Join(t.TempDir(), "cli.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  primary: "+configured.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASMAN_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")
	previous := OfficialSite
	OfficialSite = official.URL
	t.Cleanup(func() { OfficialSite = previous })
	cfg := &cmd.Config{ConfigPath: configPath, Timeout: time.Second}

	tried, err := resolveServerAddress(cfg, clientFlags{})
	if err != nil {
		t.Fatalf("resolve server: %v", err)
	}
	if cfg.ServerURL != official.URL {
		t.Fatalf("resolved server = %q, want verified OfficialSite %q", cfg.ServerURL, official.URL)
	}
	if len(tried) != 2 || tried[0] != configured.URL || tried[1] != official.URL {
		t.Fatalf("tried candidates = %#v", tried)
	}
	stored, err := loadClientConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := configValue(stored, "server", "primary"); got != configured.URL {
		t.Fatalf("configured server was changed after a skipped candidate: %q", got)
	}
}

func TestResolveServerAddressExplicitEnvironmentFailureStopsFallback(t *testing.T) {
	explicit := newAutodiscoverServer(t, `{"ok":true,"data":{"name":"other"}}`, http.StatusOK)
	validFallback := newAutodiscoverServer(t, fmt.Sprintf(`{"ok":true,"data":{"name":%q}}`, paths.ProjectName), http.StatusOK)
	configPath := filepath.Join(t.TempDir(), "cli.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  primary: "+validFallback.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASMAN_SERVER_PRIMARY", explicit.URL)
	t.Setenv("DOMAIN", "")
	previous := OfficialSite
	OfficialSite = validFallback.URL
	t.Cleanup(func() { OfficialSite = previous })
	cfg := &cmd.Config{ConfigPath: configPath, Timeout: time.Second}

	_, err := resolveServerAddress(cfg, clientFlags{})
	if err == nil || !strings.Contains(err.Error(), "CASMAN_SERVER_PRIMARY") {
		t.Fatalf("explicit environment failure = %v, want an error naming CASMAN_SERVER_PRIMARY", err)
	}
	if cfg.ServerURL != "" {
		t.Fatalf("failed explicit server was retained: %q", cfg.ServerURL)
	}
}

func TestResolveServerAddressValidatesThenPersistsServerFlag(t *testing.T) {
	server := newAutodiscoverServer(t, fmt.Sprintf(`{"ok":true,"data":{"name":%q}}`, paths.ProjectName), http.StatusOK)
	configPath := filepath.Join(t.TempDir(), "cli.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  primary: \"\"\noutput:\n  format: json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASMAN_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")
	cfg := &cmd.Config{ConfigPath: configPath, Timeout: time.Second}
	flags := clientFlags{serverURL: server.URL, serverSet: true}

	if _, err := resolveServerAddress(cfg, flags); err != nil {
		t.Fatalf("resolve validated flag: %v", err)
	}
	if cfg.ServerURL != server.URL {
		t.Fatalf("resolved server = %q, want %q", cfg.ServerURL, server.URL)
	}
	stored, err := loadClientConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := configValue(stored, "server", "primary"); got != server.URL {
		t.Fatalf("validated server flag was not saved: %q", got)
	}
	if got := configValue(stored, "output", "format"); got != "json" {
		t.Fatalf("unrelated config changed: output.format=%q", got)
	}
}

func TestResolveServerAddressDoesNotOverwriteValidSavedServer(t *testing.T) {
	flagServer := newAutodiscoverServer(t, fmt.Sprintf(`{"ok":true,"data":{"name":%q}}`, paths.ProjectName), http.StatusOK)
	savedServer := "https://saved.example"
	configPath := filepath.Join(t.TempDir(), "cli.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  primary: "+savedServer+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASMAN_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	cfg := &cmd.Config{ConfigPath: configPath, Timeout: time.Second}
	if _, err := resolveServerAddress(cfg, clientFlags{serverURL: flagServer.URL, serverSet: true}); err != nil {
		t.Fatalf("resolve validated flag: %v", err)
	}
	stored, err := loadClientConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := configValue(stored, "server", "primary"); got != savedServer {
		t.Fatalf("valid saved server was replaced: %q", got)
	}
}

func TestDomainServerURL(t *testing.T) {
	for _, test := range []struct {
		domain string
		port   string
		want   string
		ok     bool
	}{
		{domain: "example.test", want: "https://example.test", ok: true},
		{domain: "example.test", port: "80", want: "http://example.test:80", ok: true},
		{domain: "example.test", port: "8443", want: "https://example.test:8443", ok: true},
		{domain: "http://example.test/path", port: "8080", want: "https://example.test:8080", ok: true},
		{domain: "https://Example.test.:443/path", want: "https://example.test", ok: true},
		{domain: "[::1]", port: "80", want: "http://[::1]:80", ok: true},
		{domain: "example.test", port: "bad", ok: false},
		{domain: "", ok: false},
	} {
		got, ok := domainServerURL(test.domain, test.port)
		if got != test.want || ok != test.ok {
			t.Errorf("domainServerURL(%q, %q) = %q, %t; want %q, %t", test.domain, test.port, got, ok, test.want, test.ok)
		}
	}
}

func TestServerAutodiscoverRequiresProjectIdentity(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		code int
		want bool
	}{
		{name: "matching project", body: fmt.Sprintf(`{"ok":true,"data":{"name":%q}}`, paths.ProjectName), code: http.StatusOK, want: true},
		{name: "wrong project", body: `{"ok":true,"data":{"name":"other"}}`, code: http.StatusOK},
		{name: "not ok", body: fmt.Sprintf(`{"ok":false,"data":{"name":%q}}`, paths.ProjectName), code: http.StatusOK},
		{name: "html", body: "<html>not this service</html>", code: http.StatusOK},
		{name: "not found", body: "{}", code: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := newAutodiscoverServer(t, test.body, test.code)
			got, err := serverAutodiscoverMatches(server.URL, time.Second)
			if test.code == http.StatusOK && test.name == "html" {
				if err == nil {
					t.Fatal("HTML discovery body unexpectedly decoded")
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("serverAutodiscoverMatches = %t, %v; want %t, nil", got, err, test.want)
			}
		})
	}
}

func newAutodiscoverServer(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/autodiscover" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}
