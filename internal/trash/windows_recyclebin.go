package trash

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// RecycleBinEntry is the decoded metadata from a Windows $I metadata file.
type RecycleBinEntry struct {
	Version      uint64
	Size         int64
	DeletedAt    time.Time
	OriginalPath string
}

// ParseRecycleBinI decodes a Windows $I metadata file.
// Version 1 stores the UTF-16LE path at offset 24; version 2 adds a 4-byte
// length field at offset 24 and stores the path at offset 28.
func ParseRecycleBinI(data []byte) (RecycleBinEntry, error) {
	if len(data) < 24 {
		return RecycleBinEntry{}, errors.New("trash: recycle bin $I file is too short")
	}
	version := binary.LittleEndian.Uint64(data[0:8])
	size := int64(binary.LittleEndian.Uint64(data[8:16]))
	ft := binary.LittleEndian.Uint64(data[16:24])
	pathData := data[24:]
	if version >= 2 {
		if len(data) < 28 {
			return RecycleBinEntry{}, errors.New("trash: recycle bin $I v2 file is too short")
		}
		length := uint64(binary.LittleEndian.Uint32(data[24:28]))
		available := uint64((len(data) - 28) / 2)
		if length > available {
			return RecycleBinEntry{}, errors.New("trash: recycle bin $I v2 path is truncated")
		}
		pathData = data[28 : 28+int(length)*2]
	}
	original := decodeUTF16LE(pathData)
	original = normalizeWindowsOriginalPath(original)
	if strings.TrimSpace(original) == "" {
		return RecycleBinEntry{}, errors.New("trash: recycle bin $I has empty original path")
	}
	return RecycleBinEntry{
		Version:      version,
		Size:         size,
		DeletedAt:    filetimeToTime(ft),
		OriginalPath: original,
	}, nil
}

func decodeUTF16LE(data []byte) string {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		u := binary.LittleEndian.Uint16(data[i : i+2])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

func normalizeWindowsOriginalPath(p string) string {
	p = strings.TrimRight(p, "\x00")
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "\\\\?\\UNC\\") {
		return "\\\\" + strings.TrimPrefix(p, "\\\\?\\UNC\\")
	}
	p = strings.TrimPrefix(p, "\\\\?\\")
	return p
}

func filetimeToTime(ft uint64) time.Time {
	if ft == 0 {
		return time.Time{}
	}
	const filetimeEpochDiffSeconds = 11644473600
	seconds := int64(ft/10_000_000) - filetimeEpochDiffSeconds
	nanos := int64(ft%10_000_000) * 100
	if seconds < -62135596800 {
		return time.Time{}
	}
	return time.Unix(seconds, nanos).UTC()
}

func timeToFiletime(t time.Time) uint64 {
	const filetimeEpochDiffSeconds = 11644473600
	seconds := t.Unix() + filetimeEpochDiffSeconds
	if seconds < 0 {
		return 0
	}
	return uint64(seconds)*10_000_000 + uint64(t.Nanosecond()/100)
}

// RecycleBinDataPath maps a $I metadata file path to its companion $R data path.
func RecycleBinDataPath(infoPath string) string {
	base := filepath.Base(infoPath)
	if len(base) < 2 || base[0] != '$' || (base[1] != 'I' && base[1] != 'i') {
		return ""
	}
	return filepath.Join(filepath.Dir(infoPath), "$R"+base[2:])
}

func windowsBaseName(p string) string {
	trimmed := strings.TrimRight(p, "\\/")
	idx := strings.LastIndexAny(trimmed, "\\/")
	if idx < 0 {
		return trimmed
	}
	return trimmed[idx+1:]
}

