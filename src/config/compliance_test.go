package config

import "testing"

func TestEffectiveAuditRetentionUsesStrictestEnabledStandard(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		compliance ComplianceConfig
		want       string
	}{
		{name: "disabled preserves count", configured: "5", want: "5"},
		{name: "gdpr enforces one year", configured: "none", compliance: ComplianceConfig{GDPR: true}, want: "365d"},
		{name: "hipaa wins overlap", configured: "12m", compliance: ComplianceConfig{GDPR: true, HIPAA: true}, want: "2190d"},
		{name: "longer age retention preserved", configured: "2500d", compliance: ComplianceConfig{HIPAA: true}, want: "2500d"},
		{name: "forever preserved", configured: "forever", compliance: ComplianceConfig{HIPAA: true}, want: "forever"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := EffectiveAuditRetention(test.configured, test.compliance); got != test.want {
				t.Fatalf("EffectiveAuditRetention() = %q, want %q", got, test.want)
			}
		})
	}
}
