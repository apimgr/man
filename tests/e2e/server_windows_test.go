//go:build e2e && windows

package e2e

import "testing"

func pauseE2EServer(t *testing.T) func() {
	t.Skip("offline service-worker E2E requires process suspension")
	return func() {}
}
