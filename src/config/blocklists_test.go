package config

import (
	"reflect"
	"testing"
)

func TestBlocklistConfigurationDefaults(t *testing.T) {
	got := defaultConfig(PathConfig{}).Server.Security.Blocklists
	if !got.Enabled || !got.AutoUpdate || !got.LogBlocked || got.Action != "reject" {
		t.Fatalf("blocklist defaults = %+v", got)
	}
}

func TestValidateBlocklistConfiguration(t *testing.T) {
	enabled := false
	cfg := BlocklistsConfig{
		Action: "silently-ignore",
		ExtraSources: []BlocklistSourceConfig{
			{ID: "firehol_level1", Type: "ip", URL: "https://example.test/list", Format: "plain"},
			{ID: "ads", Type: "domain", URL: "https://example.test/list", Format: "auto", Enabled: &enabled},
			{ID: "bad-format", Type: "domain", URL: "https://example.test/list", Format: "hosts"},
			{ID: "insecure", Type: "ip", URL: "http://example.test/list", Format: "plain"},
			{ID: "ads", Type: "ip", URL: "https://example.test/duplicate", Format: "plain"},
		},
	}
	validateBlocklistsConfig(&cfg, "test.yml")
	if cfg.Action != "reject" {
		t.Fatalf("action = %q, want reject", cfg.Action)
	}
	if cfg.ExtraSources[0].Enabled == nil || *cfg.ExtraSources[0].Enabled {
		t.Fatal("reserved built-in source ID was not disabled")
	}
	if cfg.ExtraSources[1].Enabled == nil || *cfg.ExtraSources[1].Enabled {
		t.Fatal("explicit disabled source was changed")
	}
	if cfg.ExtraSources[2].Enabled == nil || *cfg.ExtraSources[2].Enabled {
		t.Fatal("incompatible source format was not disabled")
	}
	if cfg.ExtraSources[3].Enabled == nil || *cfg.ExtraSources[3].Enabled {
		t.Fatal("non-HTTPS source was not disabled")
	}
	if cfg.ExtraSources[4].Enabled == nil || *cfg.ExtraSources[4].Enabled {
		t.Fatal("duplicate source ID was not disabled")
	}
}

func TestValidateBlocklistSourceDefaults(t *testing.T) {
	cfg := BlocklistsConfig{Action: "drop", ExtraSources: []BlocklistSourceConfig{{
		ID: "malware", Type: "ip", URL: "https://lists.example.test/ips.txt",
	}}}
	validateBlocklistsConfig(&cfg, "test.yml")
	if cfg.ExtraSources[0].Enabled == nil || !*cfg.ExtraSources[0].Enabled || cfg.ExtraSources[0].Format != "auto" {
		t.Fatalf("source defaults = %+v", cfg.ExtraSources[0])
	}
}

func TestTrustedProxyConfigurationDefaultsAndNormalization(t *testing.T) {
	defaults := defaultConfig(PathConfig{}).Server.TrustedProxies
	if defaults.ClientIPHeader != "auto" || defaults.Additional == nil || len(defaults.Additional) != 0 {
		t.Fatalf("trusted proxy defaults = %+v", defaults)
	}
	config := TrustedProxiesConfig{
		ClientIPHeader: "x-forwarded-for",
		Additional:     []string{" 203.0.113.9 ", "203.0.113.9/32", "198.51.100.77/24", "LB.Internal.Example", "bad host", "192.0.2.1"},
	}
	validateTrustedProxiesConfig(&config, "test.yml")
	if config.ClientIPHeader != "X-Forwarded-For" {
		t.Fatalf("client IP header = %q", config.ClientIPHeader)
	}
	want := []string{"203.0.113.9/32", "198.51.100.0/24", "lb.internal.example", "192.0.2.1/32"}
	if !reflect.DeepEqual(config.Additional, want) {
		t.Fatalf("additional proxies = %#v, want %#v", config.Additional, want)
	}
}

func TestTrustedProxyConfigurationRejectsUnsupportedHeader(t *testing.T) {
	config := TrustedProxiesConfig{ClientIPHeader: "X-Forwarded-Host", Additional: []string{"0.0.0.0/0", "localhost"}}
	validateTrustedProxiesConfig(&config, "test.yml")
	if config.ClientIPHeader != "auto" || len(config.Additional) != 0 {
		t.Fatalf("invalid trusted proxy config = %+v", config)
	}
}
