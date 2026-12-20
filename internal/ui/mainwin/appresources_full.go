package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/provider"
)

func (a *App) appResourceFullDataLocked() {
	if a.appResourceFullPaths == nil {
		a.appResourceFullPaths = make(map[string]string)
	}
	if a.appResourceFullPending == nil {
		a.appResourceFullPending = make(map[string]bool)
	}
	if a.appResourceFullFailed == nil {
		a.appResourceFullFailed = make(map[string]bool)
	}
}

func appResourceWithContent(ent provider.Entry, contentPath, ext string) provider.Entry {
	if strings.TrimSpace(contentPath) == "" {
		return ent
	}
	ent.Path = contentPath
	if normalized := appResourceEntryExt(ext); normalized != "" {
		ent.Ext = normalized
		if mt := appResourceEntryMime(ext); mt != "" {
			ent.MimeType = mt
		}
		stem := strings.TrimSuffix(ent.Name, filepath.Ext(ent.Name))
		ent.Name = stem + normalized
	}
	return ent
}

func (a *App) appResourceDecodedFullPath(sourcePath string) string {
	if a == nil || strings.TrimSpace(sourcePath) == "" {
		return ""
	}
	a.appResourceFullMu.Lock()
	path := ""
	if a.appResourceFullPaths != nil {
		path = a.appResourceFullPaths[sourcePath]
	}
	a.appResourceFullMu.Unlock()
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// appResourceResolveFullPreview swaps a thumbnail-only WXGF preview entry for a
// cached full-resolution decode when available. The returned bool indicates
// that an on-demand background decode should be scheduled while the thumbnail
// preview stays visible.
func (a *App) appResourceResolveFullPreview(t *Tab, ent provider.Entry) (provider.Entry, bool) {
	if a == nil || t == nil || !t.appResourceView() || strings.TrimSpace(ent.SourcePath) == "" {
		return ent, false
	}
	item, ok := t.appResourceItem(ent.Path)
	if !ok || !item.ThumbnailOnly || strings.TrimSpace(item.Path) == "" {
		return ent, false
	}
	opts := a.appResourceOptions()
	if fullPath, ext, ok := appresources.CachedFullImagePath(opts, item.Path, item.Size, item.ModTime); ok {
		return appResourceWithContent(ent, fullPath, ext), false
	}
	if fullPath := a.appResourceDecodedFullPath(item.Path); fullPath != "" {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fullPath)), ".")
		return appResourceWithContent(ent, fullPath, ext), false
	}
	a.appResourceFullMu.Lock()
	if a.appResourceFullFailed[item.Path] || a.appResourceFullPending[item.Path] {
		a.appResourceFullMu.Unlock()
		return ent, false
	}
	a.appResourceFullMu.Unlock()
	if !appresources.WXGFFullDecoderAvailable(opts) {
		return ent, false
	}
	return ent, true
}

func (a *App) previewTabStillExists(dirTab *Tab, pt *PreviewTab) bool {
	if dirTab == nil || dirTab.PreviewRoot == nil || pt == nil {
		return false
	}
	found := false
	dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, tab *PreviewTab) {
		if tab == pt {
			found = true
		}
	})
	return found
}

func (a *App) appResourceScheduleFullPreview(dirTab *Tab, pt *PreviewTab, ent provider.Entry) {
	if a == nil || a.win == nil || dirTab == nil || pt == nil {
		return
	}
	item, ok := dirTab.appResourceItem(ent.Path)
	if !ok || !item.ThumbnailOnly || strings.TrimSpace(item.Path) == "" {
		return
	}
	sourcePath := item.Path
	a.appResourceFullMu.Lock()
	a.appResourceFullDataLocked()
	if a.appResourceFullPending[sourcePath] || a.appResourceFullFailed[sourcePath] {
		a.appResourceFullMu.Unlock()
		return
	}
	a.appResourceFullPending[sourcePath] = true
	a.appResourceFullMu.Unlock()

	opts := a.appResourceOptions()
	accountID := item.AccountID
	size, modTime := item.Size, item.ModTime
	thumbPath := cleanPathForHost(provider.LocalHostID, ent.Path)
	baseEnt := ent
	win := a.win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		fullPath, ext, err := appresources.DecodeWXGFFullImage(ctx, opts, sourcePath, accountID, size, modTime)
		if win == nil {
			a.appResourceFullMu.Lock()
			a.appResourceFullDataLocked()
			delete(a.appResourceFullPending, sourcePath)
			if err != nil {
				a.appResourceFullFailed[sourcePath] = true
			}
			a.appResourceFullMu.Unlock()
			return
		}
		win.Update(func() {
			a.appResourceFullMu.Lock()
			a.appResourceFullDataLocked()
			delete(a.appResourceFullPending, sourcePath)
			if err != nil {
				a.appResourceFullFailed[sourcePath] = true
			} else {
				a.appResourceFullPaths[sourcePath] = fullPath
			}
			a.appResourceFullMu.Unlock()
			if err != nil {
				return
			}
			if !dirTab.appResourceView() || !a.previewTabStillExists(dirTab, pt) {
				return
			}
			if cleanPathForHost(provider.LocalHostID, pt.Path) != thumbPath {
				return
			}
			a.loadPreviewTabEntry(dirTab, pt, appResourceWithContent(baseEnt, fullPath, ext))
		})
	}()
}

// appResourceEffectiveExportPath returns the best available decoded content
// path for copy/drag/open operations in the App Resources view.
func (a *App) appResourceEffectiveExportPath(t *Tab, ent provider.Entry) (string, string) {
	path := ent.Path
	name := ent.Name
	if t != nil && t.appResourceView() && strings.TrimSpace(ent.SourcePath) != "" {
		if fullPath := a.appResourceDecodedFullPath(ent.SourcePath); fullPath != "" {
			path = fullPath
			name = filepath.Base(fullPath)
		}
	}
	return path, name
}
