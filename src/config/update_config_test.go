package config

import "testing"

func TestValidateUpdateConfigNormalizesChannels(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "stable", want: "stable"},
		{input: " BETA ", want: "beta"},
		{input: "daily", want: "devel"},
		{input: "rolling", want: "devel"},
		{input: "development", want: "devel"},
		{input: "", want: "stable"},
		{input: "unknown", want: "stable"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			cfg := &UpdateConfig{Branch: test.input}
			validateUpdateConfig(cfg, "test")
			if cfg.Branch != test.want {
				t.Fatalf("Branch = %q, want %q", cfg.Branch, test.want)
			}
		})
	}
}

func TestValidateUpdateConfigBoundsDeferral(t *testing.T) {
	for _, days := range []int{-1, 366} {
		cfg := &UpdateConfig{Branch: "stable", DeferDays: days, CLIMinVersion: " 2.4.0 "}
		validateUpdateConfig(cfg, "test")
		if cfg.DeferDays != 0 {
			t.Errorf("DeferDays = %d, want 0 for input %d", cfg.DeferDays, days)
		}
		if cfg.CLIMinVersion != "2.4.0" {
			t.Errorf("CLIMinVersion = %q, want trimmed value", cfg.CLIMinVersion)
		}
	}
}
