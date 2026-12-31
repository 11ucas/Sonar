//go:build windows

package local

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/windows"
)

const (
	findExInfoBasic       = 1
	findExSearchNameMatch = 0
	findFirstExLargeFetch = 0x00000002
)

// win32FindData matches WIN32_FIND_DATAW. The public x/sys/windows type has
// one fewer WCHAR in each name field, so use the exact kernel32 layout.
type win32FindData struct {
	FileAttributes    uint32
	CreationTime      windows.Filetime
	LastAccessTime    windows.Filetime
	LastWriteTime     windows.Filetime
	FileSizeHigh      uint32
	FileSizeLow       uint32
	Reserved0         uint32
	Reserved1         uint32
	FileName          [windows.MAX_PATH]uint16
	AlternateFileName [14]uint16
}

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstFileExW = kernel32.NewProc("FindFirstFileExW")
	procFindNextFileW    = kernel32.NewProc("FindNextFileW")
)

func findFirstFileExW(pattern string, data *win32FindData) (windows.Handle, error) {
	patternPtr, err := windows.UTF16PtrFromString(pattern)
	if err != nil {
		return windows.InvalidHandle, err
	}
	result, _, callErr := syscall.SyscallN(
		procFindFirstFileExW.Addr(),
		uintptr(unsafe.Pointer(patternPtr)),
		findExInfoBasic,
		uintptr(unsafe.Pointer(data)),
		findExSearchNameMatch,
		0,
		findFirstExLargeFetch,
	)
	runtime.KeepAlive(patternPtr)
	runtime.KeepAlive(data)
	handle := windows.Handle(result)
	if handle == windows.InvalidHandle {
		if callErr == 0 {
			return windows.InvalidHandle, errors.New("FindFirstFileExW failed")
		}
		return windows.InvalidHandle, callErr
	}
	return handle, nil
}

func findNextFileW(handle windows.Handle, data *win32FindData) error {
	result, _, callErr := syscall.SyscallN(
		procFindNextFileW.Addr(),
		uintptr(handle),
		uintptr(unsafe.Pointer(data)),
	)
	runtime.KeepAlive(data)
	if result == 0 {
		if callErr == 0 {
			return errors.New("FindNextFileW failed")
		}
		return callErr
	}
	return nil
}

// listDirFast enumerates a Windows directory with FindFirstFileExW in basic
// info + large-fetch mode, constructing Entries directly from WIN32_FIND_DATAW.
// Reparse points and legacy iCloud stubs fall back to the generic path so
// symlink and logical-name semantics stay identical.
func (p *Provider) listDirFast(ctx context.Context, clean string) ([]provider.Entry, bool) {
	pattern := filepath.Join(clean, "*")
	var data win32FindData
	handle, err := findFirstFileExW(pattern, &data)
	if err != nil {
		return nil, false
	}
	defer windows.FindClose(handle)

	// Keep only the compact metadata needed to sort and build the final entries.
	// Sorting before building provider.Entry values avoids moving large entries
	// and avoids wasted allocation when a later item triggers the fallback.
	raw := make([]winBulkItem, 0, 128)
	for {
		if err := ctx.Err(); err != nil {
			return nil, false
		}
		item := parseWinBulkItem(
			data.FileAttributes,
			data.FileName[:],
			data.FileSizeHigh,
			data.FileSizeLow,
			data.LastWriteTime.Nanoseconds(),
		)
		if item.Name != "" && item.Name != "." && item.Name != ".." {
			if item.Attributes&winAttrReparsePoint != 0 || icloud.IsPlaceholderName(item.Name) {
				return nil, false
			}
			raw = append(raw, item)
		}

		if err := findNextFileW(handle, &data); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return nil, false
		}
	}

	sortWinBulkItems(raw)
	entries := make([]provider.Entry, 0, len(raw))
	for i := range raw {
		entry, ok := winBulkEntry(clean, raw[i])
		if !ok {
			return nil, false
		}
		entries = append(entries, entry)
	}

	beforeICloud := len(entries)
	entries = p.appendICloudAppContainers(clean, entries)
	if len(entries) > beforeICloud {
		// Match the fallback pipeline: sorted directory entries followed by
		// appended app containers, then the shared stable sort.
		sortEntriesByDirAndName(entries)
	}
	return entries, true
}
