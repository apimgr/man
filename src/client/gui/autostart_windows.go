//go:build gui && windows

package gui

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartRegistryName = "casman-cli"
)

func autostartSupported() bool { return true }

func autostartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autostartRegistryName)
	return err == nil && value != ""
}

func setAutostart(enabled bool, _ string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		if !enabled && err == registry.ErrNotExist {
			return nil
		}
		if !enabled {
			return err
		}
		key, err = registry.CreateKey(registry.CURRENT_USER, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return err
		}
	}
	defer key.Close()
	if !enabled {
		if err := key.DeleteValue(autostartRegistryName); err != nil && err != registry.ErrNotExist {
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
	return key.SetStringValue(autostartRegistryName, windowsAutostartCommand(executable))
}

func windowsAutostartCommand(executable string) string {
	return `"` + executable + `"`
}
