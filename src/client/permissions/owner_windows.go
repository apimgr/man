//go:build windows

package permissions

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func VerifyOwner(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}
	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if owner == nil || tokenUser == nil || tokenUser.User.Sid == nil || !owner.Equals(tokenUser.User.Sid) {
		return errors.New("not owned by the current Windows user")
	}
	return nil
}
