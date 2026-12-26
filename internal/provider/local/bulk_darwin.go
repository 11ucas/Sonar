//go:build darwin

package local

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unsafe"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

// bulkNativeTagsMaxEntries keeps Finder-tag xattr reads synchronous only for
// ordinary small directories. Larger directories return immediately without
// tags; the UI hydrates them asynchronously after the list is visible.
const bulkNativeTagsMaxEntries = 128

const (
	attrCmnReturnedAttrs = uint32(unix.ATTR_CMN_RETURNED_ATTRS)
	attrCmnName          = uint32(unix.ATTR_CMN_NAME)
	attrCmnObjType       = uint32(unix.ATTR_CMN_OBJTYPE)
	attrCmnModTime       = uint32(unix.ATTR_CMN_MODTIME)
	attrCmnAccessMask    = uint32(unix.ATTR_CMN_ACCESSMASK)
	attrCmnFlags         = uint32(unix.ATTR_CMN_FLAGS)
	attrCmnAddedTime     = uint32(unix.ATTR_CMN_ADDEDTIME)
	attrFileDataLength   = uint32(unix.ATTR_FILE_DATALENGTH)
	attrBulkRequired     = attrCmnReturnedAttrs | attrCmnName | attrCmnObjType |
		attrCmnModTime | attrCmnAccessMask | attrCmnFlags | attrCmnAddedTime
	fsoptPackInvalidAttrs = 0x00000008

	vtypeReg = 1
	vtypeDir = 2
	vtypeLnk = 5

	sfDatalessFlag = 0x40000000
)

type bulkAttrList struct {
	BitmapCount uint16
	Reserved    uint16
	CommonAttr  uint32
	VolAttr     uint32
	DirAttr     uint32
	FileAttr    uint32
	ForkAttr    uint32
}

