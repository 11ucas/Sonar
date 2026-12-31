package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

func TestLocalProviderICloudStubsDatalessAndAppContainers(t *testing.T) {
	home := t.TempDir()
	md := icloud.MobileDocsDir(home)
	driveRoot := icloud.DriveRoot(home)
	pagesDocs := filepath.Join(md, "com~apple~Pages", "Documents")
	obsidianDocs := filepath.Join(md, "iCloud~md~obsidian", "Documents")

	for _, d := range []string{driveRoot, pagesDocs, obsidianDocs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Regular local file in iCloud Drive
	localFile := filepath.Join(driveRoot, "notes.txt")
	if err := os.WriteFile(localFile, []byte("hello local"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Legacy .icloud XML plist placeholder
	stubPath := filepath.Join(driveRoot, ".DesignSpec.pdf.icloud")
	stubXML := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>NSURLNameKey</key><string>DesignSpec.pdf</string>
  <key>NSURLFileSizeKey</key><integer>543210</integer>
</dict></plist>`
	if err := os.WriteFile(stubPath, []byte(stubXML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Simulated SF_DATALESS file (with unreadable perms so any accidental os.Open/Read fails or would be caught)
	datalessPath := filepath.Join(driveRoot, "Photo.png")
	if err := os.WriteFile(datalessPath, []byte("not-a-real-png"), 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(datalessPath, 0o644)

	restore := icloud.SetDatalessTestHook(func(path string) bool {
		return filepath.Clean(path) == filepath.Clean(datalessPath)
	})
	defer restore()

	p := New(nil)
	p.SetICloudMobileDocs(md)

	entries, err := p.ListDir(context.Background(), driveRoot)
	if err != nil {
		t.Fatalf("ListDir failed: %v", err)
	}

	byName := make(map[string]provider.Entry, len(entries))
	for _, e := range entries {
		byName[e.Name] = e
	}

	// Check aggregated App containers
	pagesEnt, ok := byName["Pages"]
	if !ok || !pagesEnt.IsDir || !pagesEnt.CloudAppDir() || pagesEnt.Path != pagesDocs {
		t.Fatalf("expected Pages app container entry, got %+v (ok=%v)", pagesEnt, ok)
	}
	obsEnt, ok := byName["Obsidian"]
	if !ok || !obsEnt.IsDir || !obsEnt.CloudAppDir() || obsEnt.Path != obsidianDocs {
		t.Fatalf("expected Obsidian app container entry, got %+v (ok=%v)", obsEnt, ok)
	}

	// Check legacy .icloud stub
	stubEnt, ok := byName["DesignSpec.pdf"]
	if !ok {
		t.Fatalf("expected DesignSpec.pdf from .icloud stub, got entries: %+v", entries)
	}
	if stubEnt.IsHidden {
		t.Fatal("legacy .icloud placeholder should not be marked hidden")
	}
	if stubEnt.CloudState() != provider.CloudOnly || stubEnt.CloudStub() != stubPath {
		t.Fatalf("expected CloudOnly + CloudStub=%q, got %+v", stubPath, stubEnt)
	}
	if stubEnt.Size != 543210 || stubEnt.Ext != ".pdf" || stubEnt.MimeType != "application/pdf" {
		t.Fatalf("unexpected stub metadata: %+v", stubEnt)
	}
	if got := stubEnt.LogicalPath(); got != filepath.Join(driveRoot, "DesignSpec.pdf") {
		t.Fatalf("unexpected LogicalPath: %q", got)
	}

	// Check SF_DATALESS entry in ListDir and Stat (Stat must not attempt content sniffing)
	dlEnt, ok := byName["Photo.png"]
	if !ok || dlEnt.CloudState() != provider.CloudOnly || dlEnt.CloudStub() != "" {
		t.Fatalf("expected dataless Photo.png entry, got %+v (ok=%v)", dlEnt, ok)
	}
	statEnt, err := p.Stat(context.Background(), datalessPath)
	if err != nil {
		t.Fatalf("Stat on dataless file failed: %v", err)
	}
	if statEnt.CloudState() != provider.CloudOnly || statEnt.MimeType != "image/png" {
		t.Fatalf("unexpected Stat on dataless file: %+v", statEnt)
	}

	// Check Stat on legacy stub
	stubStat, err := p.Stat(context.Background(), stubPath)
	if err != nil {
		t.Fatalf("Stat on stub failed: %v", err)
	}
	if stubStat.Name != "DesignSpec.pdf" || stubStat.Size != 543210 || stubStat.CloudState() != provider.CloudOnly {
		t.Fatalf("unexpected stub Stat: %+v", stubStat)
	}

	// Check regular local file
	locEnt, ok := byName["notes.txt"]
	if !ok || locEnt.CloudState() != provider.CloudNone {
		t.Fatalf("expected normal local file, got %+v (ok=%v)", locEnt, ok)
	}
}
