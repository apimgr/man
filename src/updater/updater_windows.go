//go:build windows
// +build windows

// Package updater implements self-update functionality.
// This file contains Windows-specific implementations.
package updater

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	"golang.org/x/sys/windows"
)

// ReplaceBinary replaces the running binary (Windows).
// Windows cannot delete/rename a running executable, so we:
// 1. Rename current binary to .old
// 2. Move new binary to current path
// 3. The .old file will be cleaned up on next update or manually
func ReplaceBinary(currentPath, newBinaryPath string) error {
	oldPath := currentPath + ".old." + strconv.FormatInt(time.Now().UTC().UnixNano(), 10)

	// Rename running binary to .old (this works on Windows)
	if err := os.Rename(currentPath, oldPath); err != nil {
		return fmt.Errorf("failed to rename current binary: %w", err)
	}

	// Move new binary to current path
	if err := os.Rename(newBinaryPath, currentPath); err != nil {
		// Try to restore original
		_ = os.Rename(oldPath, currentPath)
		return fmt.Errorf("failed to move new binary: %w", err)
	}
	oldPathPtr, err := windows.UTF16PtrFromString(oldPath)
	if err == nil {
		_ = windows.MoveFileEx(oldPathPtr, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}

	return nil
}

// RestartSelf starts a new instance and exits (Windows).
// Windows doesn't support exec() replacement, so we spawn new process and exit.
func RestartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	// Start new process
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start new process: %w", err)
	}

	// Give the new process time to start
	time.Sleep(100 * time.Millisecond)

	// Exit current process
	os.Exit(0)
	return nil
}

// RestartServer starts the server entry point without the one-shot maintenance
// command that requested the restart.
func RestartServer() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, serverRestartArgs(os.Args[1:])...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start updated server: %w", err)
	}
	os.Exit(0)
	return nil
}
