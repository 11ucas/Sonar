package index_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
)

func TestICloudIndexingDeduplicationAndAIGuardrails(t *testing.T) {
	home := t.TempDir()
	md := icloud.MobileDocsDir(home)
	driveRoot := icloud.DriveRoot(home)
	pagesDocs := filepath.Join(md, "com~apple~Pages", "Documents")
	cloudDocs := filepath.Join(driveRoot, "Documents")

	for _, d := range []string{driveRoot, pagesDocs, cloudDocs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Synced ~/Documents pointing to same physical directory as iCloud Drive/Documents
	homeDocs := filepath.Join(home, "Documents")
	if err := os.Symlink(cloudDocs, homeDocs); err != nil {
		t.Fatal(err)
	}

	// Create downloaded file, legacy .icloud stub, dataless file, and App container file
	downloadedFile := filepath.Join(driveRoot, "downloaded.txt")
	if err := os.WriteFile(downloadedFile, []byte("quarterly financial summary for sonar"), 0o644); err != nil {
		t.Fatal(err)
	}
	stubFile := filepath.Join(driveRoot, ".CloudOnlyDoc.txt.icloud")
	stubXML := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
		<key>NSURLNameKey</key><string>CloudOnlyDoc.txt</string>
		<key>NSURLFileSizeKey</key><integer>2048</integer>
	</dict></plist>`
	if err := os.WriteFile(stubFile, []byte(stubXML), 0o644); err != nil {
		t.Fatal(err)
	}
	datalessFile := filepath.Join(driveRoot, "DatalessReport.txt")
	if err := os.WriteFile(datalessFile, []byte("secret cloud body that must not be read"), 0o644); err != nil {
		t.Fatal(err)
	}
	pagesFile := filepath.Join(pagesDocs, "PitchDeck.pages")
	if err := os.WriteFile(pagesFile, []byte("pages-doc"), 0o644); err != nil {
		t.Fatal(err)
	}
	syncedDocFile := filepath.Join(cloudDocs, "Tax2026.pdf")
	if err := os.WriteFile(syncedDocFile, []byte("pdf-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	restore := icloud.SetDatalessTestHook(func(path string) bool {
		return filepath.Clean(path) == filepath.Clean(datalessFile)
	})
	defer restore()

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Note: IgnoreNames includes "Library", just like DefaultIgnoreNames()!
	idx := index.New(st, []string{home, homeDocs}, config.DefaultIgnoreNames(), nil)
	idx.SetICloudMobileDocs(md)
	idx.ScanAll(context.Background())

	// Verify iCloud Drive + App container files are indexed despite "Library" ignore rule
	ctx := context.Background()
	if _, ok, _ := st.GetFileByPath(ctx, string(provider.LocalHostID), downloadedFile); !ok {
		t.Fatal("expected downloaded iCloud file to be indexed")
	}
	if stubRec, ok, _ := st.GetFileByPath(ctx, string(provider.LocalHostID), stubFile); !ok || stubRec.Name != "CloudOnlyDoc.txt" || stubRec.Size != 2048 {
		t.Fatalf("expected .icloud stub indexed with logical name/size, got ok=%v rec=%+v", ok, stubRec)
	}
	if _, ok, _ := st.GetFileByPath(ctx, string(provider.LocalHostID), pagesFile); !ok {
		t.Fatal("expected Pages App container file to be indexed")
	}

	// Verify Quick Jump search finds iCloud files with friendly display paths and NO duplicate Tax2026.pdf
	searchEng := search.New(st)
	searchEng.SetICloudMobileDocs(md)
	if err := searchEng.Reload(ctx); err != nil {
		t.Fatal(err)
	}

	taxHits := searchEng.Search(ctx, "Tax2026.pdf", 20)
	if len(taxHits) != 1 {
		t.Fatalf("expected exactly 1 deduplicated hit for Tax2026.pdf, got %d: %+v", len(taxHits), taxHits)
	}

	pagesHits := searchEng.Search(ctx, "PitchDeck", 10)
	if len(pagesHits) != 1 || !strings.Contains(pagesHits[0].DisplayPath, "iCloud Drive/Pages/PitchDeck.pages") {
		t.Fatalf("expected friendly iCloud display path for Pages file, got %+v", pagesHits)
	}

	stubHits := searchEng.Search(ctx, "CloudOnlyDoc", 10)
	if len(stubHits) != 1 || !strings.HasSuffix(stubHits[0].DisplayPath, "/CloudOnlyDoc.txt") {
		t.Fatalf("expected Quick Jump to find cloud-only stub with logical name, got %+v", stubHits)
	}

	// Verify content extraction & AI enqueue STRICTLY skip .icloud stubs and dataless files!
	if txt, err := index.ExtractText(datalessFile, 4096); err != nil || txt != "" {
		t.Fatalf("ExtractText must skip dataless file, got (%q, %v)", txt, err)
	}
	if txt, err := index.ExtractText(stubFile, 4096); err != nil || txt != "" {
		t.Fatalf("ExtractText must skip .icloud stub, got (%q, %v)", txt, err)
	}

	stats := index.ScanContentRoots(ctx, st, []string{driveRoot}, 64*1024, true)
	if stats.Extracted != 1 {
		t.Fatalf("expected only 1 downloaded file extracted, got stats=%+v", stats)
	}
	if stats.Skipped < 2 {
		t.Fatalf("expected cloud-only files to be skipped, got stats=%+v", stats)
	}

	// Verify FTS does NOT contain dataless file content
	ftsHits, err := st.SearchContent(ctx, "secret cloud body", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ftsHits) != 0 {
		t.Fatalf("dataless file content must never be extracted into FTS, got %+v", ftsHits)
	}

	// Verify AI service strictly skips cloud-only files on direct ClassifyPath and ProcessBatch
	aiCfg := config.Default().AI
	aiCfg.Enabled = true
	aiSvc := ai.NewService(st, aiCfg, nil)
	if meta, err := aiSvc.ClassifyPath(ctx, provider.LocalHostID, datalessFile); err != nil || meta.CategoryID != "" {
		t.Fatalf("AI ClassifyPath must skip dataless file, got meta=%+v err=%v", meta, err)
	}
	if meta, err := aiSvc.ClassifyPath(ctx, provider.LocalHostID, stubFile); err != nil || meta.CategoryID != "" {
		t.Fatalf("AI ClassifyPath must skip .icloud stub, got meta=%+v err=%v", meta, err)
	}

	// Even if a job was manually enqueued for a dataless file, ProcessBatch must skip it without setting category
	if dlRec, ok, _ := st.GetFileByPath(ctx, string(provider.LocalHostID), datalessFile); ok {
		_ = st.EnqueueAIJob(ctx, dlRec.ID)
		aiSvc.ProcessBatch(ctx, 10)
		if meta, hasMeta, _ := st.GetFileAIMeta(ctx, string(provider.LocalHostID), datalessFile); hasMeta && meta.CategoryID != "" {
			t.Fatalf("AI ProcessBatch must not classify dataless file, got %+v", meta)
		}
	}
}
