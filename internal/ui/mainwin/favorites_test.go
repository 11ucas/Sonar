package mainwin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestParseXDGUserDirs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "user")
	content := `
# Standard XDG user-dirs.dirs
XDG_DESKTOP_DIR="$HOME/桌面"
XDG_DOWNLOAD_DIR="${HOME}/My Downloads"
export XDG_DOCUMENTS_DIR="$HOME/Work \"Docs\""
XDG_PICTURES_DIR="Photos"
XDG_MUSIC_DIR="$HOME"
XDG_VIDEOS_DIR="$HOME/"
`
	got := parseXDGUserDirs(content, home)

	if got["XDG_DESKTOP_DIR"] != filepath.Join(home, "桌面") {
		t.Fatalf("unexpected desktop dir: %q", got["XDG_DESKTOP_DIR"])
	}
	if got["XDG_DOWNLOAD_DIR"] != filepath.Join(home, "My Downloads") {
		t.Fatalf("unexpected download dir: %q", got["XDG_DOWNLOAD_DIR"])
	}
	if got["XDG_DOCUMENTS_DIR"] != filepath.Join(home, `Work "Docs"`) {
		t.Fatalf("unexpected documents dir: %q", got["XDG_DOCUMENTS_DIR"])
	}
	if got["XDG_PICTURES_DIR"] != filepath.Join(home, "Photos") {
		t.Fatalf("unexpected pictures dir: %q", got["XDG_PICTURES_DIR"])
	}
	if _, ok := got["XDG_MUSIC_DIR"]; ok {
		t.Fatalf("expected XDG_MUSIC_DIR=$HOME to be ignored as disabled, got %q", got["XDG_MUSIC_DIR"])
	}
	if _, ok := got["XDG_VIDEOS_DIR"]; ok {
		t.Fatalf("expected XDG_VIDEOS_DIR=$HOME/ to be ignored as disabled, got %q", got["XDG_VIDEOS_DIR"])
	}
}

func TestMaterializeFavoritesDeduplication(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "projects")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(root, "not-a-dir.txt")
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Symlink pointing to the same physical directory simulates case-insensitive / alias duplicates.
	aliasDir := filepath.Join(root, "Projects")
	symlinkCreated := os.Symlink(projDir, aliasDir) == nil

	cands := []favoriteCandidate{
		{Kind: FavKindHome, Label: "Home", Path: root},
		{Kind: FavKindHome, Label: "Home", Path: root + string(filepath.Separator)},
		{Kind: FavKindProjects, Label: "Projects", Path: projDir},
		{Kind: FavKindProjects, Label: "Projects", Path: aliasDir},
		{Kind: FavKindCustom, Label: "File", Path: filePath},
		{Kind: FavKindCustom, Label: "Missing", Path: filepath.Join(root, "does-not-exist")},
	}

	items := materializeFavorites(cands, true)
	expectedCount := 2
	if !symlinkCreated {
		// If symlink creation failed (e.g. restricted env), aliasDir doesn't exist so still 2.
		expectedCount = 2
	}
	if len(items) != expectedCount {
		t.Fatalf("expected %d deduplicated items, got %d: %+v", expectedCount, len(items), items)
	}
	if items[0].Kind != FavKindHome || items[0].Path != filepath.Clean(root) {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1].Kind != FavKindProjects || items[1].Path != filepath.Clean(projDir) {
		t.Fatalf("unexpected second item: %+v", items[1])
	}
}

func TestLinuxXDGDefaultFavorites(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux XDG user-dirs.dirs test")
	}

	home := t.TempDir()
	xdgCfg := filepath.Join(home, ".config")
	if err := os.MkdirAll(xdgCfg, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", xdgCfg)

	zhDesktop := filepath.Join(home, "桌面")
	zhDownloads := filepath.Join(home, "下载")
	zhDocs := filepath.Join(home, "文档")
	zhPics := filepath.Join(home, "图片")
	for _, d := range []string{zhDesktop, zhDownloads, zhDocs, zhPics} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	xdgContent := "XDG_DESKTOP_DIR=\"$HOME/桌面\"\n" +
		"XDG_DOWNLOAD_DIR=\"$HOME/下载\"\n" +
		"XDG_DOCUMENTS_DIR=\"$HOME/文档\"\n" +
		"XDG_PICTURES_DIR=\"$HOME/图片\"\n"
	if err := os.WriteFile(filepath.Join(xdgCfg, "user-dirs.dirs"), []byte(xdgContent), 0o644); err != nil {
		t.Fatal(err)
	}

	items := resolveFavorites(home, favoritesSnapshot{})
	byKind := make(map[string]favoriteItem, len(items))
	for _, it := range items {
		byKind[it.Kind] = it
	}

	for kind, wantPath := range map[string]string{
		FavKindHome:      home,
		FavKindDesktop:   zhDesktop,
		FavKindDownloads: zhDownloads,
		FavKindDocuments: zhDocs,
		FavKindPictures:  zhPics,
	} {
		it, ok := byKind[kind]
		if !ok {
			t.Fatalf("expected kind %q in resolved favorites, got %+v", kind, items)
		}
		if it.Path != filepath.Clean(wantPath) {
			t.Fatalf("kind %q path = %q, want %q", kind, it.Path, wantPath)
		}
	}
}

