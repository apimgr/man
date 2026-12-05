//go:build windows

package main

import "github.com/casapps/casman/src/updater"

func restartUpdatedClient() error {
	return updater.RestartSelf()
}
