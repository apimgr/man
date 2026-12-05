//go:build !windows

package pidfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestProcessExistsMatchesCurrentExecutable(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name, err := processExecutableName(os.Getpid())
	if err != nil {
		t.Fatalf("processExecutableName(): %v", err)
	}
	if name != filepath.Base(executable) {
		t.Fatalf("current process name = %q, want %q", name, filepath.Base(executable))
	}

	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skipf("sleep is unavailable: %v", err)
	}
	command := exec.Command(sleep, "30")
	if err := command.Start(); err != nil {
		t.Fatalf("start unrelated process: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	if processExists(command.Process.Pid) {
		processExecutable, _ := os.Readlink(filepath.Join("/proc", strconv.Itoa(command.Process.Pid), "exe"))
		t.Fatalf("processExists() matched a non-project executable: child=%q pid=%d", processExecutable, command.Process.Pid)
	}
}

func TestIsProjectExecutableUsesExactApplicationName(t *testing.T) {
	for _, test := range []struct {
		name string
		want bool
	}{
		{"casman", true},
		{"casman-cli", false},
		{"pidfile.test", false},
		{"other", false},
	} {
		if got := isProjectExecutable(test.name); got != test.want {
			t.Errorf("isProjectExecutable(%q) = %t, want %t", test.name, got, test.want)
		}
	}
}
