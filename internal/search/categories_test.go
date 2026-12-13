package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func TestPartitionCategorizedBucketsAndDeduplicates(t *testing.T) {
	mediaIn := []Hit{
		{HostID: provider.LocalHostID, Path: "/work/photo.png", Name: "photo.png", Score: 0.9},
		{HostID: provider.LocalHostID, Path: "/work/clip.mp4", Name: "clip.mp4", Score: 0.8},
	}
	appIn := []Hit{
		{HostID: provider.LocalHostID, Path: "/Applications/Safari.app", Name: "Safari.app", DisplayName: "Safari", IsDir: true, Category: CategoryApp, Score: 0.95},
	}
	generalIn := []Hit{
		// Duplicates that must not leak into Others or duplicate Media/Apps.
		{HostID: provider.LocalHostID, Path: "/Applications/Safari.app", Name: "Safari.app", IsDir: true, Score: 0.7},
		{HostID: provider.LocalHostID, Path: "/work/photo.png", Name: "photo.png", Score: 0.85},
		// Additional media, app, and regular files.
		{HostID: provider.LocalHostID, Path: "/work/demo.mov", Name: "demo.mov", Score: 0.75},
		{HostID: provider.LocalHostID, Path: "/Users/me/Applications/Notes.app", Name: "Notes.app", IsDir: true, Score: 0.65},
		{HostID: provider.LocalHostID, Path: "/work/readme.md", Name: "readme.md", Score: 0.88},
		{HostID: provider.LocalHostID, Path: "/work/src", Name: "src", IsDir: true, Score: 0.60},
	}

	media, apps, others := PartitionCategorized(mediaIn, appIn, generalIn, "darwin", 16, 16, 24)
	if len(media) != 3 {
		t.Fatalf("expected 3 deduplicated media hits, got %d: %+v", len(media), media)
	}
	if media[0].MediaKind != MediaImage || media[1].MediaKind != MediaVideo || media[2].MediaKind != MediaVideo {
		t.Fatalf("unexpected media kinds: %+v", media)
	}
	if len(apps) != 2 {
		t.Fatalf("expected 2 deduplicated app hits, got %d: %+v", len(apps), apps)
	}
	if len(others) != 2 {
		t.Fatalf("expected 2 non-media/non-app hits, got %d: %+v", len(others), others)
	}
	for _, h := range others {
		if h.Category != CategoryOther {
			t.Fatalf("expected CategoryOther, got %+v", h)
		}
	}
}

