//go:build !windows

package main

import "os"

func replaceClientConfig(source, destination string) error {
	return os.Rename(source, destination)
}
