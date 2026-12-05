package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	configAreaName       = "server.d"
	legacyConfigAreaName = "yaml.d"
)

var configAreaWarnings sync.Map

func ConfigAreaDir(configDir string) string {
	current := filepath.Join(configDir, configAreaName)
	legacy := filepath.Join(configDir, legacyConfigAreaName)
	if _, err := os.Lstat(current); err == nil {
		return current
	}
	if _, err := os.Lstat(legacy); err == nil {
		return legacy
	}
	return current
}

func prepareConfigAreaDir(configDir string) (string, error) {
	current := filepath.Join(configDir, configAreaName)
	legacy := filepath.Join(configDir, legacyConfigAreaName)
	if _, err := os.Lstat(current); err == nil {
		if _, legacyErr := os.Lstat(legacy); legacyErr == nil {
			warnConfigAreaOnce(configDir+"\x00both", "WARNING: both server.d and legacy yaml.d exist; yaml.d is ignored")
		} else if !os.IsNotExist(legacyErr) {
			return "", legacyErr
		}
		return current, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	legacyInfo, err := os.Lstat(legacy)
	if os.IsNotExist(err) {
		return current, nil
	}
	if err != nil {
		return "", err
	}
	if legacyInfo.IsDir() {
		parent, parentErr := os.Stat(configDir)
		if parentErr != nil {
			return "", parentErr
		}
		if parent.Mode().Perm()&0o222 == 0 {
			warnConfigAreaOnce(configDir+"\x00readonly", "WARNING: config directory is read-only; legacy yaml.d is read as server.d")
			return legacy, nil
		}
	}
	if err := os.Rename(legacy, current); err == nil {
		return current, nil
	} else if os.IsPermission(err) || strings.Contains(strings.ToLower(err.Error()), "read-only file system") {
		warnConfigAreaOnce(configDir+"\x00readonly", "WARNING: config directory is read-only; legacy yaml.d is read as server.d")
		return legacy, nil
	} else {
		return "", fmt.Errorf("rename legacy config directory %s to %s: %w", legacy, current, err)
	}
}

func warnConfigAreaOnce(key, message string) {
	if _, loaded := configAreaWarnings.LoadOrStore(key, struct{}{}); !loaded {
		log.Print(message)
	}
}
