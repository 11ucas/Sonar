package trash

import (
	"crypto/rand"
	"strings"
	"time"
)

const (
	windowsRecycleBinIDLength    = 6
	windowsFastTrashMaxAttempts  = 16
	windowsRecycleBinIDAlphabet  = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	windowsRecycleBinIDAlphaSize = 256 - 256%len(windowsRecycleBinIDAlphabet)
)

type windowsFastTrashFallbackReason string

const (
	fastTrashOK                            windowsFastTrashFallbackReason = ""
	fastTrashFallbackInvalidPath           windowsFastTrashFallbackReason = "invalid_path"
	fastTrashFallbackNotDirectory          windowsFastTrashFallbackReason = "not_directory"
	fastTrashFallbackReparsePoint          windowsFastTrashFallbackReason = "reparse_point"
	fastTrashFallbackNotNTFS               windowsFastTrashFallbackReason = "not_ntfs"
	fastTrashFallbackCrossVolume           windowsFastTrashFallbackReason = "cross_volume"
	fastTrashFallbackUnsafePath            windowsFastTrashFallbackReason = "unsafe_path"
	fastTrashFallbackDisabled              windowsFastTrashFallbackReason = "recycle_bin_disabled"
	fastTrashFallbackInvalidSID            windowsFastTrashFallbackReason = "invalid_sid"
	fastTrashFallbackRecycleBinUnavailable windowsFastTrashFallbackReason = "recycle_bin_unavailable"
	fastTrashFallbackNameConflict          windowsFastTrashFallbackReason = "name_conflict"
)

type windowsFastTrashInput struct {
	SourcePath       string
	VolumeRoot       string
	FileSystem       string
	SourceVolumeID   uint32
	RecycleVolumeID  uint32
	RecycleDisabled  bool
	SID              string
	RecycleDirExists bool
	IsDir            bool
	IsReparsePoint   bool
	NextID           func() string
	NameExists       func(string) bool
}

type windowsFastTrashPlan struct {
	SourcePath string
	RecycleDir string
	InfoPath   string
	DataPath   string
	DeletedAt  time.Time
}

func planWindowsFastTrash(in windowsFastTrashInput, deletedAt time.Time) (windowsFastTrashPlan, windowsFastTrashFallbackReason) {
	source := normalizeWindowsOriginalPath(in.SourcePath)
	volumeRoot := normalizeWindowsVolumeRoot(in.VolumeRoot)
	if !in.IsDir {
		return windowsFastTrashPlan{}, fastTrashFallbackNotDirectory
	}
	if in.IsReparsePoint {
		return windowsFastTrashPlan{}, fastTrashFallbackReparsePoint
	}
	if !isWindowsDriveAbsolutePath(source) || volumeRoot == "" {
		return windowsFastTrashPlan{}, fastTrashFallbackInvalidPath
	}
	if strings.EqualFold(strings.TrimRight(source, `\`), strings.TrimRight(volumeRoot, `\`)) {
		return windowsFastTrashPlan{}, fastTrashFallbackUnsafePath
	}
	if !windowsPathWithinRoot(source, volumeRoot) {
		return windowsFastTrashPlan{}, fastTrashFallbackCrossVolume
	}
	recycleBinRoot := windowsRecycleBinRoot(volumeRoot)
	if strings.EqualFold(strings.TrimRight(source, `\`), recycleBinRoot) ||
		windowsPathWithinRoot(source, recycleBinRoot) {
		return windowsFastTrashPlan{}, fastTrashFallbackUnsafePath
	}
	if !strings.EqualFold(strings.TrimSpace(in.FileSystem), "NTFS") {
		return windowsFastTrashPlan{}, fastTrashFallbackNotNTFS
	}
	if in.SourceVolumeID == 0 || in.SourceVolumeID != in.RecycleVolumeID {
		return windowsFastTrashPlan{}, fastTrashFallbackCrossVolume
	}
	if in.RecycleDisabled {
		return windowsFastTrashPlan{}, fastTrashFallbackDisabled
	}
	if !validWindowsRecycleBinSID(in.SID) {
		return windowsFastTrashPlan{}, fastTrashFallbackInvalidSID
	}
	if !in.RecycleDirExists {
		return windowsFastTrashPlan{}, fastTrashFallbackRecycleBinUnavailable
	}

	nextID := in.NextID
	if nextID == nil {
		nextID = func() string {
			id, _ := newWindowsRecycleBinID()
			return id
		}
	}
	nameExists := in.NameExists
	if nameExists == nil {
		nameExists = func(string) bool { return false }
	}
	recycleDir := windowsRecycleBinSIDDir(volumeRoot, in.SID)
	extension := windowsRecycleBinExtension(source)
	for range windowsFastTrashMaxAttempts {
		id := nextID()
		if !validWindowsRecycleBinID(id) {
			continue
		}
		suffix := id + extension
		infoPath := recycleDir + `\$I` + suffix
		dataPath := recycleDir + `\$R` + suffix
		if nameExists(infoPath) || nameExists(dataPath) {
			continue
		}
		if deletedAt.IsZero() {
			deletedAt = time.Now()
		}
		return windowsFastTrashPlan{
			SourcePath: source,
			RecycleDir: recycleDir,
			InfoPath:   infoPath,
			DataPath:   dataPath,
			DeletedAt:  deletedAt.UTC(),
		}, fastTrashOK
	}
	return windowsFastTrashPlan{}, fastTrashFallbackNameConflict
}

func normalizeWindowsVolumeRoot(root string) string {
	root = normalizeWindowsOriginalPath(root)
	if len(root) == 2 && root[1] == ':' {
		c := root[0]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			root += `\`
		}
	}
	if !isWindowsDriveAbsolutePath(root) {
		return ""
	}
	if !strings.HasSuffix(root, `\`) {
		root += `\`
	}
	return root
}

func windowsRecycleBinRoot(volumeRoot string) string {
	return strings.TrimRight(volumeRoot, `\/`) + `\$Recycle.Bin`
}

func windowsRecycleBinSIDDir(volumeRoot, sid string) string {
	return windowsRecycleBinRoot(volumeRoot) + `\` + sid
}

func windowsRecycleBinExtension(p string) string {
	base := windowsBaseName(p)
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	return base[dot:]
}

func isWindowsDriveAbsolutePath(p string) bool {
	if len(p) < 3 || p[1] != ':' || p[2] != '\\' {
		return false
	}
	c := p[0]
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func windowsPathWithinRoot(p, root string) bool {
	root = strings.TrimRight(root, `\`)
	if root == "" || len(p) <= len(root) {
		return false
	}
	if !strings.EqualFold(p[:len(root)], root) {
		return false
	}
	return p[len(root)] == '\\'
}

func validWindowsRecycleBinSID(sid string) bool {
	parts := strings.Split(sid, "-")
	if len(parts) < 4 || parts[0] != "S" || parts[1] != "1" {
		return false
	}
	for _, part := range parts[2:] {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func validWindowsRecycleBinID(id string) bool {
	if len(id) != windowsRecycleBinIDLength {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

func newWindowsRecycleBinID() (string, error) {
	var out [windowsRecycleBinIDLength]byte
	var buf [windowsRecycleBinIDLength]byte
	for i := 0; i < len(out); {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= windowsRecycleBinIDAlphaSize {
				continue
			}
			out[i] = windowsRecycleBinIDAlphabet[int(b)%len(windowsRecycleBinIDAlphabet)]
			i++
			if i == len(out) {
				break
			}
		}
	}
	return string(out[:]), nil
}
