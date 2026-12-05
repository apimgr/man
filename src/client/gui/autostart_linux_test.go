//go:build gui && linux

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxAutostartEntryRunsAbsoluteBinaryWithoutArguments(t *testing.T) {
	entry := linuxAutostartEntry("Casman CLI", "Open Casman at login", "/opt/Casman CLI/casman")
	for _, want := range []string{
		"[Desktop Entry]",
		"Name=Casman CLI",
		`Exec="/opt/Casman CLI/casman"`,
		"Terminal=false",
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("autostart entry does not contain %q: %s", want, entry)
		}
	}
	if strings.Contains(entry, "--") {
		t.Fatalf("autostart entry unexpectedly includes arguments: %s", entry)
	}
}

func TestLinuxAutostartPersistsAndRemovesOnlyUnderConfiguredUserRoot(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)
	path, err := autostartPath()
	if err != nil {
		t.Fatalf("resolve autostart path: %v", err)
	}
	wantPath := filepath.Join(configRoot, "autostart", "casman-cli.desktop")
	if path != wantPath {
		t.Fatalf("autostart path = %q, want %q", path, wantPath)
	}
	if autostartEnabled() {
		t.Fatal("autostart reports enabled before an entry exists")
	}
	if err := setAutostart(true, "en"); err != nil {
		t.Fatalf("enable autostart: %v", err)
	}
	if !autostartEnabled() {
		t.Fatal("autostart does not report the created entry")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat entry: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("entry mode = %04o, want 0600", info.Mode().Perm())
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read entry: %v", err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		t.Fatalf("make test executable absolute: %v", err)
	}
	if !strings.Contains(string(content), "Exec="+desktopEntryQuote(executable)+"\n") {
		t.Errorf("entry does not contain the absolute executable without arguments: %s", content)
	}
	if err := setAutostart(false, "en"); err != nil {
		t.Fatalf("disable autostart: %v", err)
	}
	if autostartEnabled() {
		t.Fatal("autostart still reports enabled after removal")
	}
}
