package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

type windowTargetKind uint8

const (
	windowTargetDirectory windowTargetKind = iota + 1
	windowTargetRecent
	windowTargetNativeTag
	windowTargetSpace
	windowTargetAppResource
	windowTargetImageEditor
)

// WindowTarget describes the stable location or virtual view a newly opened
// Sonar window should show. It intentionally carries values only, never live
// tabs or split/preview state from the source window.
type WindowTarget struct {
	kind        windowTargetKind
	hostID      provider.HostID
	dir         string
	selectFile  string
	previewFile bool
	recentTab   recent.TabKind
	tag         store.NativeTagSummary
	editorPath  string
	editorID    string
}

// NewDirectoryWindowTarget targets a directory on hostID.
func NewDirectoryWindowTarget(hostID provider.HostID, dir string) WindowTarget {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	if dir != "" {
		dir = cleanPathForHost(hostID, dir)
	}
	return WindowTarget{kind: windowTargetDirectory, hostID: hostID, dir: dir}
}

// NewFileWindowTarget targets the parent directory of a local file with the
// file selected and its preview opened.
func NewFileWindowTarget(hostID provider.HostID, filePath string) WindowTarget {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	filePath = cleanPathForHost(hostID, filePath)
	return WindowTarget{
		kind:        windowTargetDirectory,
		hostID:      hostID,
		dir:         cleanPathForHost(hostID, dirPathForHost(hostID, filePath)),
		selectFile:  filePath,
		previewFile: true,
	}
}

// NewSpaceWindowTarget targets the local Sonar Space virtual view.
func NewSpaceWindowTarget() WindowTarget {
	return WindowTarget{kind: windowTargetSpace, hostID: provider.LocalHostID}
}

// IsSpace reports whether the target is the Sonar Space view.
func (t WindowTarget) IsSpace() bool { return t.kind == windowTargetSpace }

// NewImageEditorWindowTarget targets an image editor window for a local file.
func NewImageEditorWindowTarget(hostID provider.HostID, filePath, sessionID string) WindowTarget {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	return WindowTarget{kind: windowTargetImageEditor, hostID: hostID, editorPath: cleanPathForHost(hostID, filePath), editorID: sessionID}
}

func (t WindowTarget) IsImageEditor() bool          { return t.kind == windowTargetImageEditor }
func (t WindowTarget) ImageEditorPath() string      { return t.editorPath }
func (t WindowTarget) ImageEditorSessionID() string { return t.editorID }

// NewRecentWindowTarget targets the local Recent virtual view with subTab selected.
func NewRecentWindowTarget(subTab recent.TabKind) WindowTarget {
	return WindowTarget{kind: windowTargetRecent, hostID: provider.LocalHostID, recentTab: subTab}
}

// NewAppResourceWindowTarget targets the local App Resources → WeChat view.
func NewAppResourceWindowTarget() WindowTarget {
	return WindowTarget{kind: windowTargetAppResource, hostID: provider.LocalHostID}
}

// NewNativeTagWindowTarget targets a Finder tag collection on hostID.
func NewNativeTagWindowTarget(hostID provider.HostID, tag store.NativeTagSummary) WindowTarget {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	return WindowTarget{kind: windowTargetNativeTag, hostID: hostID, tag: tag}
}

func (a *App) windowTargetForTab(t *Tab) (WindowTarget, bool) {
	if t == nil {
		return WindowTarget{}, false
	}
	if t.recentView() {
		return NewRecentWindowTarget(t.RecentTab), true
	}
	if t.appResourceView() {
		return NewAppResourceWindowTarget(), true
	}
	if t.spaceView() {
		return NewSpaceWindowTarget(), true
	}
	if t.nativeTagView() {
		if strings.TrimSpace(t.NativeTagKey) == "" {
			return WindowTarget{}, false
		}
		return NewNativeTagWindowTarget(t.HostID, store.NativeTagSummary{
			Key:   t.NativeTagKey,
			Name:  t.NativeTagName,
			Color: t.NativeTagColor,
			Mixed: t.NativeTagMixed,
		}), true
	}
	if t.CategoryID != "" || strings.TrimSpace(t.Dir) == "" {
		return WindowTarget{}, false
	}
	return NewDirectoryWindowTarget(t.HostID, t.Dir), true
}

