//go:build !windows

package service

import (
	"context"
	"errors"
)

// IsWindowsService always returns false on non-Windows platforms.
func IsWindowsService() (bool, error) { return false, nil }

// RunWindowsService is unavailable on non-Windows platforms.
func RunWindowsService(string, func(context.Context, chan struct{}) error) error {
	return errors.New("windows service mode is unavailable on this platform")
}
