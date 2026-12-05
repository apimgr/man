//go:build !windows

package banner

import (
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"golang.org/x/term"
)

var cachedWidth atomic.Int64

func init() {
	refreshWidth()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	go func() {
		for range ch {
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
