//go:build !windows

package config

import "os"

func isPrivilegedContext() bool {
	return os.Geteuid() == 0
}
