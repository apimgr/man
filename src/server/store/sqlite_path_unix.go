//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func validateSQLiteFilesystem(path string) error {
	directory := filepath.Dir(path)
	for {
		if _, err := os.Stat(directory); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return fmt.Errorf("no existing parent directory")
		}
		directory = parent
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(directory, &stat); err != nil {
		return err
	}
	typeName := make([]byte, 0, len(stat.Fstypename))
	for _, value := range stat.Fstypename {
		if value == 0 {
			break
		}
		typeName = append(typeName, byte(value))
	}
	fstype := strings.TrimRight(string(typeName), "\x00")
	switch strings.ToLower(fstype) {
	case "nfs", "nfs4", "smbfs", "cifs", "webdav", "fuse", "fusefs", "osxfuse", "macfuse":
		return fmt.Errorf("filesystem type %q is networked or FUSE-backed", fstype)
	default:
		return nil
	}
}
