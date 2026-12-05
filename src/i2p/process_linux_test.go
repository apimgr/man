//go:build linux

package i2p

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestParentDeathSignalCleansUpChildAfterParentSIGKILL(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	setParentDeathSignal(cmd)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.Pdeathsig != syscall.SIGTERM {
		t.Fatalf("parent-death signal = %#v, want SIGTERM after any parent exit including SIGKILL", cmd.SysProcAttr)
	}
}

func TestReapPIDLeavesUnownedProcessRunning(t *testing.T) {
	if os.Getenv("CASMAN_I2P_REAP_HELPER") == "1" {
		for {
			time.Sleep(time.Hour)
		}
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestReapPIDLeavesUnownedProcessRunning$")
	cmd.Env = append(os.Environ(), "CASMAN_I2P_REAP_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	pidFile := filepath.Join(t.TempDir(), "i2pd.pid")
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600); err != nil {
		t.Fatal(err)
	}
	reapPID(pidFile, executable, "/tmp/casman-i2p/i2pd.conf")
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("unowned process was terminated: %v", err)
	}
}
