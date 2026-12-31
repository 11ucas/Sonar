package local

import (
	"context"
	"os"

	"golang.org/x/sys/unix"
)

// cloneTree clones an entire directory/file tree with APFS copy-on-write.
// Returns false on any error so the caller can fall back to the portable copy.
func cloneTree(src, dst string) bool {
	if err := unix.Clonefile(src, dst, 0); err != nil {
		return false
	}
	return true
}

// platformCopyFile tries an APFS clone for a single regular file. Clonefile
// preserves data, permissions, timestamps and extended attributes (including
// Finder tags and FinderInfo).
func platformCopyFile(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) (bool, bool, error) {
	if err := unix.Clonefile(src, dst, 0); err != nil {
		return false, false, nil
	}
	st.add(info.Size())
	if err := ctx.Err(); err != nil {
		_ = os.Remove(dst)
		return false, false, err
	}
	return true, true, nil
}
