//go:build windows

package banner

import (
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

var cachedWidth atomic.Int64

func init() {
	refreshWidth()
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			refreshWidth()
		}
	}()
}

func refreshWidth() {
	if width, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && width > 0 {
		cachedWidth.Store(int64(width))
	}
}

func currentWidth() int {
	refreshWidth()
	return int(cachedWidth.Load())
}
