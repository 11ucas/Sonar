package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/systemclipboard"
)

func (a *App) systemClipboardBridge() *systemclipboard.Bridge {
	if a == nil || a.eng == nil {
		return nil
	}
	return a.eng.SystemClipboard
}

func (a *App) syncSystemClipboard() bool {
	bridge := a.systemClipboardBridge()
	if bridge == nil {
		return false
	}
	return bridge.Refresh()
}

func systemClipboardLocalPaths(items []fileops.ClipboardItem) []string {
	if len(items) == 0 {
		return nil
	}
	paths := make([]string, 0, len(items))
	for _, it := range items {
		if it.HostID != provider.LocalHostID || it.Path == "" || strings.ContainsRune(it.Path, 0) || isS3Host(it.HostID) {
			return nil
		}
		paths = append(paths, it.Path)
	}
	return paths
}

// setClipboardEntries updates the shared in-app clipboard and mirrors local
// entries to the OS file clipboard. Remote/object-storage entries stay internal.
func (a *App) setClipboardEntries(cb *FileClipboard, items []fileops.ClipboardItem, cut bool) {
	if cb == nil {
		return
	}
	if bridge := a.systemClipboardBridge(); bridge != nil {
		bridge.SetInternal(cb, items, cut, systemClipboardLocalPaths(items))
		return
	}
	cb.Set(items, cut)
}

// clipboardPasteSource resolves what Paste should act on. The shared in-app
// clipboard wins when populated; otherwise local files from the OS clipboard
// are used. Refresh reconciles external OS changes first.
func (a *App) clipboardPasteSource() (items []fileops.ClipboardItem, cut bool, fromSystem bool) {
	bridge := a.systemClipboardBridge()
	if bridge != nil {
		bridge.Refresh()
	}
	cb := a.ensureClipboard()
	if internal, internalCut := cb.Snapshot(); len(internal) > 0 {
		return internal, internalCut, false
	}
	if bridge == nil {
		return nil, false, false
	}
	snap := bridge.System()
	if len(snap.Paths) == 0 {
		return nil, false, false
	}
	items = make([]fileops.ClipboardItem, 0, len(snap.Paths))
	for i, rawPath := range snap.Paths {
		if rawPath == "" {
			continue
		}
		p := filepath.Clean(rawPath)
		info, err := os.Stat(p)
		isDir := err == nil && info.IsDir()
		name := filepath.Base(p)
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = spaceBaseName(p)
		}
		items = append(items, fileops.ClipboardItem{
			HostID:  provider.LocalHostID,
			Path:    p,
			Name:    name,
			IsDir:   isDir,
			SpaceID: fmt.Sprintf("system-clipboard-%d", i),
		})
	}
	if len(items) == 0 {
		return nil, false, false
	}
	return items, snap.Cut, true
}

// clearSystemClipboardAfterCut clears the OS clipboard after a successful cut
// paste: an external cut is emptied, while an internal Sonar cut only clears
// the OS clipboard when it still owns the matching cut listing.
func (a *App) clearSystemClipboardAfterCut(fromSystem bool, items []fileops.ClipboardItem) {
	bridge := a.systemClipboardBridge()
	if bridge == nil {
		return
	}
	if fromSystem {
		bridge.Clear()
		return
	}
	paths := make([]string, 0, len(items))
	for _, it := range items {
		if it.HostID != provider.LocalHostID || it.Path == "" || isS3Host(it.HostID) {
			return
		}
		paths = append(paths, it.Path)
	}
	if len(paths) > 0 {
		bridge.ClearIfOwned(paths, true)
	}
}

func (a *App) showSystemClipboardLocalOnlyNotice() {
	msg := a.t("note.system_clipboard_local_only")
	a.statusNote = msg
	a.showNotice(a.t("dialog.paste_local_only_title"), msg)
}
