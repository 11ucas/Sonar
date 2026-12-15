package locations

import (
	"path/filepath"
	"testing"
)

func TestSplitDriveStrings(t *testing.T) {
	// "C:\\\0D:\\\0E:\\\0\0"
	buf := []uint16{'C', ':', '\\', 0, 'D', ':', '\\', 0, 'E', ':', '\\', 0, 0}
	got := SplitDriveStrings(buf)
	want := []string{`C:\`, `D:\`, `E:\`}
	if len(got) != len(want) {
		t.Fatalf("SplitDriveStrings len=%d, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("SplitDriveStrings[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestWindowsDriveTag(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`c:\`, "C:"},
		{`D:\`, "D:"},
		{`e:`, "E:"},
	}
	for _, tc := range tests {
		if got := WindowsDriveTag(tc.in); got != tc.want {
			t.Fatalf("WindowsDriveTag(%q)=%q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveWindowsOneDriveDirs(t *testing.T) {
	env := map[string]string{
		"OneDrive":           `C:\Users\alice\OneDrive`,
		"OneDriveConsumer":   `C:\Users\alice\OneDrive`, // duplicate of OneDrive
		"OneDriveCommercial": `C:\Users\alice\OneDrive - Contoso`,
	}
	existing := map[string]bool{
		`C:\Users\alice\OneDrive`:           true,
		`C:\Users\alice\OneDrive - Contoso`: true,
	}
	got := ResolveWindowsOneDriveDirs(func(k string) string { return env[k] }, func(p string) bool { return existing[p] })
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated OneDrive items, got %+v", got)
	}
	if got[0].Kind != KindCloud || got[0].Label != "OneDrive" {
		t.Fatalf("unexpected first item: %+v", got[0])
	}
	if got[1].Kind != KindCloud || got[1].Label != "OneDrive - Work" {
		t.Fatalf("unexpected second item: %+v", got[1])
	}
}

func TestResolveLinuxTrashDir(t *testing.T) {
	if got := ResolveLinuxTrashDir("", "/home/alice"); got != filepath.Join("/home/alice", ".local", "share", "Trash", "files") {
		t.Fatalf("unexpected default trash dir: %q", got)
	}
	if got := ResolveLinuxTrashDir("/custom/xdg", "/home/alice"); got != filepath.Join("/custom/xdg", "Trash", "files") {
		t.Fatalf("unexpected XDG_DATA_HOME trash dir: %q", got)
	}
}

func TestParseLinuxMountInfo(t *testing.T) {
	sample := `
22 28 0:21 / /sys rw,nosuid,nodev,noexec,relatime shared:7 - sysfs sysfs rw
23 28 0:5 / /proc rw,nosuid,nodev,noexec,relatime shared:12 - proc proc rw
25 28 0:22 / /run rw,nosuid,nodev,noexec,relatime shared:14 - tmpfs tmpfs rw,size=1628868k
28 1 259:2 / / rw,relatime shared:1 - ext4 /dev/nvme0n1p2 rw
35 28 259:1 / /boot/efi rw,relatime shared:20 - vfat /dev/nvme0n1p1 rw
42 28 7:0 / /snap/core/123 ro,nodev,relatime shared:25 - squashfs /dev/loop0 ro
55 28 8:17 / /media/alice/My\040USB rw,nosuid,nodev,relatime shared:30 - exfat /dev/sdb1 rw
56 28 0:45 / /mnt/nas rw,relatime shared:31 - cifs //192.168.1.10/share rw
57 28 8:33 / /data rw,relatime shared:32 - ext4 /dev/sdc1 rw
`
	got := ParseLinuxMountInfo(sample, "alice")
	if len(got) != 3 {
		t.Fatalf("expected 3 user-relevant mounts, got %d: %+v", len(got), got)
	}
	if got[0].Path != "/media/alice/My USB" || got[0].Label != "My USB" || got[0].Kind != KindRemovable {
		t.Fatalf("unexpected first mount: %+v", got[0])
	}
	if got[1].Path != "/mnt/nas" || got[1].Label != "nas" || got[1].Kind != KindNetwork {
		t.Fatalf("unexpected second mount: %+v", got[1])
	}
	if got[2].Path != "/data" || got[2].Label != "data" || got[2].Kind != KindDisk {
		t.Fatalf("unexpected third mount: %+v", got[2])
	}
}
