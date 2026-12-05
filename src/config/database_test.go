package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDatabaseConfigPoolDefaultsAndRemoteURL(t *testing.T) {
	cfg := DatabaseConfig{
		Driver: "turso",
		URL:    "libsql://db.example.test?authToken=fixture",
		Pool:   DatabasePoolConfig{MaxOpen: 0, MaxIdle: 30, MaxLifetime: "invalid", MaxIdleTime: "0s"},
	}
	validateDatabaseConfig(&cfg, "server.yml", "/var/lib/casman/db")
	if cfg.Driver != "libsql" || cfg.URL != "libsql://db.example.test?authToken=fixture" {
		t.Fatalf("normalized remote database = (%q, %q)", cfg.Driver, cfg.URL)
	}
	if got, want := cfg.Pool, (DatabasePoolConfig{MaxOpen: 25, MaxIdle: 5, MaxLifetime: "5m", MaxIdleTime: "1m"}); got != want {
		t.Fatalf("invalid pool settings = %+v, want %+v", got, want)
	}
}

func TestLoadDatabasePoolSettings(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	contents := []byte("server:\n  database:\n    pool:\n      max_open: 60\n      max_idle: 10\n      max_lifetime: 10m\n      max_idle_time: 2m\n")
	if err := os.WriteFile(filepath.Join(configDir, "server.yml"), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(configDir, filepath.Join(root, "data"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := cfg.Server.Database.Pool, (DatabasePoolConfig{MaxOpen: 60, MaxIdle: 10, MaxLifetime: "10m", MaxIdleTime: "2m"}); got != want {
		t.Fatalf("database pool config = %+v, want %+v", got, want)
	}
}

func TestValidateDatabaseConfigPreservesRemoteURLWithoutCredentials(t *testing.T) {
	cfg := DatabaseConfig{Driver: "libsql", URL: "https://db.example.test"}
	validateDatabaseConfig(&cfg, "server.yml", "/var/lib/casman/db")
	if cfg.Driver != "libsql" || cfg.URL != "https://db.example.test" {
		t.Fatalf("remote config was replaced by a fallback: %+v", cfg)
	}
}

func TestValidateDatabaseConfigPreservesPlainHTTPForPrivateHostValidation(t *testing.T) {
	cfg := DatabaseConfig{Driver: "libsql", URL: "http://db.example.test"}
	validateDatabaseConfig(&cfg, "server.yml", "/var/lib/casman/db")
	if cfg.Driver != "libsql" || cfg.URL != "http://db.example.test" {
		t.Fatalf("private HTTP URL was replaced during generic validation: %+v", cfg)
	}
}

func TestNormalizeDatabaseDriverTreatsHTTPAsLibSQL(t *testing.T) {
	if got := normalizeDatabaseDriver("", "http://db.example.test"); got != "libsql" {
		t.Fatalf("private HTTP database driver = %q, want libsql", got)
	}
}

func TestRootHealthzAliasDefaultsDisabledAndCanBeEnabled(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "data")

	defaults, err := Load(configDir, dataDir)
	if err != nil {
		t.Fatalf("load default config: %v", err)
	}
	if defaults.Server.Healthz.Root.Enabled {
		t.Fatal("root health alias is enabled by default")
	}

	settings := []byte("server:\n  healthz:\n    root:\n      enabled: true\n")
	if err := os.WriteFile(filepath.Join(configDir, "server.yml"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	enabled, err := Load(configDir, dataDir)
	if err != nil {
		t.Fatalf("load configured health alias: %v", err)
	}
	if !enabled.Server.Healthz.Root.Enabled {
		t.Fatal("explicit root health alias setting was ignored")
	}
}
