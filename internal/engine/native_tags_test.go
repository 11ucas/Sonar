package engine

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

type engineTagProvider struct {
	*local.Provider
	mu       sync.Mutex
	tags     map[string][]provider.NativeTag
	failAt   int
	writeCnt int
}

func newEngineTagProvider(tags map[string][]provider.NativeTag) *engineTagProvider {
	copied := make(map[string][]provider.NativeTag, len(tags))
	for path, value := range tags {
		copied[path] = append([]provider.NativeTag(nil), value...)
	}
	return &engineTagProvider{Provider: local.New(nil), tags: copied}
}

func (p *engineTagProvider) Capabilities() provider.Capabilities {
	caps := p.Provider.Capabilities()
	caps.NativeTags = true
	caps.Indexed = true
	return caps
}

func (p *engineTagProvider) ReadNativeTags(_ context.Context, path string) ([]provider.NativeTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...), nil
}

func (p *engineTagProvider) WriteNativeTags(_ context.Context, path string, tags []provider.NativeTag) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writeCnt++
	if p.failAt > 0 && p.writeCnt == p.failAt {
		return errors.New("simulated xattr failure")
	}
	p.tags[path] = append([]provider.NativeTag(nil), tags...)
	return nil
}

func (p *engineTagProvider) snapshot(path string) []provider.NativeTag {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...)
}

func TestApplyNativeTagsMergesLatestAndRollsBackBatchFailure(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.AI.Enabled = false
	eng, err := New(cfg, Options{
		DBPath:        ":memory:",
		IdentityDir:   t.TempDir(),
		DeferIndexing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	a, b, c := filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt"), filepath.Join(root, "c.txt")
	fake := newEngineTagProvider(map[string][]provider.NativeTag{
		a: {{Name: "External", Color: 4}},
		b: {{Name: "B", Color: 1}},
		c: {{Name: "C", Color: 2}},
	})
	eng.Registry.Register(fake)

	// A successful edit re-reads the current xattr, so a Finder change made
	// while the picker was open is preserved.
	res, err := eng.ApplyNativeTags(context.Background(), provider.LocalHostID, []string{a}, []NativeTagChange{{
		Tag: provider.NativeTag{Name: "New", Color: 5}, Add: true,
	}})
	if err != nil || res.Updated != 1 {
		t.Fatalf("merge apply: res=%+v err=%v", res, err)
	}
	if got := fake.snapshot(a); len(got) != 2 || got[0].Name != "External" || got[1].Name != "New" {
		t.Fatalf("merged tags = %+v", got)
	}

	// Fail on the second sequential write and verify the first path is rolled back.
	fake.mu.Lock()
	fake.failAt = fake.writeCnt + 2
	fake.mu.Unlock()
	res, err = eng.ApplyNativeTags(context.Background(), provider.LocalHostID, []string{a, b, c}, []NativeTagChange{{
		Tag: provider.NativeTag{Name: "Batch", Color: 3}, Add: true,
	}})
	var applyErr *NativeTagApplyError
	if !errors.As(err, &applyErr) || !applyErr.RolledBack || applyErr.Path != b {
		t.Fatalf("expected rolled-back failure at b, got res=%+v err=%v", res, err)
	}
	if got := fake.snapshot(a); len(got) != 2 || got[1].Name != "New" {
		t.Fatalf("first path was not rolled back: %+v", got)
	}
	for _, path := range []string{b, c} {
		for _, tag := range fake.snapshot(path) {
			if tag.Name == "Batch" {
				t.Fatalf("failed batch leaked a tag into %s: %+v", path, fake.snapshot(path))
			}
		}
	}
}

func TestApplyNativeTagsValidatesAndNormalizesChanges(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.AI.Enabled = false
	eng, err := New(cfg, Options{DBPath: ":memory:", IdentityDir: t.TempDir(), DeferIndexing: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	path := filepath.Join(root, "file.txt")
	fake := newEngineTagProvider(map[string][]provider.NativeTag{path: {{Name: "Old", Color: 1}, {Name: "Keep", Color: 4}}})
	eng.Registry.Register(fake)
	res, err := eng.ApplyNativeTags(context.Background(), provider.LocalHostID, []string{path}, []NativeTagChange{
		{Tag: provider.NativeTag{Name: " old ", Color: 2}, Add: false},
		{Tag: provider.NativeTag{Name: "New", Color: 7}, Add: true},
	})
	if err != nil || res.Updated != 1 {
		t.Fatalf("normalized apply: res=%+v err=%v", res, err)
	}
	got := fake.snapshot(path)
	if len(got) != 2 || got[0].Name != "Keep" || got[1].Name != "New" {
		t.Fatalf("normalized tags = %+v", got)
	}
	if _, err := eng.ApplyNativeTags(context.Background(), provider.LocalHostID, []string{path}, []NativeTagChange{{
		Tag: provider.NativeTag{Name: "bad\nname"}, Add: true,
	}}); err == nil {
		t.Fatal("expected control characters to be rejected")
	}
}
