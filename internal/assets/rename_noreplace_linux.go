//go:build linux

package assets

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func renameNoReplace(oldPath, newPath string) error {
	err := unix.Renameat2(unix.AT_FDCWD, oldPath, unix.AT_FDCWD, newPath, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) {
		return fmt.Errorf("atomic no-replace rename is not supported on this linux kernel: %w", err)
	}
	return err
}

func isAlreadyExists(err error) bool {
	return errors.Is(err, unix.EEXIST)
}
