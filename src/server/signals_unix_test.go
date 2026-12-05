//go:build !windows

package server

import (
	"os"
	"syscall"
	"testing"
)

func TestRuntimeSignalActions(t *testing.T) {
	server := &Server{}
	shutdown := false
	stop := func() { shutdown = true }

	server.handleRuntimeSignal(syscall.SIGHUP, stop)
	if shutdown {
		t.Fatal("SIGHUP should be ignored")
	}
	server.handleRuntimeSignal(syscall.SIGUSR2, stop)
	if shutdown {
		t.Fatal("SIGUSR2 should not stop the server")
	}
	server.handleRuntimeSignal(syscall.SIGQUIT, stop)
	if !shutdown {
		t.Fatal("SIGQUIT should trigger graceful shutdown")
	}

	shutdown = false
	server.handleRuntimeSignal(os.Signal(syscall.Signal(37)), stop)
	if !shutdown {
		t.Fatal("Linux stop signal should trigger graceful shutdown")
	}
}
