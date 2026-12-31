//go:build linux

package local

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

// listDirFast enumerates a Linux directory with one readdir pass and
// directory-relative fstatat calls. It avoids os.ReadDir's per-entry
// DirEntry/FileInfo wrappers and falls back for legacy iCloud stubs or any
// syscall error.
func (p *Provider) listDirFast(ctx context.Context, clean string) ([]provider.Entry, bool) {
	f, err := os.Open(clean)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, false
	}
	for _, name := range names {
		if icloud.IsPlaceholderName(name) {
			return nil, false
		}
	}

	entries := make([]provider.Entry, 0, len(names))
	dirfd := int(f.Fd())
	nameBuf := make([]byte, 256) // NAME_MAX + NUL on Linux
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, false
		}
		full := joinEntryPath(clean, name)
		st, statErr := fstatatNofollow(dirfd, name, nameBuf)
		for statErr == unix.EINTR {
			if err := ctx.Err(); err != nil {
				return nil, false
			}
			st, statErr = fstatatNofollow(dirfd, name, nameBuf)
		}
		if statErr != nil {
			continue
		}

		isDir := st.Mode&unix.S_IFMT == unix.S_IFDIR
		mode := uint32(st.Mode & 0o777)
		size := st.Size
		modTime := time.Unix(int64(st.Mtim.Sec), int64(st.Mtim.Nsec))
		var symlink string
		if st.Mode&unix.S_IFMT == unix.S_IFLNK {
			symlink, _ = os.Readlink(full)
			if target, statErr := os.Stat(full); statErr == nil {
				isDir = target.IsDir()
				mode = uint32(target.Mode().Perm())
				size = target.Size()
				modTime = target.ModTime()
			}
		}

		ext := ""
		mimeType := "inode/directory"
		cloudState := provider.CloudNone
		if !isDir {
			ext, mimeType = extensionMime(name)
			if icloud.IsDataless(full, nil) {
				cloudState = provider.CloudOnly
			}
		}
		nativeTags, nativeKnown := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            name,
			Ext:             ext,
			IsDir:           isDir,
			Size:            size,
			Mode:            mode,
			ModTime:         modTime,
			AddedTime:       directoryAddedTime(full),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(name, "."),
			Symlink:         symlink,
			CloudState:      cloudState,
			NativeTags:      nativeTags,
			NativeTagsKnown: nativeKnown,
		})
	}

	sortEntriesMatchingOSReadDir(entries)
	beforeICloud := len(entries)
	entries = p.appendICloudAppContainers(clean, entries)
	if len(entries) > beforeICloud {
		// Match the fallback pipeline: sorted directory entries followed by
		// appended app containers, then the shared stable sort.
		sortEntriesByDirAndName(entries)
	}
	return entries, true
}
