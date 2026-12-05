//go:build linux

package store

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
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
	var stat unix.Statfs_t
	if err := unix.Statfs(directory, &stat); err != nil {
		return err
	}
	switch uint64(stat.Type) {
	case 0x6969, 0xFF534D42, 0xFE534D42, 0x65735546, 0x01021997, 0x73757245, 0x5346414F, 0x00c36400, 0x6B414CD:
		return fmt.Errorf("filesystem type 0x%x is networked or FUSE-backed", uint64(stat.Type))
	default:
		return nil
	}
}
