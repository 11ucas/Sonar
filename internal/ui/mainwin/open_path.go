package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
)

// OpenLocalPath opens a local folder or file in a new workspace tab of this window.
// Files are revealed in their parent directory with the preview pane opened.
func (a *App) OpenLocalPath(path string) {
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	if a.win != nil {
		a.win.Update(func() { a.openLocalPath(path) })
		return
	}
	a.openLocalPath(path)
}

func (a *App) openLocalPath(path string) {
	if a == nil || a.eng == nil {
		return
	}
	ent, ok := a.localEntryForPath(strings.TrimSpace(path))
	if !ok {
		return
	}
	if !ent.IsDir {
		recordSystemRecentDocument(ent.Path)
	}
	a.openEntryInNewTabInPaneWithPreview(a.activeDirPaneID, ent, !ent.IsDir)
}

// recordSystemRecentDocument records local files opened from the OS shell with
// the system recent-documents list (Windows Jump List Recent category).
func recordSystemRecentDocument(path string) {
	if runtime.GOOS != "windows" || strings.TrimSpace(path) == "" {
		return
	}
	if !mygo.App.IsReady() {
		return
	}
	_ = mygo.App.AddRecentDocument(path)
}

func (a *App) localEntryForPath(path string) (provider.Entry, bool) {
	if path == "" {
		return provider.Entry{}, false
	}
	cleaned := cleanPathForHost(provider.LocalHostID, path)
	info, err := os.Stat(cleaned)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return provider.Entry{}, false
	}
	if p, ok := a.eng.Registry.Get(provider.LocalHostID); ok {
		if ent, err := p.Stat(context.Background(), cleaned); err == nil {
			return ent, true
		}
	}
	return provider.Entry{
		HostID:  provider.LocalHostID,
		Path:    cleaned,
		Name:    filepath.Base(cleaned),
		Ext:     strings.TrimPrefix(strings.ToLower(filepath.Ext(cleaned)), "."),
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		ModTime: info.ModTime(),
		Mode:    uint32(info.Mode()),
	}, true
}
