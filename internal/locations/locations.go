package locations

import (
	"os"
	"path/filepath"
	"strings"
)

// Kind identifies the semantic category of a sidebar location entry.
type Kind string

const (
	KindDisk      Kind = "disk"
	KindRemovable Kind = "removable"
	KindOptical   Kind = "optical"
	KindNetwork   Kind = "network"
	KindRoot      Kind = "root"
	KindCloud     Kind = "cloud"
	KindTrash     Kind = "trash"
)

// Item describes a single sidebar entry under Locations.
type Item struct {
	Kind        Kind
	ID          string
	Label       string
	VolumeTag   string
	Path        string
	ExternalApp bool

	// Volume capacity in bytes. TotalBytes == 0 means capacity is unknown.
	TotalBytes uint64
	FreeBytes  uint64
	// Remote is the network target (UNC path) for mapped network drives.
	Remote string
	// Offline marks a mapped network drive that is currently unreachable.
	Offline bool
}

// HasCapacity reports whether total/free capacity is known for this item.
func (it Item) HasCapacity() bool { return it.TotalBytes > 0 }

// UsedBytes returns the used portion of this item's capacity.
func (it Item) UsedBytes() uint64 { return UsedBytes(it.TotalBytes, it.FreeBytes) }

// List returns the local sidebar location items for the current OS.
func List(homeDir string) []Item {
	return platformLocations(homeDir)
}

// OpenSystemTrash opens the OS-native trash/recycle bin when ExternalApp is true.
func OpenSystemTrash() error {
	return openSystemTrash()
}

// SplitDriveStrings splits a NUL-separated Windows GetLogicalDriveStrings buffer.
func SplitDriveStrings(buf []uint16) []string {
	var drives []string
	start := 0
	for i, ch := range buf {
		if ch != 0 {
			continue
		}
		if i == start {
			break
		}
		drives = append(drives, string(utf16ToRunes(buf[start:i])))
		start = i + 1
	}
	return drives
}

func utf16ToRunes(s []uint16) []rune {
	out := make([]rune, len(s))
	for i, v := range s {
		out[i] = rune(v)
	}
	return out
}

// WindowsDriveTag extracts the short drive tag (e.g. "C:") from a drive root ("C:\").
func WindowsDriveTag(driveRoot string) string {
	trimmed := strings.TrimSpace(driveRoot)
	trimmed = strings.TrimRight(trimmed, `\/`)
	if len(trimmed) == 2 && trimmed[1] == ':' {
		return strings.ToUpper(trimmed[:1]) + ":"
	}
	return trimmed
}

// ResolveWindowsOneDriveDirs discovers OneDrive sync folders from environment variables.
func ResolveWindowsOneDriveDirs(envLookup func(string) string, isDir func(string) bool) []Item {
	if envLookup == nil || isDir == nil {
		return nil
	}
	type candidate struct {
		envKey string
		label  string
	}
	candidates := []candidate{
		{envKey: "OneDrive", label: "OneDrive"},
		{envKey: "OneDriveConsumer", label: "OneDrive - Personal"},
		{envKey: "OneDriveCommercial", label: "OneDrive - Work"},
	}
	seen := make(map[string]bool)
	var out []Item
	for _, c := range candidates {
		raw := strings.TrimSpace(envLookup(c.envKey))
		if raw == "" {
			continue
		}
		norm := strings.ToLower(strings.TrimRight(raw, `\/`))
		if seen[norm] || !isDir(raw) {
			continue
		}
		seen[norm] = true
		out = append(out, Item{
			Kind:  KindCloud,
			ID:    "cloud:" + norm,
			Label: c.label,
			Path:  raw,
		})
	}
	return out
}