func (a *App) canOpenWindowTarget(target WindowTarget) bool {
	if a == nil || a.eng == nil {
		return false
	}
	switch target.kind {
	case windowTargetImageEditor:
		return target.hostID == provider.LocalHostID && target.editorPath != "" && target.editorID != ""
	case windowTargetSpace:
		return true
	case windowTargetRecent:
		return target.hostID == provider.LocalHostID
	case windowTargetAppResource:
		return target.hostID == provider.LocalHostID && a.appResourcesSupportedPlatform()
	case windowTargetNativeTag:
		if strings.TrimSpace(target.tag.Key) == "" {
			return false
		}
		return a.eng.NativeTagIndexSupported(target.hostID)
	case windowTargetDirectory:
		if target.hostID == provider.LocalHostID {
			return true
		}
		if a.eng.Registry == nil {
			return false
		}
		_, ok := a.eng.Registry.Get(target.hostID)
		return ok
	default:
		return false
	}
}

// appendOpenInNewWindowItem adds the shared context-menu item when the target
// can be restored in a new window. It reports whether the item was appended.
func (a *App) appendOpenInNewWindowItem(m *ui.Menu, target WindowTarget) bool {
	if m == nil || !a.canOpenWindowTarget(target) {
		return false
	}
	if m.Item(a.t("menu.open_new_window")).Chosen() {
		a.openWindowTarget(target)
	}
	return true
}

func (a *App) appendOpenCurrentDirInNewWindowItem(m *ui.Menu, t *Tab) bool {
	if t == nil || t.CategoryID != "" || strings.TrimSpace(t.Dir) == "" {
		return false
	}
	return a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(t.HostID, t.Dir))
}

func (a *App) openWindowTarget(target WindowTarget) {
	if a.openWindowFn == nil || !a.canOpenWindowTarget(target) {
		return
	}
	a.markWindowInteracted()
	a.openWindowFn(target)
}

func (a *App) resolveWindowTarget(target WindowTarget) WindowTarget {
	switch target.kind {
	case windowTargetSpace:
		dir := a.hostHomeDir(provider.LocalHostID)
		if strings.TrimSpace(dir) == "" {
			dir = "/"
		}
		target.hostID = provider.LocalHostID
		target.dir = cleanPathForHost(provider.LocalHostID, dir)
	case windowTargetRecent:
		dir := a.hostHomeDir(provider.LocalHostID)
		if strings.TrimSpace(dir) == "" {
			dir = "/"
		}
		target.hostID = provider.LocalHostID
		target.dir = cleanPathForHost(provider.LocalHostID, dir)
	case windowTargetAppResource:
		dir := a.hostHomeDir(provider.LocalHostID)
		if strings.TrimSpace(dir) == "" {
			dir = "/"
		}
		target.hostID = provider.LocalHostID
		target.dir = cleanPathForHost(provider.LocalHostID, dir)
	case windowTargetNativeTag:
		if target.hostID == "" {
			target.hostID = provider.LocalHostID
		}
		dir := a.hostHomeDir(target.hostID)
		if strings.TrimSpace(dir) == "" {
			dir = "/"
		}
		target.dir = cleanPathForHost(target.hostID, dir)
	default:
		target.kind = windowTargetDirectory
		if target.hostID == "" {
			target.hostID = provider.LocalHostID
		}
		dir := target.dir
		if strings.TrimSpace(dir) == "" {
			if target.hostID == provider.LocalHostID {
				dir = engine.DefaultStartDir()
			} else if a.eng != nil {
				if p, ok := a.eng.Registry.Get(target.hostID); ok && p.HomeDir() != "" {
					dir = p.HomeDir()
				} else {
					dir = "/"
				}
			} else {
				dir = "/"
			}
		}
		target.dir = cleanPathForHost(target.hostID, dir)
		if target.selectFile != "" {
			target.selectFile = cleanPathForHost(target.hostID, target.selectFile)
		}
	}
	return target
}

func (a *App) newInitialTabForTarget(target WindowTarget) *Tab {
	t := a.newWorkspaceTab(target.hostID, target.dir)
	switch target.kind {
	case windowTargetSpace:
		a.prepareSpaceTab(t)
	case windowTargetRecent:
		a.prepareRecentTab(t, target.recentTab)
	case windowTargetAppResource:
		a.prepareAppResourceTab(t)
	case windowTargetNativeTag:
		a.prepareNativeTagTab(t, target.tag)
	}
	if target.selectFile != "" {
		t.initialSelectFile = target.selectFile
		t.ShowPreview = target.previewFile
	}
	return t
}
