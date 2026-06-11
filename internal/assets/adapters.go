package assets

import (
	"context"
	"errors"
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
	target := nonConflictingTrashPath(root, filepath.Base(path))
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.Rename(path, target); err != nil {
		return "", err
	}
	return target, nil
}

func nonConflictingTrashPath(root, name string) string {
	target := filepath.Join(root, name)
	if _, err := os.Stat(target); os.IsNotExist(err) {
		return target
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		target = filepath.Join(root, base+" "+strconv.Itoa(i)+ext)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			return target
		}
	}
}
