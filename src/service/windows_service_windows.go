//go:build windows

package service

import (
	"context"
	"errors"

	"golang.org/x/sys/windows/svc"
)

// IsWindowsService reports whether SCM launched the current process.
func IsWindowsService() (bool, error) {
	return svc.IsWindowsService()
}

// RunWindowsService runs the supplied server lifecycle under the Windows SCM.
func RunWindowsService(name string, run func(context.Context, chan struct{}) error) error {
	if name == "" || run == nil {
		return errors.New("Windows service name and runner are required")
	}
	return svc.Run(name, &windowsService{run: run})
}

type windowsService struct {
	run func(context.Context, chan struct{}) error
}

func (s *windowsService) Execute(_ []string, requests <-chan svc.ChangeRequest, statuses chan<- svc.Status) (bool, uint32) {
	state := svc.Status{State: svc.StartPending, WaitHint: 10_000, CheckPoint: 1}
	statuses <- state
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.run(ctx, ready)
	}()
	for {
		select {
		case <-ready:
			state = svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
			statuses <- state
			return s.serve(requests, statuses, state, cancel, done)
		case err := <-done:
			if err != nil {
				return false, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Stop, svc.Shutdown:
				state = svc.Status{State: svc.StopPending, WaitHint: 10_000, CheckPoint: 1}
				statuses <- state
				cancel()
				if err := <-done; err != nil {
					return false, 1
				}
				return false, 0
			case svc.Interrogate:
				statuses <- state
			}
		}
	}
}

func (s *windowsService) serve(requests <-chan svc.ChangeRequest, statuses chan<- svc.Status, state svc.Status, cancel context.CancelFunc, done <-chan error) (bool, uint32) {
	for {
		select {
		case request := <-requests:
			switch request.Cmd {
			case svc.Stop, svc.Shutdown:
				statuses <- svc.Status{State: svc.StopPending, WaitHint: 10_000, CheckPoint: 1}
				cancel()
				if err := <-done; err != nil {
					return false, 1
				}
				return false, 0
			case svc.Interrogate:
				statuses <- state
			}
		case err := <-done:
			if err != nil {
				return false, 1
			}
			return false, 0
		}
	}
}
