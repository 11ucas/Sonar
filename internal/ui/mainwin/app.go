package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
)

type SortField int

const (
	SortName SortField = iota
	SortSize
	SortModified
)

type ViewMode int

const (
	ViewList ViewMode = iota
	ViewGrid
)

type DialogKind int

const (
	DialogNone DialogKind = iota
	DialogRename
	DialogNewFolder
	DialogNewFile
)

type FileClipboard struct {
	HostID provider.HostID
	Path   string
	IsCut  bool
}

type Tab struct {
	HostID       provider.HostID
	Dir          string
	CategoryID   string // non-empty when viewing an AI smart category
	CategoryLbl  string
	Entries      []provider.Entry
	Filtered     []provider.Entry
	SelectedIdx  int
	FilterText   string
	PathEditing  bool
	PathInput    string
	PathFocusReq bool
	PathErr      string
	ListState    ui.ListState
	GridState    ui.GridState
	BackStack    []string
	ForwardStack []string
	ErrMsg       string
}

func (t *Tab) Title() string {
	if t.CategoryID != "" {
		return t.CategoryLbl
	}
	base := filepath.Base(t.Dir)
	if base == "" || base == "." {
		return t.Dir
	}
	return base
}

type favoriteItem struct {
	Label string
	Path  string
	Icon  *ui.SVG
}

// App holds the full reactive state of the Sonar main desktop window.
type App struct {
	eng *engine.Engine
	win *mygo.Window
	wv  *mygo.WebView // single reused embedded WebView for right preview pane

	palette theme.Palette
	uiTheme *ui.Theme

	// Layout & preferences
	sidebarWidth float32
	previewWidth float32
	showSidebar  bool
	showPreview  bool
	dualPane     bool
	rightFocused bool // when dualPane is true, tracks which pane is active
	viewMode     ViewMode
	sortField    SortField
	sortDesc     bool
	vimMode      bool
	showHidden   bool
	persistCfg   bool

	// Navigation & Tabs
	tabs      []*Tab
	activeTab int
	rightTab  *Tab
	homeDir   string
	favorites []favoriteItem
	cats      []store.Category

	// In-app file clipboard
	clipboard *FileClipboard

	// Preview & Image Inspector state
	thumbs             *ThumbCache
	previewPlan        preview.Plan
	previewURL         string
	editMode           bool
	imageZoomWebView   bool
	dirSummary         string
	nativeTextBody     string
	previewAIMeta      store.AIMeta
	previewHasAI       bool
	inspectInfo        FileInspectInfo
	inspectGeneralOpen bool
	inspectPermsOpen   bool

	// Quick-Jump fuzzy search modal state
	quickOpen     bool
	quickQuery    string
	quickLastQ    string
	quickHits     []search.Hit
	quickSelected int
	quickList     ui.ListState

	// File action modal state (Rename / New Folder / New File)
	dialogOpen   bool
	dialogKind   DialogKind
	dialogTarget *Tab
	dialogEntry  provider.Entry
	dialogInput  string
	dialogErr    string

	// v0.2 Organize Folder Diff modal state
	organizeOpen bool
	organizePlan *ai.OrganizePlan
	organizeList ui.ListState
	organizeErr  string

	// v0.2 AI Settings modal state
	aiSettingsOpen   bool
	aiCfgDraft       config.AIConfig
	aiNeverUploadCSV string

	// v0.3 Add Remote Host modal state
	addHostOpen     bool
	addHostKind     string // "daemon" | "ssh"
	addHostName     string
	addHostEndpoint string
	addHostCode     string
	addHostSSHUser  string
	addHostSSHKey   string
	addHostSSHPass  string
	addHostSSHRoot  string
	addHostErr      string
	addHostBusy     bool

	// Inline status bar feedback
	statusNote string
}

