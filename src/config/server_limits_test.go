package config

import "testing"

func TestParseSizeBytes(t *testing.T) {
	tests := []struct {
		value string
		want  int64
		valid bool
	}{
		{value: "10MB", want: 10 * 1024 * 1024, valid: true},
		{value: "1.5GB", want: 1536 * 1024 * 1024, valid: true},
		{value: "512 B", want: 512, valid: true},
		{value: "0MB"},
		{value: "-1MB"},
		{value: "10"},
		{value: "10XB"},
		{value: "999999999999TB"},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got, err := parseSizeBytes(test.value)
			if test.valid {
				if err != nil || got != test.want {
					t.Fatalf("parseSizeBytes(%q) = %d, %v; want %d", test.value, got, err, test.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("parseSizeBytes(%q) = %d, want an error", test.value, got)
			}
		})
	}
}

func TestValidateServerLimitsUsesDefaultForInvalidBodySize(t *testing.T) {
	limits := ServerLimitsConfig{MaxBodySize: "invalid"}
	validateServerLimitsConfig(&limits, "security.yml", map[string]string{"server.limits.max_body_size": "security.yml"})
	if limits.MaxBodySize != "10MB" || limits.MaxBodySizeBytes() != 10*1024*1024 {
		t.Fatalf("invalid body size was not reset: %+v", limits)
	}
}

func TestConfigChangeClassifiesBodyLimitAsHotAndTimeoutsAsGraceful(t *testing.T) {
	if got := configChangeClass("server.limits.max_body_size"); got != "hot" {
		t.Fatalf("body-size change class = %q, want hot", got)
	}
	if got := configChangeClass("server.limits.read_timeout"); got != "graceful" {
		t.Fatalf("timeout change class = %q, want graceful", got)
	}
}

func TestWebSecurityHeaderChangesAreHotReloaded(t *testing.T) {
	for _, key := range []string{"web.hsts.enabled", "web.csp.mode", "web.headers.nel.sample_rate", "web.reports.rate_limit_per_minute", "server.csrf.enabled", "server.csrf.exempt_paths"} {
		if got := configChangeClass(key); got != "hot" {
			t.Errorf("%s change class = %q, want hot", key, got)
		}
	}
}
