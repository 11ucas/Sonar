//go:build windows

package local

import (
	"context"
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

// win32FindDataW matches WIN32_FIND_DATAW returned by FindFirstFileExW.
type win32FindDataW struct {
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
	modKernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstFileExW = modKernel32.NewProc("FindFirstFileExW")
	procFindNextFileW    = modKernel32.NewProc("FindNextFileW")
)

// listDirFast enumerates a directory with FindFirstFileExW using
// FindExInfoBasic + FIND_FIRST_EX_LARGE_FETCH, building provider.Entry values
// directly without os.ReadDir's DirEntry wrapper and lexical sort. It returns
// ok=false to fall back to the generic os.ReadDir path for reparse points,
// legacy iCloud stubs, iCloud Drive roots, or any API error.
func (p *Provider) listDirFast(ctx context.Context, clean string) ([]provider.Entry, bool) {
	if md := p.iCloudMobileDocsDir(); md != "" && icloud.IsDriveRoot(md, clean) {
		return nil, false
	}
	pattern := joinChildPath(clean, "*")
	pathp, err := windows.UTF16PtrFromString(pattern)
	if err != nil {
		return nil, false
	}
	var data win32FindDataW
	r1, _, _ := procFindFirstFileExW.Call(
		uintptr(unsafe.Pointer(pathp)),
		uintptr(findExInfoBasic),
		uintptr(unsafe.Pointer(&data)),
		uintptr(findExSearchNameMatch),
		0,
		uintptr(findFirstExLargeFetch),
	)
	if r1 == uintptr(windows.InvalidHandle) {
		// Empty directories, missing paths, and unsupported errors all fall back
		// so os.ReadDir produces the exact error or empty result.
		return nil, false
	}
	handle := windows.Handle(r1)
	defer windows.FindClose(handle)

	var pending pendingEntries
	for {
		if err := ctx.Err(); err != nil {
			return nil, false
		}
		full, name := joinChildPathUTF16(clean, data.FileName[:])
		if name != "" && name != "." && name != ".." {
			entry, ok := winBulkPendingEntry(
				full,
				name,
				data.FileAttributes,
				winBulkSize(data.FileSizeHigh, data.FileSizeLow),
				data.LastWriteTime.Nanoseconds(),
			)
			if !ok {
				return nil, false
			}
			pending.append(entry)
		}
		more, _, callErr := procFindNextFileW.Call(uintptr(handle), uintptr(unsafe.Pointer(&data)))
		if more == 0 {
			if callErr == windows.ERROR_NO_MORE_FILES {
				break
			}
			return nil, false
		}
	}
	entries := pending.entries()
	sortEntriesByDirAndName(entries)
	return entries, true
}