func NewApp(eng *engine.Engine, startDir string) *App {
	home, _ := os.UserHomeDir()
	if startDir == "" {
		startDir = engine.DefaultStartDir()
	}
	p := theme.ForName(eng.Config.Theme)
	a := &App{
		eng:                eng,
		palette:            p,
		uiTheme:            theme.MyGoTheme(p),
		sidebarWidth:       224,
		previewWidth:       400,
		showSidebar:        true,
		showPreview:        true,
		vimMode:            eng.Config.VimMode,
		showHidden:         eng.Config.ShowHidden,
		homeDir:            home,
		thumbs:             NewThumbCache(220, nil),
		inspectGeneralOpen: true,
		inspectPermsOpen:   true,
	}

	a.favorites = buildFavorites(home)
	first := &Tab{HostID: provider.LocalHostID, Dir: startDir}
	a.tabs = []*Tab{first}
	a.activeTab = 0
	a.rightTab = &Tab{HostID: provider.LocalHostID, Dir: startDir}

	a.refreshCategories()
	a.loadTab(first)
	a.loadTab(a.rightTab)
	return a
}

// EnableConfigPersistence enables saving UI preference toggles to config.toml.
func (a *App) EnableConfigPersistence() {
	a.persistCfg = true
}

func (a *App) saveConfigAsync() {
	if !a.persistCfg {
		return
	}
	a.eng.Config.Theme = a.palette.Name
	a.eng.Config.VimMode = a.vimMode
	a.eng.Config.ShowHidden = a.showHidden
	cfgCopy := *a.eng.Config
	go func() {
		_ = config.Save(&cfgCopy)
	}()
}

// AttachWindow binds the live MyGo Window and initializes the reusable embedded preview WebView.
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	if win == nil {
		return
	}
	wv, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: a.palette.CanvasHex,
	})
	if err == nil {
		a.wv = wv
	}
	a.thumbs.SetOnReady(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.eng.SetOnIndexSync(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.refreshCategories()
				if a.quickOpen {
					a.runQuickSearch()
				}
			})
		}
	})
	a.eng.Preview.SetOnSaved(func(hostID provider.HostID, path string) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = "Saved " + filepath.Base(path)
				a.reloadVisibleTabs()
			})
		}
	})
	a.syncPreview()
}

// OpenQuickJump opens the fuzzy search overlay (callable from global hotkey or tray menu).
func (a *App) OpenQuickJump() {
	if a.win != nil {
		a.win.Update(func() {
			a.quickOpen = true
			a.quickSelected = 0
			a.runQuickSearch()
		})
		a.win.Show()
		a.win.Focus()
		return
	}
	a.quickOpen = true
	a.quickSelected = 0
	a.runQuickSearch()
}

// ShowWindow brings the main window to the foreground (used by tray menu).
func (a *App) ShowWindow() {
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
}

// ReindexAsync triggers a background full re-index (used by tray menu).
func (a *App) ReindexAsync() {
	go a.eng.Indexer.ScanAll(context.Background())
}

func (a *App) curTab() *Tab {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		a.activeTab = 0
	}
	return a.tabs[a.activeTab]
}

// activePaneTab returns whichever pane currently has focus (left active tab or right split pane).
func (a *App) activePaneTab() *Tab {
	if a.dualPane && a.rightFocused && a.rightTab != nil {
		return a.rightTab
	}
	return a.curTab()
}

func (a *App) reloadVisibleTabs() {
	a.loadTab(a.curTab())
	if a.dualPane && a.rightTab != nil {
		a.loadTab(a.rightTab)
	}
}

func (a *App) refreshCategories() {
	cats, err := a.eng.Store.ListCategories(context.Background())
	if err == nil {
		a.cats = cats
	}
}

func (a *App) loadTab(t *Tab) {
	if t == nil {
		return
	}
	ctx := context.Background()
	t.ErrMsg = ""

	if t.CategoryID != "" {
		recs, err := a.eng.Store.FilesByCategory(ctx, t.CategoryID, 500)
		if err != nil {
			t.ErrMsg = err.Error()
			t.Entries = nil
			t.Filtered = nil
			return
		}
		entries := make([]provider.Entry, 0, len(recs))
		for _, r := range recs {
			entries = append(entries, provider.Entry{
				HostID:   provider.HostID(r.HostID),
				Path:     r.Path,
				Name:     r.Name,
				Ext:      r.Ext,
				IsDir:    r.IsDir,
				Size:     r.Size,
				ModTime:  time.Unix(0, r.ModTimeNs),
				MimeType: r.MimeType,
				Category: r.CategoryID,
				Tags:     r.Tags,
			})
		}
		t.Entries = entries
		a.applyFilterAndSort(t)
		return
	}

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.ErrMsg = "Host unavailable"
		return
	}
	entries, err := p.ListDir(ctx, t.Dir)
	if err != nil {
		t.ErrMsg = err.Error()
		t.Entries = nil
		t.Filtered = nil
		return
	}
	t.Entries = entries
	a.applyFilterAndSort(t)
	if t == a.activePaneTab() {
		a.syncPreview()
	}
}

