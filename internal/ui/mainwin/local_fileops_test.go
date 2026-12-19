package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func findFilteredEntry(t *testing.T, app *App, name string) provider.Entry {
	t.Helper()
	app.reloadVisibleTabs()
	for _, e := range app.curTab().Filtered {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("entry %q not found in current tab", name)
	return provider.Entry{}
}

func TestPasteConflictUnifiedDialogAndUndo(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	for name, body := range map[string]string{"a.txt": "new-a", "b.txt": "new-b", "c.txt": "new-c"} {
		_ = os.WriteFile(filepath.Join(srcDir, name), []byte(body), 0o644)
		_ = os.WriteFile(filepath.Join(dstDir, name), []byte("old-"+strings.TrimSuffix(name, ".txt")), 0o644)
	}
	app, _, _ := newTabMoveTestApp(t, dstDir, i18n.LangEN)
	app.ensureClipboard().Set([]fileops.ClipboardItem{
		{HostID: provider.LocalHostID, Path: filepath.Join(srcDir, "a.txt"), Name: "a.txt"},
		{HostID: provider.LocalHostID, Path: filepath.Join(srcDir, "b.txt"), Name: "b.txt"},
		{HostID: provider.LocalHostID, Path: filepath.Join(srcDir, "c.txt"), Name: "c.txt"},
	}, false)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Cancel leaves all existing files untouched and starts no copy.
	app.pasteClipboardInDir(app.curTab(), dstDir)
	tt.Frame()
	if !app.moveConflictOpen || !tt.HasText("Name Conflict") || !tt.HasText("1 of 3 conflicts") {
		t.Fatalf("expected unified conflict dialog for paste, open=%v", app.moveConflictOpen)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if app.moveConflictOpen {
		t.Fatal("conflict dialog should close after Cancel")
	}
	waitLocalJobsForTest(t, app)
	if got, _ := os.ReadFile(filepath.Join(dstDir, "a.txt")); string(got) != "old-a" {
		t.Fatalf("cancel changed destination: %q", got)
	}

	// 2. Mixed choices: a=Overwrite, b=Keep Both, c=Skip.
	app.pasteClipboardInDir(app.curTab(), dstDir)
	tt.Frame()
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2 of 3 conflicts") {
		t.Fatalf("expected second conflict indicator")
	}
	if err := tt.Click("Keep Both (Rename)"); err != nil {
		t.Fatalf("click Keep Both: %v", err)
	}
	tt.Frame()
	if !tt.HasText("3 of 3 conflicts") {
		t.Fatalf("expected third conflict indicator")
	}
	if err := tt.Click("Skip"); err != nil {
		t.Fatalf("click Skip: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()
	if got, _ := os.ReadFile(filepath.Join(dstDir, "a.txt")); string(got) != "new-a" {
		t.Fatalf("overwritten a.txt = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dstDir, "b.txt")); string(got) != "old-b" {
		t.Fatalf("keep-both changed original b.txt = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dstDir, "b copy.txt")); string(got) != "new-b" {
		t.Fatalf("keep-both copy = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dstDir, "c.txt")); string(got) != "old-c" {
		t.Fatalf("skipped c.txt changed = %q", got)
	}
	// Single undo restores old a.txt and removes b copy.txt.
	if _, err := app.eng.FileOps.Undo(context.Background()); err != nil {
		t.Fatalf("undo paste: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dstDir, "a.txt")); string(got) != "old-a" {
		t.Fatalf("undo did not restore a.txt: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dstDir, "b.txt")); string(got) != "old-b" {
		t.Fatalf("undo changed b.txt: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "b copy.txt")); !os.IsNotExist(err) {
		t.Fatalf("undo should remove b copy.txt: %v", err)
	}

	// 3. Apply to all + Overwrite.
	app.pasteClipboardInDir(app.curTab(), dstDir)
	tt.Frame()
	if err := tt.Click("Apply to all remaining conflicts"); err != nil {
		t.Fatalf("click Apply to all: %v", err)
	}
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite apply-all: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()
	for name, want := range map[string]string{"a.txt": "new-a", "b.txt": "new-b", "c.txt": "new-c"} {
		if got, _ := os.ReadFile(filepath.Join(dstDir, name)); string(got) != want {
			t.Fatalf("apply-all overwrite %s = %q, want %q", name, got, want)
		}
	}
}

func TestExternalOSDropConflictUsesUnifiedDialog(t *testing.T) {
	tmp := t.TempDir()
	dstDir := filepath.Join(tmp, "dst")
	extDir := filepath.Join(tmp, "ext")
	_ = os.MkdirAll(dstDir, 0o755)
	_ = os.MkdirAll(extDir, 0o755)
	existing := filepath.Join(dstDir, "from_finder.txt")
	external := filepath.Join(extDir, "from_finder.txt")
	_ = os.WriteFile(existing, []byte("old"), 0o644)
	_ = os.WriteFile(external, []byte("new"), 0o644)

	app, _, _ := newTabMoveTestApp(t, dstDir, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	app.handleExternalOSDrop(app.curTab(), []string{external})
	tt.Frame()
	if !app.moveConflictOpen || !tt.HasText("Name Conflict") {
		t.Fatal("external drop conflict must open the unified conflict dialog")
	}
	if got, _ := os.ReadFile(existing); string(got) != "old" {
		t.Fatalf("external drop overwrote before decision: %q", got)
	}
	if err := tt.Click("Skip"); err != nil {
		t.Fatalf("click Skip: %v", err)
	}
	waitLocalJobsForTest(t, app)
	if got, _ := os.ReadFile(existing); string(got) != "old" {
		t.Fatalf("skipped external drop changed target: %q", got)
	}

	app.handleExternalOSDrop(app.curTab(), []string{external})
	tt.Frame()
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite: %v", err)
	}
	waitLocalJobsForTest(t, app)
	if got, _ := os.ReadFile(existing); string(got) != "new" {
		t.Fatalf("overwritten external import = %q", got)
	}
	if got, _ := os.ReadFile(external); string(got) != "new" {
		t.Fatalf("external source should remain after import: %q", got)
	}
	if _, err := app.eng.FileOps.Undo(context.Background()); err != nil {
		t.Fatalf("undo external import: %v", err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "old" {
		t.Fatalf("undo did not restore existing target: %q", got)
	}
}

func TestRenameConflictFileAndFolderUnifiedDialog(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "a.txt"), []byte("source-a"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "existing.txt"), []byte("old-existing"), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, "folderSrc"), 0o755)
	_ = os.MkdirAll(filepath.Join(tmp, "folderDst"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "folderSrc", "x.txt"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "folderDst", "y.txt"), []byte("y"), 0o644)

	app, _, _ := newTabMoveTestApp(t, tmp, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Rename conflict opens dialog and Cancel keeps both items intact.
	app.openRenameDialog(app.curTab(), findFilteredEntry(t, app, "a.txt"))
	app.dialogInput = "existing.txt"
	app.submitDialog()
	tt.Frame()
	if !app.moveConflictOpen || !tt.HasText("Name Conflict") {
		t.Fatal("rename onto existing file must open the conflict dialog")
	}
	if got, _ := os.ReadFile(filepath.Join(tmp, "a.txt")); string(got) != "source-a" {
		t.Fatalf("source changed before decision: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(tmp, "existing.txt")); string(got) != "old-existing" {
		t.Fatalf("existing target overwritten before decision: %q", got)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if app.moveConflictOpen {
		t.Fatal("rename conflict dialog should close")
	}
	if got, _ := os.ReadFile(filepath.Join(tmp, "existing.txt")); string(got) != "old-existing" {
		t.Fatalf("cancel changed target: %q", got)
	}

	// 2. Keep Both renames the incoming source to a unique name.
	app.openRenameDialog(app.curTab(), findFilteredEntry(t, app, "a.txt"))
	app.dialogInput = "existing.txt"
	app.submitDialog()
	tt.Frame()
	if err := tt.Click("Keep Both (Rename)"); err != nil {
		t.Fatalf("click Keep Both: %v", err)
	}
	tt.Frame()
	if got, _ := os.ReadFile(filepath.Join(tmp, "existing.txt")); string(got) != "old-existing" {
		t.Fatalf("keep-both modified target: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(tmp, "existing copy.txt")); string(got) != "source-a" {
		t.Fatalf("keep-both renamed source = %q", got)
	}
	if _, err := os.Stat(filepath.Join(tmp, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("source still at original path")
	}

	// 3. Folder rename onto existing folder -> Overwrite replaces and Undo restores.
	app.openRenameDialog(app.curTab(), findFilteredEntry(t, app, "folderSrc"))
	app.dialogInput = "folderDst"
	app.submitDialog()
	tt.Frame()
	if !app.moveConflictOpen {
		t.Fatal("folder rename onto existing folder must open conflict dialog")
	}
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite folder: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "folderDst", "x.txt")); err != nil {
		t.Fatalf("overwritten folder missing source content: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "folderDst", "y.txt")); !os.IsNotExist(err) {
		t.Fatalf("overwrite should replace existing folder contents")
	}
	if _, err := os.Stat(filepath.Join(tmp, "folderSrc")); !os.IsNotExist(err) {
		t.Fatalf("source folder should be moved away")
	}
	if _, err := app.eng.FileOps.Undo(context.Background()); err != nil {
		t.Fatalf("undo folder rename overwrite: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "folderSrc", "x.txt")); err != nil {
		t.Fatalf("undo did not restore source folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "folderDst", "y.txt")); err != nil {
		t.Fatalf("undo did not restore replaced folder: %v", err)
	}
}

func TestLocalJobProgressUIAndPauseCancel(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	payload := strings.Repeat("q", 16<<20)
	src := filepath.Join(srcDir, "big.bin")
	_ = os.WriteFile(src, []byte(payload), 0o644)
	app, eng, _ := newTabMoveTestApp(t, dstDir, i18n.LangEN)
	app.ensureClipboard().Set([]fileops.ClipboardItem{{HostID: provider.LocalHostID, Path: src, Name: "big.bin"}}, false)
	app.pasteClipboardInDir(app.curTab(), dstDir)
	// Find the job created by paste.
	var jobID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		jobs := eng.FileOps.Jobs()
		if len(jobs) > 0 {
			jobID = jobs[0].ID
			break
		}
		time.Sleep(time.Millisecond)
	}
	if jobID == "" {
		t.Fatal("paste did not create a local job")
	}
	_ = eng.FileOps.PauseJob(jobID)
	pauseDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(pauseDeadline) {
		jv, _ := eng.FileOps.Job(jobID)
		if jv.Status == fileops.JobPaused || jv.Status == fileops.JobCompleted {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	jv, _ := eng.FileOps.Job(jobID)
	if jv.Status == fileops.JobCompleted {
		waitLocalJobsForTest(t, app)
	} else {
		app.openTransfersSettings()
		tt := ui.NewTester(app.View, 1280, 800)
		tt.Frame()
		if !tt.HasText("Local File Operations") || !tt.HasText("Copy 1 item(s)") || !tt.HasText("Paused") {
			t.Fatalf("expected local job progress UI, texts=%v", tt.Texts())
		}
		if err := eng.FileOps.CancelJob(jobID); err != nil {
			t.Fatal(err)
		}
		waitLocalJobsForTest(t, app)
		jv, _ = eng.FileOps.Job(jobID)
		if jv.Status != fileops.JobCanceled {
			t.Fatalf("job status after cancel = %s", jv.Status)
		}
		if _, err := os.Lstat(filepath.Join(dstDir, "big.bin")); !os.IsNotExist(err) {
			t.Fatalf("canceled copy left partial destination: %v", err)
		}
	}
}
