package pdfnative

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareFontStageAndConfigFontDirs(t *testing.T) {
	custom := t.TempDir()
	// A dummy font filename is enough for the staging tree; PDFium is not
	// invoked on it in this test.
	if err := os.WriteFile(filepath.Join(custom, "custom-font.ttf"), []byte("not-a-real-font"), 0o644); err != nil {
		t.Fatal(err)
	}
	shareDir, cleanup, err := prepareFontStage([]string{custom, filepath.Join(custom, "does-not-exist")})
	if err != nil {
		t.Fatalf("prepareFontStage: %v", err)
	}
	stageRoot := filepath.Dir(shareDir)
	defer cleanup()

	fontsDir := filepath.Join(shareDir, "fonts")
	entries, err := os.ReadDir(fontsDir)
	if err != nil {
		t.Fatalf("ReadDir staged fonts: %v", err)
	}
	found := false
	for _, ent := range entries {
		target := filepath.Join(fontsDir, ent.Name())
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			// Hard-link/copy fallback is also acceptable.
			continue
		}
		if resolved == custom {
			found = true
			break
		}
		// Fallback layout links individual font files.
		if _, err := os.Stat(filepath.Join(target, "custom-font.ttf")); err == nil {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("custom font dir %q not linked into staging tree %q", custom, fontsDir)
	}

	cleanup()
	if _, err := os.Stat(stageRoot); !os.IsNotExist(err) {
		t.Errorf("cleanup did not remove staging root %q: %v", stageRoot, err)
	}

	e, err := New(Config{FontDirs: []string{custom}})
	if err != nil {
		t.Fatalf("New with FontDirs: %v", err)
	}
	stage := e.stageRoot
	if stage == "" {
		t.Error("engine has empty stageRoot")
	}
	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Errorf("engine stage root %q still exists after Close: %v", stage, err)
	}
}
