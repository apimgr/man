//go:build windows

package store

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func validateSQLiteFilesystem(path string) error {
	if filepath.IsAbs(path) && len(path) >= 2 && path[0] == '\\' && path[1] == '\\' {
		return fmt.Errorf("UNC database paths are remote filesystems")
	}
	volume := filepath.VolumeName(path)
	if volume == "" {
		return nil
	}
	root, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return err
	}
	if windows.GetDriveType(root) == windows.DRIVE_REMOTE {
		return fmt.Errorf("database drive %q is a remote filesystem", volume)
	}
	return nil
}
