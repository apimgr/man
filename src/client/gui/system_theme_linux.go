//go:build gui && linux

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func systemDarkMode() bool {
	if strings.Contains(strings.ToLower(os.Getenv("GTK_THEME")), "dark") {
		return true
	}
	if output, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output(); err == nil && strings.Contains(strings.ToLower(string(output)), "dark") {
		return true
	}
	if configDir, err := os.UserConfigDir(); err == nil {
		data, readErr := os.ReadFile(filepath.Join(configDir, "kdeglobals"))
		if readErr == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "colorscheme=") && strings.Contains(strings.ToLower(line), "dark") {
					return true
				}
			}
		}
	}
	return false
}
