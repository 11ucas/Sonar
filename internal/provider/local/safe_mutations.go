package local

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/11ucas/sonar/internal/provider"
)

// CreateFile publishes a complete file with an exclusive rename in the target directory.
func (p *Provider) CreateFile(ctx context.Context, path string, source io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return provider.ErrConflict
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".sonar-transfer-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, copyErr := io.Copy(tmp, source)
	if err := errors.Join(copyErr, tmp.Close(), ctx.Err()); err != nil {
		return err
	}
	return p.RenameNoReplace(ctx, tmp.Name(), path)
}

func (p *Provider) RenameNoReplace(ctx context.Context, oldPath, newPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := renameExclusive(oldPath, newPath); errors.Is(err, os.ErrExist) {
		return provider.ErrConflict
	} else {
		return err
	}
}

func (p *Provider) RemoveSingle(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Remove(path)
}

func (p *Provider) MkdirSingle(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0o755); errors.Is(err, os.ErrExist) {
		return provider.ErrConflict
	} else {
		return err
	}
}
