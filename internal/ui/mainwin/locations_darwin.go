//go:build darwin

package mainwin

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/locations"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

type diskutilPlistInfo struct {
	VolumeName                     string
	MountPoint                     string
	BusProtocol                    string
	OpticalDeviceType              string
	OpticalMediaType               string
	Internal                       bool
	Ejectable                      bool
	EjectableOnly                  bool
	Removable                      bool
	RemovableMedia                 bool
	RemovableMediaOrExternalDevice bool
}

func parseDiskutilPlist(data []byte) (diskutilPlistInfo, bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var info diskutilPlistInfo
	var inDict int
	var curKey string
	var matched bool

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "dict":
				inDict++
			case "key":
				if inDict == 1 {
					var k string
					if err := dec.DecodeElement(&k, &el); err == nil {
						curKey = k
					}
				}
			case "string":
				if inDict == 1 && curKey != "" {
					var v string
					if err := dec.DecodeElement(&v, &el); err == nil {
						switch curKey {
						case "VolumeName":
							info.VolumeName = strings.TrimSpace(v)
							matched = true
						case "MountPoint":
							info.MountPoint = strings.TrimSpace(v)
							matched = true
						case "BusProtocol":
							info.BusProtocol = strings.TrimSpace(v)
						case "OpticalDeviceType":
							info.OpticalDeviceType = strings.TrimSpace(v)
						case "OpticalMediaType":
							info.OpticalMediaType = strings.TrimSpace(v)
						}
					}
					curKey = ""
				}
			case "true":
				if inDict == 1 && curKey != "" {
					switch curKey {
					case "Internal":
						info.Internal = true
					case "Ejectable":
						info.Ejectable = true
					case "EjectableOnly":
						info.EjectableOnly = true
					case "Removable":
						info.Removable = true
					case "RemovableMedia":
						info.RemovableMedia = true
					case "RemovableMediaOrExternalDevice":
						info.RemovableMediaOrExternalDevice = true
					}
					curKey = ""
				}
			case "false":
				if inDict == 1 {
					curKey = ""
				}
			}
		case xml.EndElement:
			if el.Name.Local == "dict" && inDict > 0 {
				inDict--
			}
		}
	}
	return info, matched
}

func macStatfsInfo(path string) (total, free uint64, fsType string) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, ""
	}
	total = locations.MultiplyBytes(st.Blocks, uint64(st.Bsize))
	free = locations.MultiplyBytes(st.Bavail, uint64(st.Bsize))
	free = locations.ClampFreeBytes(total, free)
	rawType := st.Fstypename[:]
	if idx := bytes.IndexByte(rawType, 0); idx >= 0 {
		rawType = rawType[:idx]
	}
	fsType = strings.ToLower(strings.TrimSpace(string(rawType)))
	return total, free, fsType
}

func isMacNetworkFSType(fsType string) bool {
	switch strings.ToLower(strings.TrimSpace(fsType)) {
	case "smbfs", "smb", "afpfs", "afp", "nfs", "webdav", "webdavfs", "dav", "davfs", "cifs":
		return true
	default:
		return false
	}
}

