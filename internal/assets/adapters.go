package assets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type TrashAdapter interface {
	Trash(ctx context.Context, path string) (string, error)
}

type InternalTrashAdapter struct {
	DataDir string
}

func (a InternalTrashAdapter) Trash(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(a.DataDir) == "" || !filepath.IsAbs(a.DataDir) {
		return "", errors.New("trash data dir must be absolute")
	}
	root := filepath.Join(a.DataDir, ".trash", "assets")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	for i := 1; i <= 1000; i++ {
		target := trashCandidatePath(root, filepath.Base(path), i)
		if _, err := os.Stat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := renameNoReplace(path, target); err != nil {
			if isAlreadyExists(err) {
				continue
			}
			return "", err
		}
		return target, nil
	}
	return "", fmt.Errorf("allocate trash path for %q: too many conflicts", filepath.Base(path))
}

func trashCandidatePath(root, name string, index int) string {
	if index <= 1 {
		return filepath.Join(root, name)
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return filepath.Join(root, base+" "+strconv.Itoa(index)+ext)
}
