//go:build windows

package service

func pathOwnedByUID(string, int) (bool, error) {
	return false, nil
}
