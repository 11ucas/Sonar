package mountfs

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestMetaCacheTTLAndLRU(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newMetaCache(2, 1<<20)
	c.setMeta("/a", provider.Entry{Path: "/a", Name: "a"}, now.Add(time.Second))
	c.setMeta("/b", provider.Entry{Path: "/b", Name: "b"}, now.Add(time.Second))
	if _, ok := c.getMeta("/a", now); !ok {
		t.Fatal("expected /a cached")
	}
	// /a is now most recently used; adding /c evicts /b.
	c.setMeta("/c", provider.Entry{Path: "/c", Name: "c"}, now.Add(time.Second))
	if _, ok := c.getMeta("/b", now); ok {
		t.Fatal("expected /b evicted")
	}
	if _, ok := c.getMeta("/a", now); !ok {
		t.Fatal("expected /a kept")
	}
	if c.evictions.Load() == 0 {
		t.Fatal("expected eviction counter")
	}
	// TTL expiry removes the entry.
	if _, ok := c.getMeta("/c", now.Add(2*time.Second)); ok {
		t.Fatal("expected /c expired")
	}
}

func TestMetaCacheByteBoundAndClone(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newMetaCache(10, 400)
	for _, p := range []string{"/a", "/b", "/c", "/d"} {
		c.setMeta(p, provider.Entry{Path: p, Name: "x", MimeType: "text/plain"}, now.Add(time.Minute))
	}
	me, de, mb, _ := c.stats()
	if me+de > 10 || mb > 400 {
		t.Fatalf("cache bounds exceeded: entries=%d bytes=%d", me+de, mb)
	}
	if _, ok := c.getMeta("/d", now); !ok {
		t.Fatal("newest entry should remain")
	}
	// Oversized entry is not cached.
	c.setMeta("/huge", provider.Entry{Path: "/huge", Name: string(make([]byte, 500))}, now.Add(time.Minute))
	if _, ok := c.getMeta("/huge", now); ok {
		t.Fatal("oversized entry should not be cached")
	}

	d := newMetaCache(4, 1<<20)
	entries := []provider.Entry{{Path: "/dir/a", Name: "a"}}
	d.setDir("/dir", entries, now.Add(time.Minute))
	got, ok := d.getDir("/dir", now)
	if !ok || len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("getDir = %+v, %v", got, ok)
	}
	got[0].Name = "mutated"
	again, _ := d.getDir("/dir", now)
	if again[0].Name != "a" {
		t.Fatal("cache entry mutated through caller slice")
	}
	d.setDir("/dir2", entries, now.Add(time.Minute))
	d.invalidate("/dir")
	if _, ok := d.getDir("/dir", now); ok {
		t.Fatal("expected /dir invalidated")
	}
	if _, ok := d.getDir("/dir2", now); !ok {
		t.Fatal("sibling /dir2 should remain")
	}
	d.invalidate("/")
	if _, ok := d.getDir("/dir2", now); ok {
		t.Fatal("root invalidation should clear all")
	}
}

func TestChunkCacheLRUAndInvalidate(t *testing.T) {
	c := newChunkCache(8)
	k1 := chunkKey{path: "/a", index: 0}
	k2 := chunkKey{path: "/a", index: 1}
	k3 := chunkKey{path: "/b", index: 0}
	c.set(k1, []byte("1234"))
	c.set(k2, []byte("5678"))
	if _, ok := c.get(k1); !ok {
		t.Fatal("expected k1 hit")
	}
	// k2 is LRU; adding k3 evicts k2.
	c.set(k3, []byte("abcd"))
	if _, ok := c.get(k2); ok {
		t.Fatal("expected k2 evicted")
	}
	if _, ok := c.get(k1); !ok {
		t.Fatal("expected k1 retained")
	}
	entries, bytes := c.stats()
	if entries != 2 || bytes != 8 {
		t.Fatalf("chunk stats = %d entries %d bytes", entries, bytes)
	}
	c.invalidatePath("/a")
	if c.has(k1) || c.has(k2) {
		t.Fatal("expected /a chunks invalidated")
	}
	if !c.has(k3) {
		t.Fatal("expected /b chunk kept")
	}
	if c.evictions.Load() == 0 {
		t.Fatal("expected eviction count")
	}
}