func (a *App) applyFilterAndSort(t *Tab) {
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	out := make([]provider.Entry, 0, len(t.Entries))
	for _, e := range t.Entries {
		if !a.showHidden && e.IsHidden && q == "" {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name), q) {
			continue
		}
		out = append(out, e)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		var less bool
		switch a.sortField {
		case SortSize:
			if out[i].Size != out[j].Size {
				less = out[i].Size < out[j].Size
			} else {
				less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			}
		case SortModified:
			if !out[i].ModTime.Equal(out[j].ModTime) {
				less = out[i].ModTime.Before(out[j].ModTime)
			} else {
				less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			}
		default:
			less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if a.sortDesc {
			return !less
		}
		return less
	})

	t.Filtered = out
	if t.SelectedIdx >= len(t.Filtered) {
		t.SelectedIdx = max(0, len(t.Filtered)-1)
	}
}

func (a *App) toggleSort(field SortField) {
	if a.sortField == field {
		a.sortDesc = !a.sortDesc
	} else {
		a.sortField = field
		a.sortDesc = field == SortModified || field == SortSize // newest/largest first by default
	}
	a.applyFilterAndSort(a.curTab())
	if a.dualPane && a.rightTab != nil {
		a.applyFilterAndSort(a.rightTab)
	}
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	cleanDir := filepath.Clean(dir)
	if t.Dir != "" && t.Dir != cleanDir && t.CategoryID == "" {
		t.BackStack = append(t.BackStack, t.Dir)
		if len(t.BackStack) > 40 {
			t.BackStack = t.BackStack[1:]
		}
		t.ForwardStack = nil
	}
	a.loadDirInternal(t, hostID, cleanDir, selectFile)
}

func (a *App) loadDirInternal(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	t.HostID = hostID
	t.Dir = filepath.Clean(dir)
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.FilterText = ""
	t.PathEditing = false
	t.PathErr = ""
	t.SelectedIdx = 0
	a.loadTab(t)
	if selectFile != "" {
		for i, e := range t.Filtered {
			if e.Path == selectFile || e.Name == filepath.Base(selectFile) {
				t.SelectedIdx = i
				t.ListState.ScrollIntoView(i)
				t.GridState.ScrollIntoView(i)
				break
			}
		}
	}
	a.eng.Search.RecordVisit(context.Background(), hostID, t.Dir)
	if t == a.activePaneTab() {
		a.syncPreview()
	}
}

func (a *App) goBack(t *Tab) {
	if len(t.BackStack) == 0 {
		return
	}
	prev := t.BackStack[len(t.BackStack)-1]
	t.BackStack = t.BackStack[:len(t.BackStack)-1]
	if t.Dir != "" {
		t.ForwardStack = append(t.ForwardStack, t.Dir)
	}
	a.loadDirInternal(t, t.HostID, prev, "")
}

func (a *App) goForward(t *Tab) {
	if len(t.ForwardStack) == 0 {
		return
	}
	next := t.ForwardStack[len(t.ForwardStack)-1]
	t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
	if t.Dir != "" {
		t.BackStack = append(t.BackStack, t.Dir)
	}
	a.loadDirInternal(t, t.HostID, next, "")
}

func (a *App) navigateCategory(t *Tab, cat store.Category) {
	t.CategoryID = cat.ID
	t.CategoryLbl = cat.Name
	t.FilterText = ""
	t.PathEditing = false
	t.PathErr = ""
	t.SelectedIdx = 0
	a.loadTab(t)
	a.syncPreview()
}

