//go:build windows

package trash

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// TrashItemWithFallback tries the folder-level NTFS recycle bin fast path and
// falls back to fallback on any error or unsupported condition.
func TrashItemWithFallback(path string, fallback func(string) (string, error)) (string, error) {
	if dst, err := trashItemFastPath(path, windowsFastPathDeps()); err == nil {
		return dst, nil
	}
	if fallback == nil {
		return "", errTrashFallbackNil
	}
	return fallback(path)
}

func windowsFastPathDeps() fastPathDeps {
	return fastPathDeps{
		volumeRoot:     windowsLocalVolumeRoot,
		isNTFS:         windowsVolumeIsNTFS,
		noRecycleFiles: windowsNoRecycleFiles,
		userSID:        currentWindowsUserSID,
		moveFile:       windowsMoveFileEx,
		writeInfo:      writeRecycleInfoFile,
		randID:         randomRecycleID,
		exists: func(p string) bool {
			_, err := os.Lstat(p)
			return err == nil
		},
		now: time.Now,
	}
}

func windowsLocalVolumeRoot(path string) (string, bool) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return "", false
	}
	if strings.HasPrefix(clean, `\\`) || strings.HasPrefix(clean, "//") {
		return "", false
	}
	vol := filepath.VolumeName(clean)
	if len(vol) != 2 || vol[1] != ':' {
		return "", false
	}
	c := vol[0]
	if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
		return "", false
	}
	root := strings.ToUpper(vol) + `\`
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", false
	}
	driveType := windows.GetDriveType(rootPtr)
	if driveType == windows.DRIVE_REMOTE || driveType == windows.DRIVE_UNKNOWN || driveType == windows.DRIVE_NO_ROOT_DIR || driveType == windows.DRIVE_CDROM {
		return "", false
	}
	return root, true
}

func windowsVolumeIsNTFS(root string) bool {
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return false
	}
	var fsName [64]uint16
	if err := windows.GetVolumeInformation(rootPtr, nil, 0, nil, nil, nil, &fsName[0], uint32(len(fsName))); err != nil {
		return false
	}
	return strings.EqualFold(windows.UTF16ToString(fsName[:]), "NTFS")
}

func windowsNoRecycleFiles() bool {
	const keyPath = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		value, _, err := key.GetIntegerValue("NoRecycleFiles")
		_ = key.Close()
		if err == nil && value != 0 {
			return true
		}
	}
	return false
}

func windowsMoveFileEx(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, 0)
}

func writeRecycleInfoFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}
