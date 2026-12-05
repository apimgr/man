//go:build gui && linux

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func autostartSupported() bool { return true }

func autostartPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "autostart", "casman-cli.desktop"), nil
}

func autostartEnabled() bool {
	path, err := autostartPath()
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func setAutostart(enabled bool, language string) error {
	path, err := autostartPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return err
	}
	content := linuxAutostartEntry(guiText(language, "window_title"), guiText(language, "autostart_comment"), executable)
	return writeAutostartFile(path, []byte(content))
}

func linuxAutostartEntry(name, comment, executable string) string {
	return fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nComment=%s\nExec=%s\nTerminal=false\nX-GNOME-Autostart-enabled=true\n", desktopEntryEscape(name), desktopEntryEscape(comment), desktopEntryQuote(executable))
}

func desktopEntryEscape(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\n", " ", "\r", " ")
	return replacer.Replace(value)
}

func desktopEntryQuote(value string) string {
	value = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$", "%", "%%").Replace(value)
	return "\"" + value + "\""
}
