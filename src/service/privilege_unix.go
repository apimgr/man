//go:build !windows

package service

import "os"

func isPrivilegedContext() bool {
	return os.Geteuid() == 0
}
