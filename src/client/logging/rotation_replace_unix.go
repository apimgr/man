//go:build !windows

package logging

import "os"

func replaceRotationMarker(source, destination string) error {
	return os.Rename(source, destination)
}
