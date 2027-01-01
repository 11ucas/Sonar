//go:build windows

package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	windowsRecycleBinPolicyKey = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	windowsRecycleBinKey       = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket`
)

// NewTrashFunc wraps the shell trash fallback with the same-volume NTFS
// directory fast path. Any ineligible or failed fast-path attempt falls back
// to the caller-provided IFileOperation-based implementation.
func NewTrashFunc(fallback func(string) (string, error)) func(string) (string, error) {
	return func(path string) (string, error) {
		if trashed, ok := fastTrashWindowsDirectory(path); ok {
			return trashed, nil
		}
		if fallback == nil {
			return "", fmt.Errorf("trash: cannot recycle %q: shell fallback is unavailable", path)
		}
		return fallback(path)
	}
}

type windowsPathInfo struct {
	fileSystem string
	volumeID   uint32
	isDir      bool
	isReparse  bool
}

func fastTrashWindowsDirectory(path string) (string, bool) {
	if strings.TrimSpace(path) == "" {
		return "", false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	originalPath := normalizeWindowsOriginalPath(filepath.Clean(abs))
	if !isWindowsDriveAbsolutePath(originalPath) {
		return "", false
	}
	fi, err := os.Lstat(originalPath)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	sourceInfo, err := inspectWindowsPath(originalPath)
	if err != nil || !sourceInfo.isDir || sourceInfo.isReparse {
		return "", false
	}
	volumeRoot, ok := windowsVolumeRootForPath(originalPath)
	if !ok {
		return "", false
	}
	disabled, ok := windowsRecycleBinDisabled(volumeRoot)
	if !ok || disabled {
		return "", false
	}
	sid := currentWindowsUserSID()
	if !validWindowsRecycleBinSID(sid) {
		return "", false
	}
	recycleDir := windowsRecycleBinSIDDir(volumeRoot, sid)
	recycleInfo, err := inspectWindowsPath(recycleDir)
	if err != nil || !recycleInfo.isDir || recycleInfo.isReparse {
		return "", false
	}
	plan, reason := planWindowsFastTrash(windowsFastTrashInput{
		SourcePath:       originalPath,
		VolumeRoot:       volumeRoot,
		FileSystem:       sourceInfo.fileSystem,
		SourceVolumeID:   sourceInfo.volumeID,
		RecycleVolumeID:  recycleInfo.volumeID,
		RecycleDisabled:  disabled,
		SID:              sid,
		RecycleDirExists: true,
		IsDir:            sourceInfo.isDir,
		IsReparsePoint:   sourceInfo.isReparse,
		NextID: func() string {
			id, _ := newWindowsRecycleBinID()
			return id
		},
		NameExists: windowsFastTrashNameTaken,
	}, time.Now())
	if reason != fastTrashOK {
		return "", false
	}

	payload := FormatRecycleBinI(plan.SourcePath, 0, plan.DeletedAt)
	infoFile, err := os.OpenFile(plan.InfoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", false
	}
	_, writeErr := infoFile.Write(payload)
	closeErr := infoFile.Close()
	if writeErr != nil || closeErr != nil {
		removeWindowsRecycleInfoFile(plan.InfoPath)
		return "", false
	}
	_ = setWindowsRecycleInfoAttributes(plan.InfoPath)
	if err := moveWindowsRecycleBinDirectory(plan.SourcePath, plan.DataPath); err != nil {
		removeWindowsRecycleInfoFile(plan.InfoPath)
		return "", false
	}
	return plan.DataPath, true
}

func inspectWindowsPath(path string) (windowsPathInfo, error) {
	p, err := windows.UTF16PtrFromString(windowsPathForAPI(path))
	if err != nil {
		return windowsPathInfo{}, err
	}
	h, err := windows.CreateFile(
		p,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return windowsPathInfo{}, err
	}
	defer windows.CloseHandle(h)

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return windowsPathInfo{}, err
	}
	fsName, err := windowsFileSystemNameForHandle(h)
	if err != nil {
		return windowsPathInfo{}, err
	}
	return windowsPathInfo{
		fileSystem: fsName,
		volumeID:   info.VolumeSerialNumber,
		isDir:      info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0,
		isReparse:  info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0,
	}, nil
}

func windowsFileSystemNameForHandle(h windows.Handle) (string, error) {
	var volumeName [windows.MAX_PATH + 1]uint16
	var fsName [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformationByHandle(
		h,
		&volumeName[0],
		uint32(len(volumeName)),
		nil,
		nil,
		nil,
		&fsName[0],
		uint32(len(fsName)),
	); err != nil {
		return "", err
	}
	return windows.UTF16ToString(fsName[:]), nil
}

func windowsVolumeRootForPath(path string) (string, bool) {
	p, err := windows.UTF16PtrFromString(windowsPathForAPI(path))
	if err != nil {
		return "", false
	}
	buf := make([]uint16, 32768)
	if err := windows.GetVolumePathName(p, &buf[0], uint32(len(buf))); err != nil {
		return "", false
	}
	root := normalizeWindowsVolumeRoot(windows.UTF16ToString(buf))
	return root, root != ""
}

func windowsPathForAPI(path string) string {
	if strings.HasPrefix(path, `\\?\`) || len(path) < 248 {
		return path
	}
	if strings.HasPrefix(path, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(path, `\\`)
	}
	return `\\?\` + path
}

func windowsFastTrashNameTaken(path string) bool {
	_, err := os.Lstat(path)
	if err == nil {
		return true
	}
	return !errors.Is(err, os.ErrNotExist)
}

func setWindowsRecycleInfoAttributes(path string) error {
	p, err := windows.UTF16PtrFromString(windowsPathForAPI(path))
	if err != nil {
		return err
	}
	return windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM)
}

func removeWindowsRecycleInfoFile(path string) {
	if p, err := windows.UTF16PtrFromString(windowsPathForAPI(path)); err == nil {
		_ = windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL)
	}
	_ = os.Remove(path)
}

func moveWindowsRecycleBinDirectory(src, dst string) error {
	from, err := windows.UTF16PtrFromString(windowsPathForAPI(src))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(windowsPathForAPI(dst))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, 0)
}

func windowsRecycleBinDisabled(volumeRoot string) (bool, bool) {
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		value, present, ok := registryDWORD(hive, windowsRecycleBinPolicyKey, "NoRecycleFiles")
		if !ok {
			return false, false
		}
		if present && value != 0 {
			return true, true
		}
	}
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		value, present, ok := registryDWORD(hive, windowsRecycleBinKey, "NukeOnDelete")
		if !ok {
			return false, false
		}
		if present && value != 0 {
			return true, true
		}
	}

	volumeID, err := windowsVolumeGUID(volumeRoot)
	if err != nil {
		return false, false
	}
	volumeKey := windowsRecycleBinKey + `\Volume\` + volumeID
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		value, present, ok := registryDWORD(hive, volumeKey, "NukeOnDelete")
		if !ok {
			return false, false
		}
		if present && value != 0 {
			return true, true
		}
		value, present, ok = registryDWORD(hive, volumeKey, "MaxCapacity")
		if !ok {
			return false, false
		}
		if present && value == 0 {
			return true, true
		}
	}
	return false, true
}

func windowsVolumeGUID(volumeRoot string) (string, error) {
	p, err := windows.UTF16PtrFromString(windowsPathForAPI(volumeRoot))
	if err != nil {
		return "", err
	}
	var buf [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(p, &buf[0], uint32(len(buf))); err != nil {
		return "", err
	}
	volumeName := windows.UTF16ToString(buf[:])
	if !strings.HasPrefix(volumeName, `\\?\Volume`) || !strings.HasSuffix(volumeName, `}\`) {
		return "", fmt.Errorf("trash: unsupported volume name %q", volumeName)
	}
	return strings.TrimSuffix(strings.TrimPrefix(volumeName, `\\?\Volume`), `\`), nil
}

func registryDWORD(hive registry.Key, keyPath, valueName string) (uint64, bool, bool) {
	key, err := registry.OpenKey(hive, keyPath, registry.QUERY_VALUE)
	if err != nil {
		if registryValueMissing(err) {
			return 0, false, true
		}
		return 0, false, false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(valueName)
	if err != nil {
		if registryValueMissing(err) {
			return 0, false, true
		}
		return 0, false, false
	}
	return value, true, true
}

func registryValueMissing(err error) bool {
	return errors.Is(err, registry.ErrNotExist) ||
		errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}
