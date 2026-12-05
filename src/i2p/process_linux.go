//go:build linux

package i2p

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func setParentDeathSignal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

func signalChild(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}

// reapPID only signals a process whose command line proves it is the i2pd
// child configured by this application. A stale or reused PID is never killed.
func reapPID(path, binary, conf string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return
	}
	cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return
	}
	parts := bytes.Split(cmdline, []byte{0})
	args := make([]string, 0, len(parts))
	for _, part := range parts {
		if len(part) != 0 {
			args = append(args, string(part))
		}
	}
	if !matchesI2PDArgs(args, binary, conf) {
		return
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := process.Signal(syscall.Signal(0)); err != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = process.Kill()
}
