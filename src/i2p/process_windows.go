//go:build windows

package i2p

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func setParentDeathSignal(*exec.Cmd) {}

func signalChild(process *os.Process) error {
	return process.Kill()
}

// reapPID requires the Windows command line to match this application's i2pd
// executable and private config before terminating the recorded process.
func reapPID(path, binary, conf string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return
	}
	script := "$p=Get-CimInstance Win32_Process -Filter ('ProcessId=' + [int]$args[0]); if ($p -and $p.ExecutablePath -eq $args[1] -and $p.CommandLine.Contains('--conf ' + $args[2])) { 'MATCH' }"
	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script, fmt.Sprint(pid), binary, conf).Output()
	if err != nil || strings.TrimSpace(string(out)) != "MATCH" {
		return
	}
	process, err := os.FindProcess(pid)
	if err == nil {
		_ = process.Kill()
	}
}
