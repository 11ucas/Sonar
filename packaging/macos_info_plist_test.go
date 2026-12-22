package packaging

import (
	"os"
	"strings"
	"testing"
)

func TestMacOSInfoPlistDeclaresFolderUsageDescriptions(t *testing.T) {
	data, err := os.ReadFile("macos/Info.plist.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	plist := string(data)
	for _, key := range []string{
		"NSDesktopFolderUsageDescription",
		"NSDocumentsFolderUsageDescription",
		"NSDownloadsFolderUsageDescription",
		"NSLocalNetworkUsageDescription",
		"NSNetworkVolumesUsageDescription",
		"NSRemovableVolumesUsageDescription",
	} {
		if !strings.Contains(plist, "<key>"+key+"</key>") {
			t.Fatalf("Info.plist is missing %s", key)
		}
	}
}

func TestMacOSInfoPlistLocalizesFolderUsageDescriptions(t *testing.T) {
	data, err := os.ReadFile("macos/zh-Hans.lproj/InfoPlist.strings")
	if err != nil {
		t.Fatal(err)
	}
	localized := string(data)
	for _, key := range []string{
		"NSDesktopFolderUsageDescription",
		"NSDocumentsFolderUsageDescription",
		"NSDownloadsFolderUsageDescription",
		"NSLocalNetworkUsageDescription",
		"NSNetworkVolumesUsageDescription",
		"NSRemovableVolumesUsageDescription",
	} {
		if !strings.Contains(localized, `"`+key+`"`) {
			t.Fatalf("InfoPlist.strings is missing %s", key)
		}
	}
}
