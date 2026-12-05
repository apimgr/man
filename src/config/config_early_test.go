package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPeekStartupSettingsMergesOnlyStartupFiles(t *testing.T) {
	dir := t.TempDir()
	areaDir := filepath.Join(dir, "server.d")
	if err := os.Mkdir(areaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"server.yml":            "server:\n  port: 8080\n  address: 127.0.0.1\n  daemonize: false\n  pidfile: true\n",
		"server.d/10-daemon.yml":  "server:\n  daemonize: true\n",
		"server.d/20-daemon.yaml": "server:\n  daemonize: false\n",
		"secrets.yml":           "server:\n  daemonize: true\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if settings.Port != "8080" || settings.Address != "127.0.0.1" || settings.Daemonize || !settings.PIDFile {
		t.Fatalf("startup settings = %+v", settings)
	}
}

func TestPeekStartupSettingsSkipsMalformedFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("server:\n  daemonize: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	areaDir := filepath.Join(dir, "server.d")
	if err := os.Mkdir(areaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(areaDir, "10-invalid.yml"), []byte("server: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if !settings.Daemonize {
		t.Fatal("malformed drop-in changed the valid server.yml daemonize value")
	}
}

func TestPeekStartupSettingsReadsOnlyAuditGroupForEarlyPermissions(t *testing.T) {
	dir := t.TempDir()
	areaDir := filepath.Join(dir, "server.d")
	if err := os.Mkdir(areaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("server:\n  logs:\n    audit:\n      group: operators\n    server:\n      format: invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(areaDir, "logs.yml"), []byte("server:\n  logs:\n    audit:\n      group: auditors\n    server:\n      format: also-invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if settings.AuditGroup != "auditors" {
		t.Fatalf("audit group = %q, want final merged value auditors", settings.AuditGroup)
	}
}

func TestPeekStartupSettingsRejectsMalformedAuditGroupType(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("server:\n  logs:\n    audit:\n      group: 123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if settings.AuditGroup != "" {
		t.Fatalf("malformed audit group = %q, want unset", settings.AuditGroup)
	}
}

func TestPeekStartupSettingsReadsSafeAuditFilename(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("server:\n  logs:\n    audit:\n      filename: security-events.jsonl\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if settings.AuditFilename != "security-events.jsonl" {
		t.Fatalf("audit filename = %q, want security-events.jsonl", settings.AuditFilename)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("server:\n  logs:\n    audit:\n      filename: ../outside.log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings = PeekStartupSettings(PathConfig{ConfigDir: dir, DataDir: dir})
	if settings.AuditFilename != "audit.log" {
		t.Fatalf("unsafe audit filename = %q, want audit.log", settings.AuditFilename)
	}
}