// ResolveLinuxTrashDir returns the FreeDesktop Trash files directory path.
func ResolveLinuxTrashDir(xdgDataHome, homeDir string) string {
	base := strings.TrimSpace(xdgDataHome)
	if base == "" {
		home := strings.TrimSpace(homeDir)
		if home == "" {
			return ""
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "Trash", "files")
}

// ParseLinuxMountInfo parses /proc/self/mountinfo and returns user-relevant mounts.
func ParseLinuxMountInfo(data, userName string) []Item {
	seen := make(map[string]bool)
	var out []Item

	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		sep := -1
		for i, field := range fields {
			if field == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || sep+1 >= len(fields) || len(fields) < 5 {
			continue
		}
		mountPoint := unescapeLinuxMount(fields[4])
		if mountPoint == "" || mountPoint == "/" || seen[mountPoint] {
			continue
		}
		fsType := strings.ToLower(fields[sep+1])
		if isIgnoredLinuxFSType(fsType) {
			continue
		}
		kind, ok := classifyLinuxMount(mountPoint, fsType, userName)
		if !ok {
			continue
		}
		seen[mountPoint] = true
		label := filepath.Base(mountPoint)
		if label == "" || label == "." || label == "/" {
			label = mountPoint
		}
		out = append(out, Item{
			Kind:  kind,
			ID:    "mount:" + mountPoint,
			Label: label,
			Path:  mountPoint,
		})
	}
	return out
}

func unescapeLinuxMount(value string) string {
	replacer := strings.NewReplacer(
		`\040`, " ",
		`\011`, "\t",
		`\012`, "\n",
		`\134`, `\`,
	)
	cleaned := strings.TrimSpace(replacer.Replace(value))
	if cleaned == "" {
		return ""
	}
	if idx := strings.LastIndex(cleaned, "//"); idx >= 0 && !strings.HasPrefix(cleaned, "//") {
		cleaned = strings.ReplaceAll(cleaned, "//", "/")
	}
	if len(cleaned) > 1 {
		cleaned = strings.TrimRight(cleaned, "/")
	}
	return cleaned
}

func isIgnoredLinuxFSType(fsType string) bool {
	switch fsType {
	case "autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs",
		"debugfs", "devpts", "devtmpfs", "efivarfs", "fuse.gvfsd-fuse",
		"fuse.portal", "fusectl", "hugetlbfs", "mqueue", "nsfs", "overlay",
		"proc", "pstore", "ramfs", "rpc_pipefs", "securityfs", "selinuxfs",
		"squashfs", "sysfs", "tmpfs", "tracefs":
		return true
	}
	return false
}

func isLinuxNetworkFSType(fsType string) bool {
	switch fsType {
	case "9p", "afs", "ceph", "cifs", "davfs", "davfs2", "fuse.sshfs",
		"gcsfuse", "glusterfs", "gpfs", "lustre", "nfs", "nfs4", "s3fs",
		"smb3", "smbfs", "sshfs", "webdav":
		return true
	}
	return strings.HasPrefix(fsType, "fuse.") && fsType != "fuse.gvfsd-fuse" && fsType != "fuse.portal"
}

func classifyLinuxMount(mountPoint, fsType, userName string) (Kind, bool) {
	if isLinuxNetworkFSType(fsType) {
		return KindNetwork, true
	}
	if userName != "" {
		mediaUser := "/media/" + userName + "/"
		runMediaUser := "/run/media/" + userName + "/"
		if strings.HasPrefix(mountPoint, mediaUser) || strings.HasPrefix(mountPoint, runMediaUser) {
			return KindRemovable, true
		}
	}
	if strings.HasPrefix(mountPoint, "/mnt/") {
		return KindRemovable, true
	}
	// Exclude internal OS mount points
	for _, sysPrefix := range []string{"/boot", "/dev", "/etc", "/proc", "/run", "/snap", "/sys", "/tmp", "/usr", "/var"} {
		if mountPoint == sysPrefix || strings.HasPrefix(mountPoint, sysPrefix+"/") {
			return "", false
		}
	}
	// Remaining physical partitions (e.g. /home, /data, /srv)
	if mountPoint == "/home" {
		return "", false
	}
	return KindDisk, true
}

func isExistingDir(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}
