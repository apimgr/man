//go:build !windows

package service

import (
	"fmt"
	"os"
	"syscall"
)

func pathOwnedByUID(path string, uid int) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false, fmt.Errorf("read ownership for %s: unsupported file metadata", path)
	}
	return int(stat.Uid) == uid, nil
}
