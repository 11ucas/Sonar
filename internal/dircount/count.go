package dircount

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

var ErrUnsafePath = errors.New("dircount: unsafe path")

// maxEntries caps one directory count. The extra entry distinguishes a
// complete count from a truncated one.
var maxEntries = 10001

// Result is one immediate-child directory count.
type Result struct {
	Count     int
	Truncated bool
	Complete  bool
	Err       error
}

// Scan counts the immediate children of a local directory without following
// symlinks. The result is truncated at maxEntries.
func Scan(ctx context.Context, dir string) Result {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return Result{Err: ErrUnsafePath}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return Result{Err: err}
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Result{Err: ErrUnsafePath}
	}

	f, err := os.Open(dir)
	if err != nil {
		return Result{Err: err}
	}
	defer f.Close()

	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return Result{Err: err}
		}
		names, readErr := f.Readdirnames(256)
		count += len(names)
		if count >= maxEntries {
			return Result{Count: maxEntries - 1, Truncated: true, Complete: true}
		}
		if errors.Is(readErr, io.EOF) {
			return Result{Count: count, Complete: true}
		}
		if readErr != nil {
			return Result{Err: readErr}
		}
		if len(names) == 0 {
			return Result{Count: count, Complete: true}
		}
	}
}
