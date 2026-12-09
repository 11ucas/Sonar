//go:build linux

package dirsize

import (
	"os"
	"path/filepath"
	"strings"
)

func isRemoteFilesystem(path string) bool {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false
	}
	clean := filepath.Clean(path)
	bestMount := ""
	bestType := ""
	for _, line := range strings.Split(string(data), "\n") {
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
		mount := unescapeMountInfo(fields[4])
		if !pathWithin(clean, mount) && clean != mount {
			continue
		}
		if len(mount) > len(bestMount) {
			bestMount = mount
			bestType = fields[sep+1]
		}
	}
	return isNetworkFSType(bestType)
}

func pathWithin(path, parent string) bool {
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func unescapeMountInfo(value string) string {
	replacer := strings.NewReplacer(
		`\040`, " ",
		`\011`, "\t",
		`\012`, "\n",
		`\134`, `\`,
	)
	return filepath.Clean(replacer.Replace(value))
}

func isNetworkFSType(fsType string) bool {
	fsType = strings.ToLower(fsType)
	switch fsType {
	case "9p", "afs", "ceph", "cifs", "davfs", "davfs2", "gcsfuse", "glusterfs",
		"gpfs", "lustre", "nfs", "nfs4", "s3fs", "smb3", "smbfs", "sshfs", "webdav":
		return true
	}
	return strings.HasPrefix(fsType, "fuse.")
}
