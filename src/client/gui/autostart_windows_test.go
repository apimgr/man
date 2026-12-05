//go:build gui && windows

package gui

import "testing"

func TestWindowsAutostartUsesPerUserRunValue(t *testing.T) {
	if autostartRegistryPath != `Software\Microsoft\Windows\CurrentVersion\Run` {
		t.Fatalf("autostart registry path = %q", autostartRegistryPath)
	}
	if autostartRegistryName != "casman-cli" {
		t.Fatalf("autostart registry value = %q", autostartRegistryName)
	}
	if got := windowsAutostartCommand(`C:\Program Files\Casman\casman-cli.exe`); got != `"C:\Program Files\Casman\casman-cli.exe"` {
		t.Fatalf("autostart command = %q, want quoted absolute executable", got)
	}
}
