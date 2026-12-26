//go:build darwin

package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

func TestLargeDirectoryHydratesFinderTags(t *testing.T) {
	dir := t.TempDir()
	tagged := filepath.Join(dir, "tagged.txt")
	for i := 0; i < 140; i++ {
		name := filepath.Join(dir, fmt.Sprintf("f_%03d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(tagged, []byte("tagged"), 0o644); err != nil {
		t.Fatal(err)
	}
	tags := []provider.NativeTag{{Name: "Review", Color: 4}}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(tagged, "com.apple.metadata:_kMDItemUserTags", raw, 0); err != nil {
		t.Skipf("Finder tags unavailable: %v", err)
	}
	app, eng := newTestAppForTree(t, dir)
	found := false
	for _, ent := range app.curTab().Entries {
		if ent.Path != tagged {
			continue
		}
		found = true
		if !ent.NativeTagsKnown || len(ent.NativeTags) != 1 || ent.NativeTags[0] != tags[0] {
			t.Fatalf("hydrated tags = %+v known=%v want %+v", ent.NativeTags, ent.NativeTagsKnown, tags)
		}
	}
	if !found {
		t.Fatal("tagged entry not found in large directory listing")
	}
	summaries, err := eng.NativeTagSummaries(context.Background(), provider.LocalHostID)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].Name != "Review" || summaries[0].Count != 1 {
		t.Fatalf("native tag summaries = %+v, want Review x1", summaries)
	}
}
