package fileops

import (
	"sync"

	"github.com/11ucas/sonar/internal/provider"
)

// ClipboardItem is one staged file reference on an in-app clipboard.
type ClipboardItem struct {
	HostID  provider.HostID
	Path    string
	Name    string
	IsDir   bool
	SpaceID string
}

// Clipboard is the process-wide in-app file clipboard. Multiple Sonar windows
// share the same instance so copy/cut works across windows and hosts.
type Clipboard struct {
	mu sync.RWMutex

	Items []ClipboardItem
	IsCut bool

	// Legacy single-host fields kept for older callers/tests.
	HostID provider.HostID
	Paths  []string
}

// Set replaces clipboard contents.
func (c *Clipboard) Set(items []ClipboardItem, cut bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Items = append([]ClipboardItem(nil), items...)
	c.IsCut = cut
	c.HostID = ""
	c.Paths = nil
	allSame := len(items) > 0
	for _, it := range items {
		if c.HostID == "" {
			c.HostID = it.HostID
		} else if c.HostID != it.HostID {
			allSame = false
		}
	}
	if allSame {
		for _, it := range items {
			c.Paths = append(c.Paths, it.Path)
		}
	} else {
		c.HostID = ""
	}
}

// Clear empties the clipboard in place.
func (c *Clipboard) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Items = nil
	c.IsCut = false
	c.HostID = ""
	c.Paths = nil
}

// Empty reports whether there is nothing to paste.
func (c *Clipboard) Empty() bool {
	if c == nil {
		return true
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.Items) == 0 && len(c.Paths) == 0
}

// Snapshot returns clipboard items and cut mode, upgrading legacy fields.
func (c *Clipboard) Snapshot() ([]ClipboardItem, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.Items) > 0 {
		return append([]ClipboardItem(nil), c.Items...), c.IsCut
	}
	if len(c.Paths) == 0 {
		return nil, false
	}
	items := make([]ClipboardItem, 0, len(c.Paths))
	for _, p := range c.Paths {
		items = append(items, ClipboardItem{HostID: c.HostID, Path: p, Name: baseNameClipboard(p)})
	}
	return items, c.IsCut
}

func baseNameClipboard(p string) string {
	p = trimPathRight(p)
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[i+1:]
		}
	}
	return p
}

func trimPathRight(p string) string {
	for len(p) > 1 && (p[len(p)-1] == '/' || p[len(p)-1] == '\\') {
		p = p[:len(p)-1]
	}
	return p
}
