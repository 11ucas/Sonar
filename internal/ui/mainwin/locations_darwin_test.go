//go:build darwin

package mainwin

import "testing"

func TestParseDiskutilPlist(t *testing.T) {
	opticalPlist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>BusProtocol</key>
	<string>USB</string>
	<key>Ejectable</key>
	<true/>
	<key>Internal</key>
	<false/>
	<key>MountPoint</key>
	<string>/Volumes/Audio CD</string>
	<key>OpticalDeviceType</key>
	<string>CD-ROM, CD-R, CD-RW, DVD-ROM</string>
	<key>OpticalMediaType</key>
	<string>CD-ROM</string>
	<key>Removable</key>
	<true/>
	<key>VolumeName</key>
	<string>Audio CD</string>
</dict>
</plist>`

	info, ok := parseDiskutilPlist([]byte(opticalPlist))
	if !ok {
		t.Fatal("expected optical plist to parse")
	}
	if info.VolumeName != "Audio CD" || info.MountPoint != "/Volumes/Audio CD" {
		t.Fatalf("unexpected volume/mount: %+v", info)
	}
	if info.OpticalMediaType != "CD-ROM" || !info.Ejectable || info.Internal {
		t.Fatalf("unexpected optical flags: %+v", info)
	}
}
