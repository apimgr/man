//go:build !windows

package permissions

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func VerifyOwner(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot inspect owner")
	}
	if stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("owned by uid %d, current uid is %d", stat.Uid, os.Geteuid())
	}
	return nil
}