func (a *App) startPathEdit(t *Tab) {
	if t == nil {
		return
	}
	disp := t.Dir
	if disp == "" {
		disp = a.homeDir
	}
	if a.homeDir != "" && (disp == a.homeDir || strings.HasPrefix(disp, a.homeDir+string(os.PathSeparator))) {
		disp = "~" + disp[len(a.homeDir):]
	}
	t.PathInput = disp
	t.PathErr = ""
	t.PathEditing = true
	t.PathFocusReq = true
}

func (a *App) cancelPathEdit(t *Tab) {
	if t == nil {
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
}

func (a *App) submitPathInput(t *Tab) {
	if t == nil {
		return
	}
	raw := strings.TrimSpace(t.PathInput)
	if raw == "" {
		a.cancelPathEdit(t)
		return
	}
	resolved := raw
	if resolved == "~" {
		if a.homeDir != "" {
			resolved = a.homeDir
		}
	} else if strings.HasPrefix(resolved, "~/") && a.homeDir != "" {
		resolved = filepath.Join(a.homeDir, resolved[2:])
	} else if !filepath.IsAbs(resolved) && t.Dir != "" {
		resolved = filepath.Join(t.Dir, resolved)
	}
	resolved = filepath.Clean(resolved)

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.PathErr = "Host unavailable"
		return
	}
	ent, err := p.Stat(context.Background(), resolved)
	if err != nil {
		t.PathErr = "Path not found: " + raw
		a.statusNote = t.PathErr
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
	if ent.IsDir {
		a.navigateTo(t, t.HostID, resolved, "")
	} else {
		a.navigateTo(t, t.HostID, filepath.Dir(resolved), resolved)
	}
}

func (a *App) selectedEntry(t *Tab) (provider.Entry, bool) {
	if t == nil || len(t.Filtered) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.Filtered) {
		return provider.Entry{}, false
	}
	return t.Filtered[t.SelectedIdx], true
}

func (a *App) syncPreview() {
	if !a.showPreview {
		return
	}
	ent, ok := a.selectedEntry(a.activePaneTab())
	if !ok {
		a.previewPlan = preview.Plan{Kind: preview.KindNative}
		a.editMode = false
		a.dirSummary = ""
		a.nativeTextBody = ""
		return
	}
	if ent.IsDir {
		a.previewPlan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		a.editMode = false
		a.nativeTextBody = ""
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if sub, err := p.ListDir(context.Background(), ent.Path); err == nil {
				a.dirSummary = fmt.Sprintf("%d items inside", len(sub))
			} else {
				a.dirSummary = "Unable to inspect directory"
			}
		}
		return
	}

	if p, ok := a.eng.Registry.Get(ent.HostID); ok {
		if full, err := p.Stat(context.Background(), ent.Path); err == nil {
			ent = full
		}
	}
	plan := a.eng.Preview.Resolve(ent)
	a.previewPlan = plan
	a.editMode = false
	a.imageZoomWebView = false
	a.nativeTextBody = ""
	a.loadPreviewAIMeta(ent)
	a.loadFileInspectInfo(ent)
	if (plan.Kind == preview.KindWebView || plan.Kind == preview.KindCLI) && a.wv != nil && plan.URL != a.previewURL {
		a.previewURL = plan.URL
		_ = a.wv.Page().LoadURL(plan.URL)
	} else if a.wv == nil && (strings.HasPrefix(ent.MimeType, "text/") || ent.MimeType == "application/json") {
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if rc, _, err := p.OpenRead(context.Background(), ent.Path, provider.ReadRange{Length: 8192}); err == nil {
				buf := make([]byte, 8192)
				n, _ := rc.Read(buf)
				rc.Close()
				a.nativeTextBody = string(buf[:n])
			}
		}
	}
}

func (a *App) setEditMode(enabled bool) {
	if !a.previewPlan.Editable {
		return
	}
	a.editMode = enabled
	a.eng.Preview.SetEditEnabled(enabled)
	if a.wv != nil {
		flag := "false"
		if enabled {
			flag = "true"
		}
		_, _ = a.wv.Page().Eval("window.sonarSetEditMode && window.sonarSetEditMode(" + flag + ")")
	}
}

func (a *App) toggleTheme() {
	if a.palette.Dark {
		a.palette = theme.Light
	} else {
		a.palette = theme.Dark
	}
	a.uiTheme = theme.MyGoTheme(a.palette)
	a.eng.Preview.SetTheme(a.palette.Name)
	a.saveConfigAsync()
	if a.wv != nil {
		_ = a.wv.SetBackgroundColor(a.palette.CanvasHex)
		a.previewURL = ""
		a.syncPreview()
	}
}

