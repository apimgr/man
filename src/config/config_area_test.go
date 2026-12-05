package config

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareConfigAreaUsesCurrentAndWarnsOnceWhenBothExist(t *testing.T) {
	configDir := t.TempDir()
	current := filepath.Join(configDir, "server.d")
	legacy := filepath.Join(configDir, "yaml.d")
	if err := os.Mkdir(current, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, "current.yml"), []byte("server:\n  port: '8101'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "ignored.yml"), []byte("server:\n  port: '8102'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&warnings)
	defer log.SetOutput(previousOutput)
	for range 2 {
		got, err := prepareConfigAreaDir(configDir)
		if err != nil || got != current {
			t.Fatalf("prepareConfigAreaDir() = %q, %v; want current directory", got, err)
		}
	}
	if count := strings.Count(warnings.String(), "both server.d and legacy yaml.d exist"); count != 1 {
		t.Fatalf("both-directory warning count = %d, want one: %q", count, warnings.String())
	}
	if _, err := os.Stat(filepath.Join(legacy, "ignored.yml")); err != nil {
		t.Fatalf("legacy directory was changed: %v", err)
	}
}

func TestPrepareConfigAreaReadsLegacyDirectoryWhenConfigIsReadOnly(t *testing.T) {
	configDir := t.TempDir()
	legacy := filepath.Join(configDir, "yaml.d")
	if err := os.Mkdir(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "early.yml"), []byte("server:\n  port: '8103'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(configDir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(configDir, 0o700) }()
	var warnings bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&warnings)
	defer log.SetOutput(previousOutput)
	for range 2 {
		got, err := prepareConfigAreaDir(configDir)
		if err != nil || got != legacy {
			t.Fatalf("prepareConfigAreaDir() = %q, %v; want legacy fallback", got, err)
		}
	}
	if count := strings.Count(warnings.String(), "config directory is read-only"); count != 1 {
		t.Fatalf("read-only warning count = %d, want one: %q", count, warnings.String())
	}
	if _, err := os.Stat(filepath.Join(configDir, "server.d")); !os.IsNotExist(err) {
		t.Fatalf("read-only migration unexpectedly created server.d: %v", err)
	}
}
