//go:build windows

package service

import (
	"os/user"
	"strings"

	"golang.org/x/sys/windows"
)

func isPrivilegedContext() bool {
	if windows.GetCurrentProcessToken().IsElevated() {
		return true
	}
	current, err := user.Current()
	if err != nil {
		return false
	}
	name := strings.ToUpper(current.Username)
	return strings.HasPrefix(name, `NT SERVICE\`) || name == `SYSTEM` || name == `LOCAL SERVICE` || name == `NETWORK SERVICE` || name == `NT AUTHORITY\SYSTEM` || name == `NT AUTHORITY\LOCAL SERVICE` || name == `NT AUTHORITY\NETWORK SERVICE`
}