func (a *App) runQuickSearch() {
	a.quickLastQ = a.quickQuery
	a.quickHits = a.eng.Search.Search(context.Background(), a.quickQuery, 24)
	if a.quickSelected >= len(a.quickHits) {
		a.quickSelected = max(0, len(a.quickHits)-1)
	}
}

func (a *App) activateQuickHit(hit search.Hit) {
	a.quickOpen = false
	targetDir := hit.Path
	selectPath := ""
	if !hit.IsDir {
		targetDir = filepath.Dir(hit.Path)
		selectPath = hit.Path
	}
	a.navigateTo(a.activePaneTab(), hit.HostID, targetDir, selectPath)
	a.eng.Search.RecordVisit(context.Background(), hit.HostID, hit.Path)
}

func (a *App) openEntry(t *Tab, ent provider.Entry) {
	if ent.IsDir {
		a.navigateTo(t, ent.HostID, ent.Path, "")
		return
	}
	if ent.HostID == provider.LocalHostID {
		_ = mygo.Shell.OpenPath(ent.Path)
	}
}

func (a *App) openInNewTab(ent provider.Entry) {
	dir := ent.Path
	sel := ""
	if !ent.IsDir {
		dir = filepath.Dir(ent.Path)
		sel = ent.Path
	}
	nt := &Tab{HostID: ent.HostID, Dir: dir}
	a.tabs = append(a.tabs, nt)
	a.activeTab = len(a.tabs) - 1
	a.rightFocused = false
	a.loadDirInternal(nt, ent.HostID, dir, sel)
}

func (a *App) openInTerminal(path string, isDir bool) {
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	if err := fileops.OpenInTerminal(dir, a.eng.Config.TerminalCmd); err != nil {
		a.statusNote = err.Error()
	}
}

func (a *App) copySelectedToClipboard(t *Tab, cut bool) {
	ent, ok := a.selectedEntry(t)
	if !ok {
		return
	}
	a.clipboard = &FileClipboard{
		HostID: ent.HostID,
		Path:   ent.Path,
		IsCut:  cut,
	}
	verb := "Copied"
	if cut {
		verb = "Cut"
	}
	a.statusNote = fmt.Sprintf("%s %s", verb, ent.Name)
}

func (a *App) pasteClipboard(t *Tab) {
	if a.clipboard == nil || t == nil || t.CategoryID != "" {
		return
	}
	cb := a.clipboard
	if cb.HostID != t.HostID {
		dstPath := filepath.Join(t.Dir, filepath.Base(cb.Path))
		if err := a.eng.FileOps.CrossHostCopy(context.Background(), cb.HostID, cb.Path, t.HostID, dstPath); err != nil {
			a.statusNote = "Cross-host transfer failed: " + err.Error()
			return
		}
		if cb.IsCut {
			_ = a.eng.FileOps.Trash(context.Background(), cb.HostID, cb.Path)
			a.clipboard = nil
		}
		a.statusNote = fmt.Sprintf("Transferred %s to @%s", filepath.Base(dstPath), t.HostID)
		a.reloadVisibleTabs()
		return
	}
	dstPath := uniqueTargetPath(t.Dir, filepath.Base(cb.Path))
	var err error
	if cb.IsCut {
		err = a.eng.FileOps.Rename(context.Background(), t.HostID, cb.Path, dstPath)
		if err == nil {
			a.clipboard = nil
			a.statusNote = "Moved " + filepath.Base(dstPath)
		}
	} else {
		err = a.eng.FileOps.Copy(context.Background(), t.HostID, cb.Path, dstPath)
		if err == nil {
			a.statusNote = "Pasted " + filepath.Base(dstPath)
		}
	}
	if err != nil {
		a.statusNote = "Paste failed: " + err.Error()
		return
	}
	a.reloadVisibleTabs()
}

func uniqueTargetPath(dir, name string) string {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		cand := filepath.Join(dir, stem+suffix+ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext))
}

