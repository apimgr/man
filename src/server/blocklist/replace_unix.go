//go:build !windows

package blocklist

import "os"

func replaceBlocklistFile(source, destination string) error {
	return os.Rename(source, destination)
}
