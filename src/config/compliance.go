package config

import (
	"strconv"
	"strings"
)

// EnabledStandards returns enabled standards in the canonical AI.md order.
func (c ComplianceConfig) EnabledStandards() []string {
	standards := []struct {
		name    string
		enabled bool
	}{
		{"gdpr", c.GDPR},
		{"ccpa", c.CCPA},
		{"hipaa", c.HIPAA},
		{"soc2", c.SOC2},
		{"pci_dss", c.PCIDSS},
		{"iso27001", c.ISO27001},
		{"fedramp", c.FedRAMP},
		{"lgpd", c.LGPD},
		{"pipeda", c.PIPEDA},
		{"appi", c.APPI},
		{"pdpa", c.PDPA},
	}
	enabled := make([]string, 0, len(standards))
	for _, standard := range standards {
		if standard.enabled {
			enabled = append(enabled, standard.name)
		}
	}
	return enabled
}

// Enabled reports whether any compliance standard is active.
func (c ComplianceConfig) Enabled() bool {
	return len(c.EnabledStandards()) > 0
}

// EffectiveAuditRetention enforces the longest enabled standard's minimum.
// Count-only retention cannot satisfy a minimum measured in elapsed time.
func EffectiveAuditRetention(configured string, compliance ComplianceConfig) string {
	minimumDays := 0
	for _, standard := range []struct {
		enabled bool
		days    int
	}{{compliance.GDPR, 365}, {compliance.CCPA, 365}, {compliance.HIPAA, 2190}, {compliance.SOC2, 365}, {compliance.PCIDSS, 365}, {compliance.ISO27001, 1095}} {
		if standard.enabled && standard.days > minimumDays {
			minimumDays = standard.days
		}
	}
	if minimumDays == 0 || strings.EqualFold(strings.TrimSpace(configured), "forever") {
		if strings.TrimSpace(configured) == "" {
			return "none"
		}
		return configured
	}
	configuredDays, ageBased := auditRetentionDays(configured)
	if ageBased && configuredDays >= minimumDays {
		return configured
	}
	return strconv.Itoa(minimumDays) + "d"
}

func auditRetentionDays(value string) (int, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) < 2 {
		return 0, false
	}
	amount, err := strconv.Atoi(value[:len(value)-1])
	if err != nil || amount < 0 {
		return 0, false
	}
	switch value[len(value)-1] {
	case 'd':
		return amount, true
	case 'w':
		return amount * 7, true
	case 'm':
		return amount * 30, true
	default:
		return 0, false
	}
}
