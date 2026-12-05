//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package i2p

import (
	"os"
	"os/exec"
)

func setParentDeathSignal(*exec.Cmd) {}

func signalChild(process *os.Process) error {
	return process.Signal(os.Interrupt)
}

func reapPID(string, string, string) {}
