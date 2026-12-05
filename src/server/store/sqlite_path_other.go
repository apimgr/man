//go:build !linux && !windows && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package store

import "errors"

func validateSQLiteFilesystem(string) error {
	return errors.New("cannot verify local SQLite storage on this platform")
}
