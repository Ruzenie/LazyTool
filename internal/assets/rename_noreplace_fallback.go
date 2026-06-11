//go:build !darwin && !linux && !windows

package assets

import "errors"

func renameNoReplace(oldPath, newPath string) error {
	return errors.New("no-replace rename is not supported on this platform")
}

func isAlreadyExists(err error) bool {
	return false
}