func (a *App) trashSelected(t *Tab) {
	ent, ok := a.selectedEntry(t)
	if !ok {
		return
	}
	if err := a.eng.FileOps.Trash(context.Background(), ent.HostID, ent.Path); err != nil {
		a.statusNote = "Trash failed: " + err.Error()
		return
	}
	a.statusNote = "Moved to Trash: " + ent.Name
	a.reloadVisibleTabs()
}

// View builds the full MyGo Native UI frame.
func (a *App) View(c *ui.Context) {
	c.SetTheme(a.uiTheme)
	c.SetMenuPresentation(ui.PopoverMenus)
	a.handleShortcuts(c)

	p := a.palette
	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Main 3-pane body
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			if a.showSidebar {
				ui.Split(c, &a.sidebarWidth,
					func() { a.viewSidebar(c) },
					func() { a.viewCenterAndPreview(c) },
				).Fill().SplitLimits(ui.SplitLimits{FirstMin: 180, FirstMax: 320}).SplitReset(224)
			} else {
				a.viewCenterAndPreview(c)
			}
		})

		// Status bar
		a.viewStatusBar(c)
	})

	// Quick-Jump fuzzy search modal overlay
	if a.quickOpen {
		ui.Modal(c, &a.quickOpen, func() {
			a.viewQuickJumpModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// File Action Modal (Rename / New Folder / New File)
	if a.dialogOpen {
		ui.Modal(c, &a.dialogOpen, func() {
			a.viewActionDialog(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// Organize Folder Diff Modal (v0.2)
	if a.organizeOpen {
		ui.Modal(c, &a.organizeOpen, func() {
			a.viewOrganizeModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// AI Settings Modal (v0.2)
	if a.aiSettingsOpen {
		ui.Modal(c, &a.aiSettingsOpen, func() {
			a.viewAISettingsModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// Add Remote Host Modal (v0.3)
	if a.addHostOpen {
		ui.Modal(c, &a.addHostOpen, func() {
			a.viewAddHostModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}
}

func (a *App) handleShortcuts(c *ui.Context) {
	// If Rename / New Folder / New File dialog is open, handle Enter / Escape only.
	if a.dialogOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitDialog()
		}
		return
	}
	if a.organizeOpen || a.aiSettingsOpen || a.addHostOpen {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.openAISettingsModal()
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyL) {
		a.quickOpen = false
		a.startPathEdit(a.activePaneTab())
		return
	}
	if at := a.activePaneTab(); at != nil && at.PathEditing {
		if c.Shortcut(0, ui.KeyEscape) {
			a.cancelPathEdit(at)
			return
		}
	}

	// Global app shortcuts
	if c.Shortcut(ui.Cmd, ui.KeyK) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyF) {
		a.quickOpen = !a.quickOpen
		if a.quickOpen {
			a.quickSelected = 0
			a.runQuickSearch()
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyB) {
		a.showSidebar = !a.showSidebar
	}
	if c.Shortcut(ui.Cmd, ui.KeyP) {
		a.showPreview = !a.showPreview
		if a.showPreview {
			a.syncPreview()
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
		a.dualPane = !a.dualPane
		if !a.dualPane {
			a.rightFocused = false
		}
	}
	if c.Shortcut(ui.Cmd, ui.Key1) {
		a.viewMode = ViewList
	}
	if c.Shortcut(ui.Cmd, ui.Key2) {
		a.viewMode = ViewGrid
	}
	if c.Shortcut(ui.Cmd, ui.KeyT) {
		t := &Tab{HostID: a.curTab().HostID, Dir: a.curTab().Dir}
		a.tabs = append(a.tabs, t)
		a.activeTab = len(a.tabs) - 1
		a.rightFocused = false
		a.loadTab(t)
	}
	if c.Shortcut(ui.Cmd, ui.KeyW) && len(a.tabs) > 1 {
		a.tabs = append(a.tabs[:a.activeTab], a.tabs[a.activeTab+1:]...)
		if a.activeTab >= len(a.tabs) {
			a.activeTab = len(a.tabs) - 1
		}
		a.syncPreview()
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		if lbl, err := a.eng.FileOps.Undo(context.Background()); err == nil {
			a.statusNote = "Undid: " + lbl
			a.reloadVisibleTabs()
		}
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyPeriod) {
		a.showHidden = !a.showHidden
		a.applyFilterAndSort(a.curTab())
		if a.dualPane && a.rightTab != nil {
			a.applyFilterAndSort(a.rightTab)
		}
		a.saveConfigAsync()
	}

	// Quick-Jump navigation shortcuts
	if a.quickOpen {
		if c.Shortcut(0, ui.KeyDown) || c.Shortcut(ui.Ctrl, ui.KeyN) {
			if a.quickSelected+1 < len(a.quickHits) {
				a.quickSelected++
				a.quickList.ScrollIntoView(a.quickSelected)
			}
		}
		if c.Shortcut(0, ui.KeyUp) || c.Shortcut(ui.Ctrl, ui.KeyP) {
			if a.quickSelected > 0 {
				a.quickSelected--
				a.quickList.ScrollIntoView(a.quickSelected)
			}
		}
		if c.Shortcut(0, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			a.activateQuickHit(a.quickHits[a.quickSelected])
		}
		if c.Shortcut(ui.Cmd, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			hit := a.quickHits[a.quickSelected]
			a.quickOpen = false
			if hit.HostID == provider.LocalHostID {
				_ = mygo.Shell.OpenPath(hit.Path)
			}
		}
		if c.Shortcut(ui.Alt, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			hit := a.quickHits[a.quickSelected]
			a.quickOpen = false
			a.openInTerminal(hit.Path, hit.IsDir)
		}
		return
	}

	// Skip file shortcuts while typing in a TextInput
	if c.FocusTakesText() {
		return
	}

	t := a.activePaneTab()

	// History Back / Forward
	if c.Shortcut(ui.Cmd, ui.KeyBracketLeft) || c.Shortcut(0, ui.KeyBack) {
		a.goBack(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyBracketRight) || c.Shortcut(0, ui.KeyForward) {
		a.goForward(t)
		return
	}

	// File operations shortcuts
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyN) {
		a.openNewFolderDialog(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.openNewFileDialog(t)
		return
	}
	if c.Shortcut(0, ui.KeyF2) || c.Shortcut(ui.Cmd, ui.KeyR) {
		if ent, ok := a.selectedEntry(t); ok {
			a.openRenameDialog(t, ent)
		}
		return
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyC) {
		if ent, ok := a.selectedEntry(t); ok {
			c.WriteClipboard(ent.Path)
			a.statusNote = "Copied path"
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyC) {
		a.copySelectedToClipboard(t, false)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyX) {
		a.copySelectedToClipboard(t, true)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyV) {
		a.pasteClipboard(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete) {
		a.trashSelected(t)
		return
	}

	// List / Grid navigation (+ optional Vim keys)
	moveDown := c.Shortcut(0, ui.KeyDown) || (a.vimMode && c.Shortcut(0, ui.KeyJ))
	moveUp := c.Shortcut(0, ui.KeyUp) || (a.vimMode && c.Shortcut(0, ui.KeyK))
	goParent := c.Shortcut(0, ui.KeyBackspace) || (a.vimMode && c.Shortcut(0, ui.KeyH))
	openSel := c.Shortcut(0, ui.KeyEnter) || (a.vimMode && c.Shortcut(0, ui.KeyL))

	if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
		t.SelectedIdx++
		t.ListState.ScrollIntoView(t.SelectedIdx)
		t.GridState.ScrollIntoView(t.SelectedIdx)
		a.syncPreview()
	}
	if moveUp && t.SelectedIdx > 0 {
		t.SelectedIdx--
		t.ListState.ScrollIntoView(t.SelectedIdx)
		t.GridState.ScrollIntoView(t.SelectedIdx)
		a.syncPreview()
	}
	if goParent && t.CategoryID == "" {
		parent := filepath.Dir(t.Dir)
		if parent != t.Dir {
			a.navigateTo(t, t.HostID, parent, t.Dir)
		}
	}
	if openSel {
		if ent, ok := a.selectedEntry(t); ok {
			a.openEntry(t, ent)
		}
	}
	if c.Shortcut(0, ui.KeySpace) {
		a.showPreview = !a.showPreview
		if a.showPreview {
			a.syncPreview()
		}
	}
}
