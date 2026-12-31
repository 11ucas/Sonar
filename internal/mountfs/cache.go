package mountfs

import (
	"container/list"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type cacheKind uint8

const (
	cacheMeta cacheKind = iota
	cacheDir
)

type metaItem struct {
	entry   provider.Entry
	expires time.Time
}

type dirItem struct {
	entries []provider.Entry
	expires time.Time
}

type cacheNode struct {
	kind  cacheKind
	key   string
	bytes int64
	meta  *metaItem
	dir   *dirItem
}

type metaCache struct {
	mu         sync.Mutex
	ll         *list.List
	meta       map[string]*list.Element
	dirs       map[string]*list.Element
	bytes      int64
	maxEntries int
	maxBytes   int64
	hits       atomic.Uint64
	misses     atomic.Uint64
	evictions  atomic.Uint64
}

func newMetaCache(maxEntries int, maxBytes int64) *metaCache {
	return &metaCache{
		ll:         list.New(),
		meta:       make(map[string]*list.Element),
		dirs:       make(map[string]*list.Element),
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
	}
}

func (c *metaCache) enabled() bool {
	return c != nil && c.maxEntries > 0 && c.maxBytes > 0
}

func cloneEntry(e provider.Entry) provider.Entry {
	if len(e.NativeTags) > 0 {
		e.NativeTags = append([]provider.NativeTag(nil), e.NativeTags...)
	}
	if e.Extras != nil {
		cp := *e.Extras
		e.Extras = &cp
	}
	return e
}

func cloneEntries(entries []provider.Entry) []provider.Entry {
	out := make([]provider.Entry, len(entries))
	for i, e := range entries {
		out[i] = cloneEntry(e)
	}
	return out
}

func entryBytes(e provider.Entry) int64 {
	return int64(144 + len(e.Path) + len(e.Name) + len(e.Ext) + len(e.MimeType) + len(e.Symlink) + len(e.CloudStub()) + len(e.TrashOriginalPath()))
}

func dirBytes(key string, entries []provider.Entry) int64 {
	total := int64(96 + len(key))
	for _, e := range entries {
		total += entryBytes(e)
	}
	return total
}

func (c *metaCache) removeElement(el *list.Element) {
	node := el.Value.(*cacheNode)
	if node.kind == cacheMeta {
		delete(c.meta, node.key)
	} else {
		delete(c.dirs, node.key)
	}
	c.bytes -= node.bytes
	c.ll.Remove(el)
}

func (c *metaCache) getMeta(key string, now time.Time) (provider.Entry, bool) {
	if !c.enabled() {
		c.misses.Add(1)
		return provider.Entry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.meta[key]
	if !ok {
		c.misses.Add(1)
		return provider.Entry{}, false
	}
	node := el.Value.(*cacheNode)
	if !node.meta.expires.After(now) {
		c.removeElement(el)
		c.misses.Add(1)
		return provider.Entry{}, false
	}
	c.ll.MoveToFront(el)
	c.hits.Add(1)
	return cloneEntry(node.meta.entry), true
}

func (c *metaCache) peekMeta(key string, now time.Time) (provider.Entry, bool) {
	if !c.enabled() {
		return provider.Entry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.meta[key]
	if !ok {
		return provider.Entry{}, false
	}
	node := el.Value.(*cacheNode)
	if !node.meta.expires.After(now) {
		return provider.Entry{}, false
	}
	return cloneEntry(node.meta.entry), true
}

func (c *metaCache) setMeta(key string, entry provider.Entry, expires time.Time) {
	if !c.enabled() || !expires.After(time.Time{}) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	bytes := entryBytes(entry)
	if bytes > c.maxBytes {
		return
	}
	if el, ok := c.meta[key]; ok {
		c.removeElement(el)
	}
	node := &cacheNode{kind: cacheMeta, key: key, bytes: bytes, meta: &metaItem{entry: cloneEntry(entry), expires: expires}}
	c.meta[key] = c.ll.PushFront(node)
	c.bytes += bytes
	c.evictLocked()
}

func (c *metaCache) getDir(key string, now time.Time) ([]provider.Entry, bool) {
	if !c.enabled() {
		c.misses.Add(1)
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.dirs[key]
	if !ok {
		c.misses.Add(1)
		return nil, false
	}
	node := el.Value.(*cacheNode)
	if !node.dir.expires.After(now) {
		c.removeElement(el)
		c.misses.Add(1)
		return nil, false
	}
	c.ll.MoveToFront(el)
	c.hits.Add(1)
	return cloneEntries(node.dir.entries), true
}

func (c *metaCache) setDir(key string, entries []provider.Entry, expires time.Time) {
	if !c.enabled() || !expires.After(time.Time{}) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	bytes := dirBytes(key, entries)
	if bytes > c.maxBytes {
		return
	}
	if el, ok := c.dirs[key]; ok {
		c.removeElement(el)
	}
	node := &cacheNode{kind: cacheDir, key: key, bytes: bytes, dir: &dirItem{entries: cloneEntries(entries), expires: expires}}
	c.dirs[key] = c.ll.PushFront(node)
	c.bytes += bytes
	c.evictLocked()
}

func (c *metaCache) evictLocked() {
	for c.ll.Len() > c.maxEntries || c.bytes > c.maxBytes {
		back := c.ll.Back()
		if back == nil {
			return
		}
		c.evictions.Add(1)
		c.removeElement(back)
	}
}

func matchesPrefix(key, prefix string) bool {
	if prefix == "/" {
		return true
	}
	return key == prefix || len(key) > len(prefix) && key[:len(prefix)] == prefix && key[len(prefix)] == '/'
}

func (c *metaCache) invalidate(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.meta {
		if matchesPrefix(key, prefix) {
			c.removeElement(el)
		}
	}
	for key, el := range c.dirs {
		if matchesPrefix(key, prefix) {
			c.removeElement(el)
		}
	}
}

func (c *metaCache) stats() (metaEntries, dirEntries int, metaBytes, dirBytes int64) {
	if c == nil {
		return 0, 0, 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, el := range c.meta {
		node := el.Value.(*cacheNode)
		metaEntries++
		metaBytes += node.bytes
	}
	for _, el := range c.dirs {
		node := el.Value.(*cacheNode)
		dirEntries++
		dirBytes += node.bytes
	}
	return metaEntries, dirEntries, metaBytes, dirBytes
}

type chunkKey struct {
	path  string
	index int64
}

type chunkNode struct {
	key  chunkKey
	data []byte
}

type chunkCache struct {
	mu        sync.Mutex
	ll        *list.List
	items     map[chunkKey]*list.Element
	bytes     int64
	maxBytes  int64
	hits      atomic.Uint64
	misses    atomic.Uint64
	evictions atomic.Uint64
}

func newChunkCache(maxBytes int64) *chunkCache {
	return &chunkCache{ll: list.New(), items: make(map[chunkKey]*list.Element), maxBytes: maxBytes}
}

func (c *chunkCache) enabled() bool {
	return c != nil && c.maxBytes > 0
}

func (c *chunkCache) has(key chunkKey) bool {
	if !c.enabled() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.items[key]
	return ok
}

func (c *chunkCache) get(key chunkKey) ([]byte, bool) {
	if !c.enabled() {
		c.misses.Add(1)
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		c.misses.Add(1)
		return nil, false
	}
	c.ll.MoveToFront(el)
	c.hits.Add(1)
	return el.Value.(*chunkNode).data, true
}

func (c *chunkCache) set(key chunkKey, data []byte) {
	if !c.enabled() || int64(len(data)) > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.ll.Remove(el)
		c.bytes -= int64(len(el.Value.(*chunkNode).data))
		delete(c.items, key)
	}
	node := &chunkNode{key: key, data: data}
	c.items[key] = c.ll.PushFront(node)
	c.bytes += int64(len(data))
	for c.bytes > c.maxBytes {
		back := c.ll.Back()
		if back == nil {
			break
		}
		n := back.Value.(*chunkNode)
		c.ll.Remove(back)
		delete(c.items, n.key)
		c.bytes -= int64(len(n.data))
		c.evictions.Add(1)
	}
}

func (c *chunkCache) invalidatePath(prefix string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.items {
		if matchesPrefix(key.path, prefix) {
			c.ll.Remove(el)
			delete(c.items, key)
			c.bytes -= int64(len(el.Value.(*chunkNode).data))
		}
	}
}

func (c *chunkCache) stats() (entries int, bytes int64) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items), c.bytes
}