// listDirFast implements ListDir with getattrlistbulk: one syscall batch fetches
// names, types, sizes, modes, mtimes, and added times for many entries. It
// returns ok=false to fall back to the os.ReadDir path for unsupported filesystems,
// exotic entries (legacy .icloud stubs), or errors.
func (p *Provider) listDirFast(ctx context.Context, clean string) ([]provider.Entry, bool) {
	fd, err := unix.Open(clean, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, false
	}
	defer unix.Close(fd)

	al := bulkAttrList{
		BitmapCount: 5,
		CommonAttr:  attrBulkRequired,
		FileAttr:    attrFileDataLength,
	}
	buf := make([]byte, 64*1024)
	entries := make([]provider.Entry, 0, 64)
	for {
		var n int
		for {
			r1, _, errno := unix.Syscall6(unix.SYS_GETATTRLISTBULK,
				uintptr(fd), uintptr(unsafe.Pointer(&al)),
				uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
				uintptr(fsoptPackInvalidAttrs), 0)
			if errno == unix.EINTR {
				continue
			}
			if errno != 0 {
				return nil, false
			}
			n = int(r1)
			break
		}
		if n <= 0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, false
		}
		off := 0
		for i := 0; i < n; i++ {
			if off+4 > len(buf) {
				return nil, false
			}
			groupLen := int(binary.LittleEndian.Uint32(buf[off : off+4]))
			if groupLen < 76 || off+groupLen > len(buf) {
				return nil, false
			}
			rec := buf[off : off+groupLen]
			common := binary.LittleEndian.Uint32(rec[4:8])
			fileAttr := binary.LittleEndian.Uint32(rec[16:20])
			if common&attrBulkRequired != attrBulkRequired {
				return nil, false
			}
			nameRef := int32(binary.LittleEndian.Uint32(rec[24:28]))
			nameLen := int(binary.LittleEndian.Uint32(rec[28:32]))
			nameOff := 24 + int(nameRef)
			if nameLen <= 0 || nameOff < 0 || nameOff+nameLen > len(rec) {
				return nil, false
			}
			rawName := rec[nameOff : nameOff+nameLen]
			if rawName[len(rawName)-1] == 0 {
				rawName = rawName[:len(rawName)-1]
			}
			name := string(rawName)
			objType := binary.LittleEndian.Uint32(rec[32:36])
			mtSec := int64(binary.LittleEndian.Uint64(rec[36:44]))
			mtNsec := int64(binary.LittleEndian.Uint64(rec[44:52]))
			mode := binary.LittleEndian.Uint32(rec[52:56]) & 0o777
			flags := binary.LittleEndian.Uint32(rec[56:60])
			atSec := int64(binary.LittleEndian.Uint64(rec[60:68]))
			atNsec := int64(binary.LittleEndian.Uint64(rec[68:76]))
			isDir := objType == vtypeDir
			isLink := objType == vtypeLnk
			size := int64(0)
			if fileAttr&attrFileDataLength != 0 && !isDir {
				if len(rec) < 84 {
					return nil, false
				}
				size = int64(binary.LittleEndian.Uint64(rec[76:84]))
			}
			full := filepath.Join(clean, name)
			if isLink {
				var symlink string
				if target, rerr := os.Readlink(full); rerr == nil {
					symlink = target
				}
				if st, serr := os.Stat(full); serr == nil {
					isDir = st.IsDir()
					size = st.Size()
					mode = uint32(st.Mode().Perm())
					mtSec, mtNsec = st.ModTime().Unix(), int64(st.ModTime().Nanosecond())
				}
				ext := ""
				mimeType := "inode/directory"
				cloudState := provider.CloudNone
				if !isDir {
					ext = strings.ToLower(filepath.Ext(name))
					mimeType = detectMimeByExt(ext)
					if flags&sfDatalessFlag != 0 {
						cloudState = provider.CloudOnly
					}
				}
				entries = append(entries, provider.Entry{
					HostID:     provider.LocalHostID,
					Path:       full,
					Name:       name,
					Ext:        ext,
					IsDir:      isDir,
					Size:       size,
					Mode:       mode,
					ModTime:    time.Unix(mtSec, mtNsec),
					AddedTime:  unixTimeOrZero(atSec, atNsec),
					MimeType:   mimeType,
					IsHidden:   strings.HasPrefix(name, "."),
					Symlink:    symlink,
					CloudState: cloudState,
				})
				off += groupLen
				continue
			}
			if !isDir && icloud.IsPlaceholderName(name) {
				// Legacy iCloud stub handling is uncommon; let the fallback
				// retain exact logical-name and sibling-dedup semantics.
				return nil, false
			}
			if isDir {
				if info, ierr := os.Lstat(full); ierr == nil {
					size = info.Size()
				}
			}
			ext := ""
			mimeType := "inode/directory"
			cloudState := provider.CloudNone
			if !isDir {
				ext = strings.ToLower(filepath.Ext(name))
				mimeType = detectMimeByExt(ext)
				if flags&sfDatalessFlag != 0 {
					cloudState = provider.CloudOnly
				}
			}
			entries = append(entries, provider.Entry{
				HostID:     provider.LocalHostID,
				Path:       full,
				Name:       name,
				Ext:        ext,
				IsDir:      isDir,
				Size:       size,
				Mode:       mode,
				ModTime:    time.Unix(mtSec, mtNsec),
				AddedTime:  unixTimeOrZero(atSec, atNsec),
				MimeType:   mimeType,
				IsHidden:   strings.HasPrefix(name, "."),
				CloudState: cloudState,
			})
			off += groupLen
		}
	}
	// Finder-like iCloud Drive root aggregation: merge sibling App container Documents directories.
	if md := p.iCloudMobileDocsDir(); md != "" && icloud.IsDriveRoot(md, clean) {
		seen := make(map[string]struct{}, len(entries)+8)
		for i := range entries {
			seen[entries[i].Path] = struct{}{}
		}
		for _, app := range icloud.DiscoverAppContainers(md, "en") {
			if _, dup := seen[app.DocumentsDir]; dup {
				continue
			}
			st, serr := os.Stat(app.DocumentsDir)
			if serr != nil || !st.IsDir() {
				continue
			}
			entries = append(entries, provider.Entry{
				HostID:      provider.LocalHostID,
				Path:        app.DocumentsDir,
				Name:        app.DisplayName,
				IsDir:       true,
				Size:        st.Size(),
				ModTime:     st.ModTime(),
				AddedTime:   directoryAddedTime(app.DocumentsDir),
				MimeType:    "inode/directory",
				CloudAppDir: true,
			})
			seen[app.DocumentsDir] = struct{}{}
		}
	}

	// Default order: directories first, then case-insensitive alphabetical.
	lower := make([]string, len(entries))
	for i := range entries {
		lower[i] = strings.ToLower(entries[i].Name)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return lower[i] < lower[j]
	})

	if len(entries) <= bulkNativeTagsMaxEntries {
		for i := range entries {
			tags, known := readNativeTagsBestEffort(entries[i].Path)
			entries[i].NativeTags = tags
			entries[i].NativeTagsKnown = known
		}
	}
	return entries, true
}

func unixTimeOrZero(sec, nsec int64) time.Time {
	if (sec == 0 && nsec == 0) || nsec < 0 || nsec >= int64(time.Second) {
		return time.Time{}
	}
	return time.Unix(sec, nsec)
}