func TestInstalledAppDiscoveryAcrossPlatforms(t *testing.T) {
	tmp := t.TempDir()

	// macOS .app bundle discovery with custom localized name resolver.
	macDir := filepath.Join(tmp, "mac")
	safariApp := filepath.Join(macDir, "Safari.app")
	if err := os.MkdirAll(filepath.Join(safariApp, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Nested app inside Utilities (depth 1).
	termApp := filepath.Join(macDir, "Utilities", "Terminal.app")
	if err := os.MkdirAll(filepath.Join(termApp, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	macApps := scanAppDirs([]string{macDir}, "darwin", "zh-CN", func(p, lang string) string {
		if filepath.Base(p) == "Terminal.app" && lang == "zh-CN" {
			return "终端"
		}
		return ""
	})
	if len(macApps) != 2 {
		t.Fatalf("expected 2 macOS apps, got %d: %+v", len(macApps), macApps)
	}
	foundLocalized := false
	for _, app := range macApps {
		if app.DisplayName == "终端" {
			foundLocalized = true
			if !containsFold(app.Aliases, "Terminal") {
				t.Fatalf("expected English bundle alias for localized macOS app, got %+v", app.Aliases)
			}
		}
	}
	if !foundLocalized {
		t.Fatalf("expected localized macOS app '终端', got %+v", macApps)
	}

	// Linux .desktop discovery with localized Name[zh_CN] and NoDisplay filtering.
	linuxDir := filepath.Join(tmp, "linux")
	if err := os.MkdirAll(linuxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	desktopVisible := "[Desktop Entry]\nType=Application\nName=Firefox\nName[zh_CN]=火狐浏览器\nGenericName=Web Browser\n"
	desktopHidden := "[Desktop Entry]\nType=Application\nName=Helper\nNoDisplay=true\n"
	if err := os.WriteFile(filepath.Join(linuxDir, "firefox.desktop"), []byte(desktopVisible), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linuxDir, "helper.desktop"), []byte(desktopHidden), 0o644); err != nil {
		t.Fatal(err)
	}
	linuxApps := scanAppDirs([]string{linuxDir}, "linux", "zh-CN", nil)
	if len(linuxApps) != 1 || linuxApps[0].DisplayName != "火狐浏览器" {
		t.Fatalf("expected 1 localized Linux app, got %+v", linuxApps)
	}
	if !containsFold(linuxApps[0].Aliases, "Firefox") {
		t.Fatalf("expected fallback English alias 'Firefox', got %+v", linuxApps[0].Aliases)
	}

	// Windows Start Menu discovery skipping uninstallers.
	winDir := filepath.Join(tmp, "win")
	if err := os.MkdirAll(winDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Slack.lnk", "Uninstall Slack.lnk", "Code.exe"} {
		if err := os.WriteFile(filepath.Join(winDir, name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	winApps := scanAppDirs([]string{winDir}, "windows", "en", nil)
	if len(winApps) != 2 {
		t.Fatalf("expected 2 Windows apps (skipping uninstallers), got %+v", winApps)
	}
}

func TestCategorizedQueryScopeIsolationAndEmptyState(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	photo := filepath.Join(tmp, "zzsunset99.jpg")
	video := filepath.Join(tmp, "clip.mp4")
	doc := filepath.Join(tmp, "notes.txt")
	subDir := filepath.Join(tmp, "docs")
	for _, f := range []string{photo, video, doc} {
		if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var recs []store.FileRecord
	for _, p := range []string{photo, video, doc, subDir} {
		info, _ := os.Stat(p)
		recs = append(recs, store.FileRecord{
			HostID:    string(provider.LocalHostID),
			Path:      p,
			Name:      info.Name(),
			IsDir:     info.IsDir(),
			Size:      info.Size(),
			ModTimeNs: info.ModTime().UnixNano(),
		})
	}
	if err := st.UpsertFiles(context.Background(), recs); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{photo, video, doc, subDir} {
		if err := st.RecordVisit(context.Background(), string(provider.LocalHostID), p); err != nil {
			t.Fatal(err)
		}
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	eng := New(st)
	eng.SetRegistry(reg)
	eng.SetAppDiscoverFn(func(lang string) []InstalledApp {
		return []InstalledApp{
			{Path: "/Applications/Safari.app", Name: "Safari.app", DisplayName: "Safari", Aliases: []string{"Safari"}, IsDir: true},
			{Path: "/Applications/Terminal.app", Name: "Terminal.app", DisplayName: "终端", Aliases: []string{"终端", "Terminal"}, IsDir: true},
		}
	})

	// 1. Empty query in ModeAll returns all 3 buckets (media, apps, others).
	res := eng.Query(context.Background(), Request{
		HostID:      provider.LocalHostID,
		Query:       "",
		Categorized: true,
		Platform:    "darwin",
		Lang:        "zh-CN",
	}, nil)
	if len(res.Media) != 2 {
		t.Fatalf("expected 2 media hits in empty categorized query, got %+v", res.Media)
	}
	if len(res.Apps) != 2 {
		t.Fatalf("expected 2 installed apps in empty categorized query, got %+v", res.Apps)
	}
	if len(res.Others) != 2 {
		t.Fatalf("expected 2 other hits (notes.txt + docs), got %+v", res.Others)
	}

	// 2. Prefix "/" (dirs only) MUST NOT inject system installed apps.
	dirRes := eng.Query(context.Background(), Request{
		HostID:      provider.LocalHostID,
		Query:       "/",
		Categorized: true,
		Platform:    "darwin",
	}, nil)
	if len(dirRes.Apps) != 0 {
		t.Fatalf("expected no installed apps injected in '/' dirs-only mode, got %+v", dirRes.Apps)
	}

	// 3. Tab subdirectory scan MUST NOT inject system installed apps.
	subRes := eng.Query(context.Background(), Request{
		HostID:      provider.LocalHostID,
		Directory:   tmp,
		Query:       "zzsunset99",
		Categorized: true,
		Platform:    "darwin",
	}, nil)
	if len(subRes.Apps) != 0 {
		t.Fatalf("expected no installed apps injected in subdirectory scan mode, got %+v", subRes.Apps)
	}
	if len(subRes.Media) != 1 || subRes.Media[0].Name != "zzsunset99.jpg" {
		t.Fatalf("expected zzsunset99.jpg in subdirectory scan media bucket, got %+v", subRes.Media)
	}
}
