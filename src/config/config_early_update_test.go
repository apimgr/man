package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPeekStartupSettingsIgnoresUpdatePolicy(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "server.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "server.yml"), []byte("server:\n  port: 8080\n  update:\n    branch: beta\n    defer_days: 30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "server.d", "maintenance.yml"), []byte("server:\n  update:\n    branch: devel\n    defer_days: 12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: directory, DataDir: directory})
	if settings.Port != "8080" {
		t.Fatalf("early port = %q, want 8080", settings.Port)
	}
}
