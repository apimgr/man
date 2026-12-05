//go:build gui && darwin

package gui

import (
	"os/exec"
	"strings"
)

func systemDarkMode() bool {
	output, err := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output()
	return err == nil && strings.EqualFold(strings.TrimSpace(string(output)), "dark")
}