func detectMacVolumesDarwin(ctx context.Context) []macVolumeInfo {
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		entries = nil
	}

	var volumes []macVolumeInfo
	seen := make(map[string]bool)
	hasRoot := false

	for _, entry := range entries {
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join("/Volumes", name)
		if resolved, err := filepath.EvalSymlinks(full); err == nil && resolved == "/" {
			hasRoot = true
			total, free, _ := macStatfsInfo("/")
			volumes = append(volumes, macVolumeInfo{
				Name:       name,
				Path:       "/",
				Kind:       macVolumeInternal,
				Ejectable:  false,
				TotalBytes: total,
				FreeBytes:  free,
			})
			seen["/"] = true
			continue
		}

		total, free, fsType := macStatfsInfo(full)
		if isMacNetworkFSType(fsType) {
			volumes = append(volumes, macVolumeInfo{
				Name:       name,
				Path:       full,
				Kind:       macVolumeNetwork,
				Ejectable:  true,
				TotalBytes: total,
				FreeBytes:  free,
			})
			seen[full] = true
			continue
		}

		info, ok := inspectVolumePlist(ctx, full)
		if !ok {
			// Fallback for network/FUSE mounts in /Volumes where diskutil doesn't apply.
			var st unix.Statfs_t
			if err := unix.Statfs(full, &st); err != nil {
				continue
			}
			volumes = append(volumes, macVolumeInfo{
				Name:       name,
				Path:       full,
				Kind:       macVolumeExternal,
				Ejectable:  true,
				TotalBytes: total,
				FreeBytes:  free,
			})
			seen[full] = true
			continue
		}

		volName := info.VolumeName
		if volName == "" {
			volName = name
		}
		mountPath := info.MountPoint
		if mountPath == "" {
			mountPath = full
		}

		kind := macVolumeInternal
		ejectable := false
		if info.OpticalDeviceType != "" || info.OpticalMediaType != "" {
			kind = macVolumeOptical
			ejectable = true
		} else if !info.Internal ||
			info.Ejectable ||
			info.EjectableOnly ||
			info.Removable ||
			info.RemovableMedia ||
			info.RemovableMediaOrExternalDevice ||
			strings.EqualFold(info.BusProtocol, "Disk Image") {
			kind = macVolumeExternal
			ejectable = true
		}

		if !seen[mountPath] {
			volumes = append(volumes, macVolumeInfo{
				Name:       volName,
				Path:       mountPath,
				Kind:       kind,
				Ejectable:  ejectable,
				TotalBytes: total,
				FreeBytes:  free,
			})
			seen[mountPath] = true
		}
	}

	// App-managed network mounts (Connect to Server) live under the per-user
	// data directory so mounting does not require administrator permissions.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		root := locations.DefaultMacNetworkMountsRoot(home)
		if rootEntries, err := os.ReadDir(root); err == nil {
			for _, entry := range rootEntries {
				name := entry.Name()
				if name == "" || strings.HasPrefix(name, ".") || !entry.IsDir() {
					continue
				}
				full := filepath.Join(root, name)
				if seen[full] {
					continue
				}
				total, free, fsType := macStatfsInfo(full)
				if !isMacNetworkFSType(fsType) {
					continue
				}
				volumes = append(volumes, macVolumeInfo{
					Name:       name,
					Path:       full,
					Kind:       macVolumeNetwork,
					Ejectable:  true,
					TotalBytes: total,
					FreeBytes:  free,
				})
				seen[full] = true
			}
		}
	}

	if !hasRoot && !seen["/"] {
		rootName := "Macintosh HD"
		if info, ok := inspectVolumePlist(ctx, "/"); ok && info.VolumeName != "" {
			rootName = info.VolumeName
		}
		total, free, _ := macStatfsInfo("/")
		volumes = append(volumes, macVolumeInfo{
			Name:       rootName,
			Path:       "/",
			Kind:       macVolumeInternal,
			Ejectable:  false,
			TotalBytes: total,
			FreeBytes:  free,
		})
	}

	sortMacVolumes(volumes)
	return volumes
}

func inspectVolumePlist(ctx context.Context, path string) (diskutilPlistInfo, bool) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "diskutil", "info", "-plist", path).Output()
	if err != nil {
		return diskutilPlistInfo{}, false
	}
	return parseDiskutilPlist(out)
}

func sortMacVolumes(volumes []macVolumeInfo) {
	sort.SliceStable(volumes, func(i, j int) bool {
		a, b := volumes[i], volumes[j]
		if (a.Path == "/") != (b.Path == "/") {
			return a.Path == "/"
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		na, nb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if na != nb {
			return na < nb
		}
		return a.Path < b.Path
	})
}

func ejectMacVolumeDarwin(ctx context.Context, mountPath string) error {
	if strings.TrimSpace(mountPath) == "" {
		return errors.New("empty mount path")
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "diskutil", "eject", mountPath).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return nil
}

func ejectMacNetworkVolumeDarwin(ctx context.Context, mountPath string) error {
	if strings.TrimSpace(mountPath) == "" {
		return errors.New("empty mount path")
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return locations.UnmountMacVolume(cctx, mountPath)
}

func watchMacVolumesDarwin(ctx context.Context, onChange func()) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	defer watcher.Close()
	watched := 0
	if err := watcher.Add("/Volumes"); err == nil {
		watched++
	}
	if home, herr := os.UserHomeDir(); herr == nil && home != "" {
		root := locations.DefaultMacNetworkMountsRoot(home)
		if err := os.MkdirAll(root, 0o700); err == nil {
			if err := watcher.Add(root); err == nil {
				watched++
			}
		}
	}
	if watched == 0 {
		return
	}

	var timer *time.Timer
	var timerCh <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case _, ok := <-watcher.Events:
			if !ok {
				return
			}
			if timer == nil {
				timer = time.NewTimer(250 * time.Millisecond)
				timerCh = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(250 * time.Millisecond)
			}
		case _, ok := <-watcher.Errors:
			if !ok {
				return
			}
		case <-timerCh:
			timerCh = nil
			if onChange != nil {
				onChange()
			}
		}
	}
}
