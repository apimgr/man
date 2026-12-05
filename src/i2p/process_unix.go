//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package i2p

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func setParentDeathSignal(*exec.Cmd) {}

func signalChild(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}

// reapPID signals only a process whose command identifies this i2pd binary and
// the config file owned by this application.
func reapPID(path, binary, conf string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return
	}
	output, err := exec.Command("ps", "-p", fmt.Sprint(pid), "-o", "command=").Output()
	if err != nil {
		return
	}
	command := string(output)
	args := strings.Fields(command)
	if !matchesI2PDArgs(args, binary, conf) {
		return
	}
	process, err := os.FindProcess(pid)
	if err != nil || process.Signal(syscall.SIGTERM) != nil {
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if process.Signal(syscall.Signal(0)) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = process.Kill()
}