func TestFavoritesCustomCRUDAndMultiWindowSync(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	docsDir := filepath.Join(home, "Documents")
	customA := filepath.Join(root, "workspace-a")
	customB := filepath.Join(root, "workspace-b")
	for _, d := range []string{docsDir, customA, customB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewAppForHost(eng, provider.LocalHostID, root)
	defer app.Close()
	app.homeDir = home
	app.rebuildFavoritesFromConfig()

	peer := NewAppForHost(eng, provider.LocalHostID, root)
	defer peer.Close()
	peer.homeDir = home
	peer.rebuildFavoritesFromConfig()

	app.SetOnPrefsChanged(func() { peer.SyncFromConfig() })

	// 1. Add custom folders -> initializes config and syncs to peer.
	if !app.addFavorite(customA) {
		t.Fatalf("expected addFavorite(customA) to succeed")
	}
	if !eng.Config.FavoritesInitialized {
		t.Fatalf("expected FavoritesInitialized=true after addFavorite")
	}
	if app.addFavorite(customA) {
		t.Fatalf("expected duplicate addFavorite(customA) to return false")
	}
	if !app.addFavorite(customB) {
		t.Fatalf("expected addFavorite(customB) to succeed")
	}
	if !peer.isFavoritePath(customA) || !peer.isFavoritePath(customB) {
		t.Fatalf("expected peer window to sync added favorites")
	}

	// 2. Move customB up above customA.
	idxBefore := -1
	for i, fav := range app.favorites {
		if sameDirPath(fav.Path, customB) {
			idxBefore = i
		}
	}
	if idxBefore <= 0 {
		t.Fatalf("expected customB after index 0, got %d", idxBefore)
	}
	if !app.moveFavorite(customB, -1) {
		t.Fatalf("expected moveFavorite up to succeed")
	}
	if !sameDirPath(app.favorites[idxBefore-1].Path, customB) {
		t.Fatalf("expected customB moved to index %d, got %+v", idxBefore-1, app.favorites)
	}

	// 3. Remove every favorite -> stays empty even after rebuild, and renders empty state.
	for len(app.favorites) > 0 {
		if !app.removeFavorite(app.favorites[0].Path) {
			t.Fatalf("expected removeFavorite to succeed")
		}
	}
	app.rebuildFavoritesFromConfig()
	if len(app.favorites) != 0 {
		t.Fatalf("expected empty favorites to remain empty when initialized, got %+v", app.favorites)
	}
	if len(peer.favorites) != 0 {
		t.Fatalf("expected peer favorites to sync empty state, got %+v", peer.favorites)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("No favorites") {
		t.Fatalf("expected empty favorites fallback UI to render on Onboarding")
	}

	// 4. Re-adding Documents infers built-in kind "documents".
	if !app.addFavorite(docsDir) {
		t.Fatalf("expected re-adding docsDir to succeed")
	}
	if len(app.favorites) != 1 || app.favorites[0].Kind != FavKindDocuments {
		t.Fatalf("expected inferred kind %q for docsDir, got %+v", FavKindDocuments, app.favorites)
	}

	// 5. Reset defaults clears FavoritesInitialized and restores default items.
	app.resetDefaultFavorites()
	if eng.Config.FavoritesInitialized {
		t.Fatalf("expected FavoritesInitialized=false after reset")
	}
	if !app.isFavoritePath(home) || app.isFavoritePath(customA) {
		t.Fatalf("expected defaults restored after reset, got %+v", app.favorites)
	}
}

func TestFavoritesPlatformLabelsUI(t *testing.T) {
	root := t.TempDir()
	docsDir := filepath.Join(root, "Documents")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{
		{Path: docsDir, Kind: FavKindDocuments},
	}
	cfg.IndexRoots = []string{root}

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewAppForHost(eng, provider.LocalHostID, root)
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	app.SetChromePlatform("darwin")
	tt.Frame()
	if !tt.HasText("文稿") {
		t.Fatalf("expected macOS ZH Onboarding favorites to render '文稿'")
	}

	app.SetChromePlatform("windows")
	tt.Frame()
	if !tt.HasText("文档") {
		t.Fatalf("expected Windows ZH sidebar to render '文档'")
	}

	app.SetChromePlatform("linux")
	tt.Frame()
	if !tt.HasText("文档") {
		t.Fatalf("expected Linux ZH sidebar to render '文档'")
	}
}
