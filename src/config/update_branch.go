package config

import "strings"

func normalizeUpdateBranch(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "stable":
		return "stable", true
	case "beta":
		return "beta", true
	case "devel", "daily", "rolling", "dev", "development":
		return "devel", true
	default:
		return "stable", false
	}
}
