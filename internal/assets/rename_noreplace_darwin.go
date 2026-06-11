//go:build darwin

package assets

import (
	"errors"

	"golang.org/x/sys/unix"
)

func renameNoReplace(oldPath, newPath string) error {
	return unix.RenameatxNp(unix.AT_FDCWD, oldPath, unix.AT_FDCWD, newPath, unix.RENAME_EXCL)
}

func isAlreadyExists(err error) bool {
	return errors.Is(err, unix.EEXIST)
}
