//go:build e2e

package e2e_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func resolveSonarBinary(t *testing.T) string {
	t.Helper()
	if bin := strings.TrimSpace(os.Getenv("SONAR_E2E_BINARY")); bin != "" {
		if _, err := os.Stat(bin); err != nil {
			t.Fatalf("SONAR_E2E_BINARY=%q does not exist: %v", bin, err)
		}
		return bin
	}

	name := "sonar"
	if runtime.GOOS == "windows" {
		name = "sonar.exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/sonar")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build sonar binary failed: %v\n%s", err, string(out))
	}
	return bin
}

// TestE2EBinaryCLI verifies the compiled sonar executable runs cleanly on Linux, macOS, and Windows.
func TestE2EBinaryCLI(t *testing.T) {
	bin := resolveSonarBinary(t)

	for _, args := range [][]string{{"--version"}, {"--help"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := exec.CommandContext(ctx, bin, args...)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("sonar %v failed: %v\n%s", args, err, string(out))
		}
		if strings.TrimSpace(string(out)) == "" {
			t.Fatalf("sonar %v produced empty output", args)
		}
	}
}

// TestE2EEngineIndexSearchAndFileOps verifies real on-disk indexing, full-text search, and file mutations.
func TestE2EEngineIndexSearchAndFileOps(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dataDir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(filepath.Join(dataDir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(dataDir, "notes", "release_checklist.md")
	if err := os.WriteFile(docPath, []byte("# Release Checklist\nverify cross-platform e2e pipeline\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{dataDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(root, "sonar.db"),
		IdentityDir:    filepath.Join(root, "identity"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(ctx)
	if err := eng.Search.Reload(ctx); err != nil {
		t.Fatal(err)
	}

	hits := eng.Search.Search(ctx, "release_checklist", 10)
	if len(hits) == 0 || !strings.Contains(hits[0].Path, "release_checklist.md") {
		t.Fatalf("expected release_checklist.md in search hits, got %+v", hits)
	}

	// Verify local provider file mutation end-to-end on real disk.
	localFS := eng.Registry.Local()
	renamedPath := filepath.Join(dataDir, "notes", "release_checklist_v2.md")
	if err := localFS.Rename(ctx, docPath, renamedPath); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if _, err := os.Stat(renamedPath); err != nil {
		t.Fatalf("expected renamed file on disk: %v", err)
	}
}

// TestE2EDaemonPairingAndRemoteTransfer verifies live mTLS pairing, remote browse, and file read/write.
func TestE2EDaemonPairingAndRemoteTransfer(t *testing.T) {
	ctx := context.Background()
	remoteRoot := t.TempDir()
	remoteFiles := filepath.Join(remoteRoot, "shared")
	if err := os.MkdirAll(remoteFiles, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(remoteFiles, "hello.txt")
	wantContent := "sonar cross-platform e2e payload"
	if err := os.WriteFile(sampleFile, []byte(wantContent), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteFiles}
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         filepath.Join(remoteRoot, "remote.db"),
		IdentityDir:    filepath.Join(remoteRoot, "remote-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()
	remoteEng.Indexer.ScanAll(ctx)
	_ = remoteEng.Search.Reload(ctx)

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "e2e-host",
		LocalFS:     remoteEng.Registry.Local(),
		Store:       remoteEng.Store,
		Search:      remoteEng.Search,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	clientRoot := t.TempDir()
	clientCfg := config.Default()
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         filepath.Join(clientRoot, "client.db"),
		IdentityDir:    filepath.Join(clientRoot, "client-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()

	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dp, err := clientEng.PairAndAddDaemon(ctx, "e2e-host", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pair daemon failed: %v", err)
	}

	entries, err := dp.ListDir(ctx, remoteFiles)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("unexpected remote ListDir: entries=%+v err=%v", entries, err)
	}

	rc, _, err := dp.OpenRead(ctx, sampleFile, provider.ReadRange{})
	if err != nil {
		t.Fatalf("remote OpenRead failed: %v", err)
	}
	gotBytes, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read remote content failed: %v", err)
	}
	if string(gotBytes) != wantContent {
		t.Fatalf("remote file content = %q, want %q", string(gotBytes), wantContent)
	}
}

// TestE2EMainWindowCoreWorkflows runs headless end-to-end UI interactions on a real OS workspace.
func TestE2EMainWindowCoreWorkflows(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "alpha.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "readme.md"), []byte("# Sonar E2E\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := mainwin.NewApp(eng, root)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("alpha.go") || !tt.HasText("readme.md") || !tt.HasText("docs") {
		t.Fatalf("expected rendered UI to show alpha.go, readme.md, and docs")
	}

	// Switch view modes: Grid (Cmd+2), Tree (Cmd+3), List (Cmd+1).
	for _, key := range []ui.Key{ui.Key2, ui.Key3, ui.Key1} {
		tt.Key(ui.Cmd, key)
		tt.Frame()
		if !tt.HasText("alpha.go") {
			t.Fatalf("expected alpha.go to remain visible after view switch key=%v", key)
		}
	}

	// Gallery (Cmd+4): two-column layout with filmstrip navigation and instant preview/metadata.
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Gallery filmstrip"); !ok {
		t.Fatal("expected gallery filmstrip after Cmd+4")
	}
	tt.Key(0, ui.KeyRight) // docs -> alpha.go
	tt.Frame()
	if !tt.HasText("package main") {
		t.Fatalf("expected gallery preview to render alpha.go, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyRight) // alpha.go -> readme.md
	tt.Frame()
	if !tt.HasText("# Sonar E2E") {
		t.Fatalf("expected gallery preview to update to readme.md, texts=%v", tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Frame()
	if !tt.HasText("2 items selected") {
		t.Fatalf("expected multi-select metadata summary, texts=%v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if !tt.HasText("alpha.go") {
		t.Fatal("expected list view to remain functional after leaving gallery")
	}

	// Empty-state fallback: filtering with no matches shows the icon + copy block.
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("no-such-file")
	tt.Frame()
	if !tt.HasText("No matches in this directory") || !tt.HasText("Try a different keyword, or clear the filter") {
		t.Fatalf("expected filtered empty-state fallback copy, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("alpha.go") {
		t.Fatal("expected Escape to restore entries after empty-state fallback")
	}
}

// TestE2ESonarSpaceWorkflow verifies the cross-platform staging-space path:
// adding references, grouped rendering, copying without touching the source,
// archiving into a real managed file, and moving/removing staged entries.
func TestE2ESonarSpaceWorkflow(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcFile := filepath.Join(srcDir, "space-note.txt")
	if err := os.WriteFile(srcFile, []byte("sonar space payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{srcDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        filepath.Join(root, "identity"),
		UserPluginsDir:     filepath.Join(root, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	added, err := eng.Space.AddRefs(ctx, []spacepkg.Ref{{HostID: provider.LocalHostID, Path: srcFile, Name: "space-note.txt"}})
	if err != nil || len(added.Added) != 1 {
		t.Fatalf("AddRefs: added=%d err=%v", len(added.Added), err)
	}
	if dup, err := eng.Space.AddRefs(ctx, []spacepkg.Ref{{HostID: provider.LocalHostID, Path: srcFile, Name: "space-note.txt"}}); err != nil || len(dup.Added) != 0 || dup.Skipped != 1 {
		t.Fatalf("duplicate AddRefs should be idempotent: %+v %v", dup, err)
	}

	app := mainwin.NewApp(eng, root)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Space") {
		t.Fatal("sidebar should render the Sonar Space entry")
	}
	if err := tt.Click("Space"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Sonar Space is empty") {
		t.Fatal("staged item was not rendered in Sonar Space")
	}
	if !tt.HasText("space-note.txt") {
		t.Fatal("staged file name missing from Sonar Space view")
	}
	if err := tt.RightClick("space-note.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Copy", "Move to…", "Send to…", "Compress to Sonar Space", "Remove from Sonar Space", "Delete"} {
		if !tt.HasText(want) {
			t.Fatalf("Space context menu missing %q", want)
		}
	}

	items, err := eng.Space.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("Space.List: %+v %v", items, err)
	}

	destDir := filepath.Join(root, "dest")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := eng.SpaceOps.CopyItems(ctx, items, provider.LocalHostID, destDir, transfer.ConflictRename)
	if err != nil || res.CompletedCount() != 1 {
		t.Fatalf("SpaceOps.CopyItems: %+v %v", res, err)
	}
	if got, err := os.ReadFile(filepath.Join(destDir, "space-note.txt")); err != nil || string(got) != "sonar space payload" {
		t.Fatalf("copied file content = %q, err=%v", string(got), err)
	}
	if _, err := os.Stat(srcFile); err != nil {
		t.Fatalf("copy must keep source file: %v", err)
	}
	if remaining, _ := eng.Space.List(ctx); len(remaining) != 1 {
		t.Fatalf("copy must keep staged item, got %d", len(remaining))
	}

	archive, err := eng.SpaceArchive.Archive(ctx, items, fileops.ArchiveFormatZip, spacepkg.ArchiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if archive.Kind != spacepkg.KindManaged {
		t.Fatalf("archive kind = %q, want managed", archive.Kind)
	}
	if info, err := os.Stat(archive.Path); err != nil || info.Size() == 0 {
		t.Fatalf("archive file missing: %v", err)
	}
	all, _ := eng.Space.List(ctx)
	if len(all) != 2 {
		t.Fatalf("staged after archive = %d, want 2", len(all))
	}

	moved, err := eng.SpaceOps.MoveItems(ctx, all, provider.LocalHostID, destDir, transfer.ConflictRename)
	if err != nil || moved.CompletedCount() != 2 {
		t.Fatalf("SpaceOps.MoveItems: %+v %v", moved, err)
	}
	if remaining, _ := eng.Space.List(ctx); len(remaining) != 0 {
		t.Fatalf("staged after move = %d, want 0", len(remaining))
	}
}

// TestE2EFileContextMenuLayout verifies the simplified file/folder context menu
// on the real app view: high-frequency actions stay flat, secondary actions move
// into Open In / More, and directory-level actions stay out of item menus.
func TestE2EFileContextMenuLayout(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "sample.txt")
	folderPath := filepath.Join(root, "docs")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        filepath.Join(root, "identity"),
		UserPluginsDir:     filepath.Join(root, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	topLabels := func(menu []string) []string {
		out := make([]string, 0, len(menu))
		for _, label := range menu {
			if label != "-" {
				out = append(out, label)
			}
		}
		return out
	}
	hasLabel := func(menu []string, want string) bool {
		for _, label := range menu {
			if label == want {
				return true
			}
		}
		return false
	}

	if err := tt.RightClick("sample.txt"); err != nil {
		t.Fatalf("right click sample.txt: %v", err)
	}
	tt.Frame()
	fileTop := topLabels(tt.Menu())
	if len(fileTop) > 10 {
		t.Fatalf("file context menu has %d top-level items, want <= 10: %v", len(fileTop), fileTop)
	}
	for _, want := range []string{"Open", "Open In", "More", "Move to Trash"} {
		if !hasLabel(fileTop, want) {
			t.Fatalf("file context menu missing %q: %v", want, fileTop)
		}
	}
	for _, unwanted := range []string{"Paste", "New Folder...", "New File...", "Copy Full Path", "Open in New Preview Tab"} {
		if hasLabel(fileTop, unwanted) {
			t.Fatalf("file context menu must not expose %q at top level: %v", unwanted, fileTop)
		}
	}
	if err := tt.ChooseMenuItem("More", "Copy Full Path"); err != nil {
		t.Fatalf("choose More -> Copy Full Path: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != filePath {
		t.Fatalf("copied path = %q, want %q", got, filePath)
	}

	if err := tt.RightClick("docs"); err != nil {
		t.Fatalf("right click docs: %v", err)
	}
	tt.Frame()
	folderTop := topLabels(tt.Menu())
	if len(folderTop) > 10 {
		t.Fatalf("folder context menu has %d top-level items, want <= 10: %v", len(folderTop), folderTop)
	}
	for _, want := range []string{"Open", "Open In", "More", "Move to Trash"} {
		if !hasLabel(folderTop, want) {
			t.Fatalf("folder context menu missing %q: %v", want, folderTop)
		}
	}
	for _, unwanted := range []string{"Paste", "New Folder...", "New File...", "Open With", "Open in New Tab"} {
		if hasLabel(folderTop, unwanted) {
			t.Fatalf("folder context menu must not expose %q at top level: %v", unwanted, folderTop)
		}
	}
	tt.CloseMenu()
	tt.Frame()
}

// TestE2EMultiColumnColumnsSplitWidthEvenly verifies list multi-column folders
// split the available file pane evenly instead of staying at the minimum width.
func TestE2EMultiColumnColumnsSplitWidthEvenly(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "docs", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "notes.md"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "deep.txt"), []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        filepath.Join(root, "identity"),
		UserPluginsDir:     filepath.Join(root, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if err := tt.Click("docs"); err != nil {
		t.Fatalf("click docs: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("sub"); err != nil {
		t.Fatalf("click sub: %v", err)
	}
	for step := 0; step < 8; step++ {
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
	}
	tt.Frame()

	for _, name := range []string{"docs", "sub", "deep.txt"} {
		if !tt.HasText(name) {
			t.Fatalf("expected %q to be visible in multi-column view", name)
		}
	}
	rootRect, _ := tt.Find("docs")
	subRect, _ := tt.Find("sub")
	leafRect, _ := tt.Find("deep.txt")
	gap1 := subRect.X - rootRect.X
	gap2 := leafRect.X - subRect.X
	if gap1 < 280 || gap2 < 280 {
		t.Fatalf("expected 3 columns to split the file pane evenly (gap1=%.1f gap2=%.1f), got rects root=%+v sub=%+v leaf=%+v",
			gap1, gap2, rootRect, subRect, leafRect)
	}
	if gap1-gap2 > 20 || gap2-gap1 > 20 {
		t.Fatalf("expected equal column spacing, got gap1=%.1f gap2=%.1f", gap1, gap2)
	}
}

// TestE2EMultiColumnTabTitleSyncsSelectedDirectory verifies the top tab title
// follows the directory of the currently selected item in multi-column view.
func TestE2EMultiColumnTabTitleSyncsSelectedDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "docs", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "deep.txt"), []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        filepath.Join(root, "identity"),
		UserPluginsDir:     filepath.Join(root, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	waitFrames := func() {
		for step := 0; step < 8; step++ {
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
		}
		tt.Frame()
	}
	assertTabTitle := func(want string) {
		t.Helper()
		if _, ok := tt.AccessByRole(ui.RoleGroup, want); !ok {
			t.Fatalf("expected tab title %q to be rendered", want)
		}
	}

	if err := tt.Click("docs"); err != nil {
		t.Fatalf("click docs: %v", err)
	}
	waitFrames()
	assertTabTitle("docs")

	if err := tt.Click("sub"); err != nil {
		t.Fatalf("click sub: %v", err)
	}
	waitFrames()
	assertTabTitle("sub")

	if err := tt.Click("deep.txt"); err != nil {
		t.Fatalf("click deep.txt: %v", err)
	}
	waitFrames()
	assertTabTitle("sub")
}

// TestE2ESonarConnectOnboardingConfirm verifies the Sonar Connect onboarding page and enable confirmation.
func TestE2ESonarConnectOnboardingConfirm(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	app := mainwin.NewApp(eng, root)
	defer app.Close()
	app.OpenSettingsModal(mainwin.SettingsTabConnect)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	const slogan = "Cross-device file management through the Sonar relay."
	const confirmMessage = "Devices on the same LAN connect directly without going through the relay. When a direct connection is unavailable, traffic is end-to-end encrypted and relayed through Sonar Connect, which never stores your file information."
	if !tt.HasText(slogan) || !tt.HasText("Enable") {
		t.Fatalf("expected Sonar Connect onboarding, got %v", tt.Texts())
	}
	if tt.HasText("Advanced") || tt.HasText("Deployment Password") {
		t.Fatal("advanced Sonar Connect settings must stay hidden")
	}
	clickButton := func(label string) {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing button %q", label)
		}
		tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		tt.Frame()
	}
	clickButton("Enable")
	for _, text := range []string{
		confirmMessage,
		"Device A",
		"Device B",
		"Connect Cloud",
		"End-to-end encrypted transfer",
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected the Sonar Connect enable confirmation to show %q", text)
		}
	}
	clickButton("Cancel")
	if tt.HasText(confirmMessage) || !tt.HasText(slogan) {
		t.Fatal("cancel should return to the onboarding page")
	}

	// The fixed app sidebar stays visible throughout Settings; clicking the
	// settings menu's "Back to app" row returns to the workspace content.
	if !tt.HasText("Home") {
		t.Fatal("expected the fixed app sidebar to remain visible while Settings is open")
	}
	clickButton("Back to app")
	tt.Advance(320 * time.Millisecond)
	if !tt.HasText("Settings") || tt.HasText(slogan) {
		t.Fatal("expected workspace content and the sidebar Settings button after closing Settings page")
	}
}
