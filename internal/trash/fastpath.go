package trash

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	recycleIDLength      = 6
	recycleIDAlphabet    = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	fastPathNameAttempts = 32
)

var errTrashFallbackNil = errors.New("trash: fallback function is nil")

// fastPathDeps contains the Windows-specific operations used by the folder-level
// recycle bin fast path. They are injectable so fallback behavior can be tested
// on every platform.
type fastPathDeps struct {
	volumeRoot     func(path string) (string, bool)
	isNTFS         func(volumeRoot string) bool
	noRecycleFiles func() bool
	userSID        func() string
	moveFile       func(src, dst string) error
	writeInfo      func(path string, data []byte) error
	randID         func() string
	exists         func(path string) bool
	now            func() time.Time
}

// trashItemFastPath moves a folder or file directly into the per-user Windows
// Recycle Bin on the same NTFS volume, writing a v2 $I metadata sidecar and
// moving the data to the companion $R path. Any uncertainty or failure returns
// an error so the caller can fall back to the existing shell trash path.
func trashItemFastPath(path string, deps fastPathDeps) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("trash: empty path")
	}
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") {
		return "", errors.New("trash: UNC paths are not eligible for fast path")
	}
	if deps.noRecycleFiles == nil || deps.noRecycleFiles() {
		return "", errors.New("trash: recycle bin disabled or unavailable")
	}
	if deps.volumeRoot == nil {
		return "", errors.New("trash: volume detection unavailable")
	}
	root, ok := deps.volumeRoot(path)
	if !ok || strings.TrimSpace(root) == "" {
		return "", errors.New("trash: path is not on a supported local volume")
	}
	if deps.isNTFS == nil || !deps.isNTFS(root) {
		return "", errors.New("trash: volume is not NTFS")
	}
	if deps.userSID == nil {
		return "", errors.New("trash: user SID unavailable")
	}
	sid := strings.TrimSpace(deps.userSID())
	if sid == "" || !strings.HasPrefix(sid, "S-") || strings.ContainsAny(sid, `/\`) || strings.Contains(sid, "..") {
		return "", errors.New("trash: invalid user SID")
	}
	sidDir := filepath.Join(root, "$Recycle.Bin", sid)
	if fi, err := os.Stat(sidDir); err != nil || !fi.IsDir() {
		return "", errors.New("trash: per-user recycle bin directory not found")
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if cleanPath := filepath.Clean(path); cleanPath == filepath.Clean(root) {
		return "", errors.New("trash: refusing to trash volume root")
	}
	var size int64
	if !fi.IsDir() {
		size = fi.Size()
	}
	if deps.randID == nil || deps.exists == nil || deps.writeInfo == nil || deps.moveFile == nil || deps.now == nil {
		return "", errors.New("trash: incomplete fast path dependencies")
	}
	for attempt := 0; attempt < fastPathNameAttempts; attempt++ {
		id := deps.randID()
		if !validRecycleID(id) {
			return "", errors.New("trash: invalid recycle bin id")
		}
		dataPath := filepath.Join(sidDir, "$R"+id)
		infoPath := filepath.Join(sidDir, "$I"+id)
		if deps.exists(dataPath) || deps.exists(infoPath) {
			continue
		}
		payload := FormatRecycleBinI(path, size, deps.now())
		if err := deps.writeInfo(infoPath, payload); err != nil {
			_ = os.Remove(infoPath)
			return "", err
		}
		if err := deps.moveFile(path, dataPath); err != nil {
			_ = os.Remove(infoPath)
			return "", err
		}
		return dataPath, nil
	}
	return "", errors.New("trash: could not allocate a unique recycle bin name")
}

func validRecycleID(id string) bool {
	if len(id) != recycleIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return false
		}
	}
	return true
}

func randomRecycleID() string {
	var raw [recycleIDLength]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	out := make([]byte, recycleIDLength)
	for i, b := range raw {
		out[i] = recycleIDAlphabet[int(b)%len(recycleIDAlphabet)]
	}
	return string(out)
}
