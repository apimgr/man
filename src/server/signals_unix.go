//go:build !windows

package server

import (
	"context"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
)

func (s *Server) watchRuntimeSignals(ctx context.Context, shutdown context.CancelFunc) func() {
	signals := []os.Signal{syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2}
	if runtime.GOOS == "linux" {
		signals = append(signals, syscall.Signal(37))
	}
	received := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(received, signals...)
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case receivedSignal := <-received:
				s.handleRuntimeSignal(receivedSignal, shutdown)
			}
		}
	}()
	return func() {
		signal.Stop(received)
		<-done
	}
}

func (s *Server) handleRuntimeSignal(received os.Signal, shutdown context.CancelFunc) {
	switch received {
	case syscall.SIGHUP:
		return
	case syscall.SIGUSR1:
		if s.logManager == nil {
			log.Printf("WARNING: received SIGUSR1 without a managed logger")
			return
		}
		if err := s.logManager.Reopen(); err != nil {
			log.Printf("WARNING: could not reopen logs: %v", err)
			return
		}
		log.Println("Received SIGUSR1, logs reopened")
	case syscall.SIGUSR2:
		log.Println("Received SIGUSR2, dumping status")
		s.dumpStatus()
	default:
		log.Printf("Received %v, starting graceful shutdown", received)
		shutdown()
	}
}
