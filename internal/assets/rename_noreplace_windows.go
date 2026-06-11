//go:build windows

package assets

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func renameNoReplace(oldPath, newPath string) error {
	from, err := windows.UTF16PtrFromString(oldPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newPath)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH)
}

func isAlreadyExists(err error) bool {
	return errors.Is(err, os.ErrExist) || errors.Is(err, windows.ERROR_ALREADY_EXISTS)
}