// ParseRecycleBinInfoFile reads one $I file and pairs it with its $R data path.
func ParseRecycleBinInfoFile(infoPath string) (Item, error) {
	raw, err := os.ReadFile(infoPath)
	if err != nil {
		return Item{}, err
	}
	parsed, err := ParseRecycleBinI(raw)
	if err != nil {
		return Item{}, err
	}
	dataPath := RecycleBinDataPath(infoPath)
	if dataPath == "" {
		return Item{}, errors.New("trash: not a $I metadata file")
	}
	name := windowsBaseName(parsed.OriginalPath)
	if name == "" {
		name = filepath.Base(dataPath)
	}
	item := Item{
		ID:           filepath.Base(infoPath),
		Name:         name,
		TrashPath:    dataPath,
		InfoPath:     infoPath,
		OriginalPath: parsed.OriginalPath,
		DeletedAt:    parsed.DeletedAt,
		Size:         parsed.Size,
	}
	if fi, statErr := os.Lstat(dataPath); statErr != nil {
		item.Reason = ReasonMissingData
		item.Restorable = false
	} else {
		item.IsDir = fi.IsDir()
		if item.Size == 0 && !fi.IsDir() {
			item.Size = fi.Size()
		}
	}
	return item, nil
}

// WindowsBackend enumerates $I/$R pairs in $Recycle.Bin for each configured volume.
// VolumesFn/SIDFn are injected by the platform build so tests can supply fake volumes.
type WindowsBackend struct {
	Volumes      []string
	SID          string
	VolumesFn    func() []string
	SIDFn        func() string
	FallbackRoot string
}

// NewWindowsBackend creates a Windows recycle bin backend for explicit volumes/SID.
func NewWindowsBackend(volumes []string, sid string) *WindowsBackend {
	return &WindowsBackend{Volumes: volumes, SID: sid}
}

// List scans $Recycle.Bin/<SID>/$I* entries on all configured volumes.
func (b *WindowsBackend) List(ctx context.Context) ([]Item, error) {
	if b == nil {
		return nil, nil
	}
	volumes := b.Volumes
	if len(volumes) == 0 && b.VolumesFn != nil {
		volumes = b.VolumesFn()
	}
	sid := strings.TrimSpace(b.SID)
	if sid == "" && b.SIDFn != nil {
		sid = strings.TrimSpace(b.SIDFn())
	}
	seen := make(map[string]bool)
	var out []Item
	for _, vol := range volumes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		recycleRoot := filepath.Join(vol, "$Recycle.Bin")
		var sidDirs []string
		if sid != "" {
			sidDirs = append(sidDirs, filepath.Join(recycleRoot, sid))
		} else {
			entries, err := os.ReadDir(recycleRoot)
			if err != nil {
				continue
			}
			for _, de := range entries {
				if de.IsDir() {
					sidDirs = append(sidDirs, filepath.Join(recycleRoot, de.Name()))
				}
			}
		}
		for _, sidDir := range sidDirs {
			entries, err := os.ReadDir(sidDir)
			if err != nil {
				continue
			}
			for _, de := range entries {
				if de.IsDir() {
					continue
				}
				name := de.Name()
				if len(name) < 3 || name[0] != '$' || (name[1] != 'I' && name[1] != 'i') {
					continue
				}
				infoPath := filepath.Join(sidDir, name)
				item, parseErr := ParseRecycleBinInfoFile(infoPath)
				if parseErr != nil {
					continue
				}
				key := strings.ToLower(item.TrashPath)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, item)
			}
		}
	}
	if strings.TrimSpace(b.FallbackRoot) != "" {
		fb := &FreeDesktopBackend{TrashRoot: b.FallbackRoot}
		if extra, err := fb.List(ctx); err == nil {
			for _, item := range extra {
				key := strings.ToLower(item.TrashPath)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, item)
			}
		}
	}
	return out, nil
}

// FormatRecycleBinI encodes a version-2 $I metadata payload. The path length
// includes the terminating UTF-16 NUL, matching the Windows recycle bin format.
func FormatRecycleBinI(originalPath string, size int64, deletedAt time.Time) []byte {
	if deletedAt.IsZero() {
		deletedAt = time.Now()
	}
	path := normalizeWindowsOriginalPath(originalPath)
	pathUTF16 := utf16.Encode([]rune(path))
	pathLen := len(pathUTF16) + 1
	buf := make([]byte, 28+pathLen*2)
	binary.LittleEndian.PutUint64(buf[0:8], 2)
	binary.LittleEndian.PutUint64(buf[8:16], uint64(size))
	binary.LittleEndian.PutUint64(buf[16:24], timeToFiletime(deletedAt))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(pathLen))
	for i, u := range pathUTF16 {
		binary.LittleEndian.PutUint16(buf[28+i*2:], u)
	}
	return buf
}
