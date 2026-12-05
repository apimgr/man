//go:build !windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func daemonize() (bool, error) {
	if os.Getenv("_DAEMON_CHILD") != "" || os.Getppid() == 1 {
		return true, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("resolve executable: %w", err)
	}
	cmd := exec.Command(executable, filterDaemonFlag(os.Args[1:])...)
	cmd.Env = append(os.Environ(), "_DAEMON_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("start daemon process: %w", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Process.Release(); err != nil {
		return false, fmt.Errorf("release daemon process: %w", err)
	}
	fmt.Printf("Daemon started with PID %d\n", pid)
	return false, nil
}

func filterDaemonFlag(args []string) []string {
	filtered := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--daemon" {
			if i+1 < len(args) && (args[i+1] == "true" || args[i+1] == "false") {
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "--daemon=") {
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}
