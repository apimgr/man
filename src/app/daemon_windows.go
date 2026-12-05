//go:build windows

package app

import (
	"fmt"
	"os"
)

func daemonize() (bool, error) {
	fmt.Fprintln(os.Stderr, "Warning: --daemon is not supported on Windows")
	fmt.Fprintln(os.Stderr, "Use --service --install for Windows Service")
	return true, nil
}
