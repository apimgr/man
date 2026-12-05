//go:build !windows

package tor

import (
	"os"
	"syscall"
)

func terminateChild(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}
