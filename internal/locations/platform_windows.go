//go:build windows

package locations

import (
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows"
)

func platformLocations(_ string) []Item {
	drives := listWindowsLogicalDrives()
	out := make([]Item, 0, len(drives)+2)

	for _, drive := range drives {
		kind, ok := classifyWindowsDrive(drive)
		if !ok {
			continue
		}
		tag := WindowsDriveTag(drive)
		volLabel := readWindowsVolumeLabel(drive, kind)
		out = append(out, Item{
			Kind:      kind,
			ID:        "win:" + tag,
			Label:     volLabel,
			VolumeTag: tag,
			Path:      drive,
		})
	}

	out = append(out, ResolveWindowsOneDriveDirs(os.Getenv, isExistingDir)...)
	out = append(out, Item{
		Kind:        KindTrash,
		ID:          "trash",
		ExternalApp: true,
	})
	return out
}

func openSystemTrash() error {
	return exec.Command("explorer.exe", "shell:RecycleBinFolder").Start()
}

func listWindowsLogicalDrives() []string {
	n, err := windows.GetLogicalDriveStrings(0, nil)
	if err != nil || n == 0 {
		return nil
	}
	buf := make([]uint16, n+1)
	read, err := windows.GetLogicalDriveStrings(uint32(len(buf)), &buf[0])
	if err != nil || read == 0 {
		return nil
	}
	return SplitDriveStrings(buf[:read+1])
}

func classifyWindowsDrive(driveRoot string) (Kind, bool) {
	p, err := windows.UTF16PtrFromString(driveRoot)
	if err != nil {
		return "", false
	}
	switch windows.GetDriveType(p) {
	case windows.DRIVE_FIXED, windows.DRIVE_RAMDISK:
		return KindDisk, true
	case windows.DRIVE_REMOVABLE:
		return KindRemovable, true
	case windows.DRIVE_CDROM:
		return KindOptical, true
	case windows.DRIVE_REMOTE:
		return KindNetwork, true
	default:
		return "", false
	}
}

func readWindowsVolumeLabel(driveRoot string, kind Kind) string {
	// Skip network drives to avoid blocking on offline shares.
	if kind == KindNetwork {
		return ""
	}
	p, err := windows.UTF16PtrFromString(driveRoot)
	if err != nil {
		return ""
	}
	// Suppress OS critical-error popups (e.g., empty optical drives or unready media).
	prevMode := windows.SetErrorMode(windows.SEM_FAILCRITICALERRORS)
	defer windows.SetErrorMode(prevMode)

	volName := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformation(p, &volName[0], uint32(len(volName)), nil, nil, nil, nil, 0); err != nil {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(volName))
}
