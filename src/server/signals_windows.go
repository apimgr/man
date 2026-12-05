//go:build windows

package server

import "context"

func (s *Server) watchRuntimeSignals(context.Context, context.CancelFunc) func() {
	return func() {}
}
