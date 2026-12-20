package gitops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func TestInspectChangesStatusesAndDiff(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	// Make a longer file so we get separated hunks after edits.
	long := make([]byte, 0, 512)
	for i := 1; i <= 30; i++ {
		long = append(long, []byte("line "+itoa(i)+"\n")...)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), long, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "old.txt"), []byte("alpha\nbeta\ngamma\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "add files")

	// Modify main.txt in two places far apart (staged + unstaged combined).
	mod := []byte("line 1 changed\n")
	for i := 2; i <= 30; i++ {
		if i == 29 {
			mod = append(mod, []byte("line 29 changed\n")...)
			continue
		}
		mod = append(mod, []byte("line "+itoa(i)+"\n")...)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), mod, 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, dir, "add", "main.txt")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), append(mod, []byte("line 31 added\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	// Rename a file and modify it.
	runGitTest(t, dir, "mv", "pkg/old.txt", "pkg/new.txt")
	if err := os.WriteFile(filepath.Join(dir, "pkg", "new.txt"), []byte("alpha\nbeta\ngamma\ndelta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Untracked text and binary files.
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob.bin"), []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := InspectChanges(ctx, dir)
	if err != nil {
		t.Fatalf("InspectChanges failed: %v", err)
	}
	byPath := map[string]ChangeFile{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	main, ok := byPath["main.txt"]
	if !ok {
		t.Fatalf("expected main.txt change, got %+v", files)
	}
	if main.Added != 3 || main.Deleted != 2 {
		t.Fatalf("expected main.txt +3 -2, got +%d -%d", main.Added, main.Deleted)
	}
	ren, ok := byPath["pkg/new.txt"]
	if !ok || ren.Status != ChangeRenamed || ren.OldPath != "pkg/old.txt" {
		t.Fatalf("expected renamed pkg/new.txt from pkg/old.txt, got %+v", ren)
	}
	if ren.Added != 1 || ren.Deleted != 0 {
		t.Fatalf("expected rename +1 -0, got +%d -%d", ren.Added, ren.Deleted)
	}
	untracked, ok := byPath["untracked.txt"]
	if !ok || !untracked.Untracked || untracked.Added != 2 || untracked.Binary {
		t.Fatalf("unexpected untracked stats: %+v", untracked)
	}
	blob, ok := byPath["blob.bin"]
	if !ok || !blob.Binary || !blob.Untracked {
		t.Fatalf("expected binary untracked blob, got %+v", blob)
	}

	diffed, err := LoadChangeDiffs(ctx, dir, files, ChangesOptions{})
	if err != nil {
		t.Fatalf("LoadChangeDiffs failed: %v", err)
	}
	diffByPath := map[string]ChangeFile{}
	for _, f := range diffed {
		diffByPath[f.Path] = f
	}
	mainDiff := diffByPath["main.txt"]
	if len(mainDiff.Hunks) != 2 {
		t.Fatalf("expected 2 hunks for main.txt, got %d (%+v)", len(mainDiff.Hunks), mainDiff.Hunks)
	}
	if mainDiff.Hunks[0].BeforeGap != 0 {
		t.Fatalf("expected no leading gap, got %d", mainDiff.Hunks[0].BeforeGap)
	}
	if mainDiff.Hunks[1].BeforeGap <= 0 {
		t.Fatalf("expected collapsed gap between hunks, got %d", mainDiff.Hunks[1].BeforeGap)
	}
	hasAdd, hasDel := false, false
	for _, h := range mainDiff.Hunks {
		for _, l := range h.Lines {
			if l.Kind == DiffAdd {
				hasAdd = true
				if l.NewNo == 0 {
					t.Fatalf("added line missing new number: %+v", l)
				}
			}
			if l.Kind == DiffDel {
				hasDel = true
				if l.OldNo == 0 {
					t.Fatalf("deleted line missing old number: %+v", l)
				}
			}
		}
	}
	if !hasAdd || !hasDel {
		t.Fatalf("expected add and del lines in diff, add=%v del=%v", hasAdd, hasDel)
	}

	// Full context removes intermediate gaps.
	full, err := LoadChangeDiffs(ctx, dir, files, ChangesOptions{FullFiles: map[string]bool{"main.txt": true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range full {
		if f.Path == "main.txt" {
			if len(f.Hunks) != 1 {
				t.Fatalf("expected single full-context hunk, got %d", len(f.Hunks))
			}
			if f.Hunks[0].BeforeGap != 0 {
				t.Fatalf("expected no gap in full context, got %d", f.Hunks[0].BeforeGap)
			}
		}
		if f.Path == "blob.bin" && len(f.Hunks) != 0 {
			t.Fatalf("binary file must not have hunks")
		}
		if f.Path == "untracked.txt" {
			if len(f.Hunks) != 1 || f.Hunks[0].NewCount != 2 {
				t.Fatalf("unexpected untracked diff: %+v", f.Hunks)
			}
		}
		if f.Path == "pkg/new.txt" {
			foundAdd := false
			for _, h := range f.Hunks {
				for _, l := range h.Lines {
					if l.Kind == DiffAdd && l.Text == "delta" {
						foundAdd = true
					}
				}
			}
			if !foundAdd {
				t.Fatalf("expected rename diff to include delta addition: %+v", f.Hunks)
			}
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
