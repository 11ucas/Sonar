package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/smart-finder/smart-finder/internal/engine"
	"github.com/smart-finder/smart-finder/internal/fileops"
	"github.com/smart-finder/smart-finder/internal/preview"
	"github.com/smart-finder/smart-finder/internal/provider"
	"github.com/smart-finder/smart-finder/internal/search"
	"github.com/smart-finder/smart-finder/internal/store"
	"github.com/smart-finder/smart-finder/internal/ui/theme"
)

type Tab struct {
	HostID      provider.HostID
	Dir         string
	CategoryID  string // non-empty when viewing an AI smart category
	CategoryLbl string
	Entries     []provider.Entry
	Filtered    []provider.Entry
	SelectedIdx int
	FilterText  string
	ListState   ui.ListState
	History     []string
	ErrMsg      string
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

// App holds the full reactive state of the Smart Finder main desktop window.
type App struct {
	eng *engine.Engine
	win *mygo.Window
	wv  *mygo.WebView // single reused embedded WebView for right preview pane

	palette theme.Palette
	uiTheme *ui.Theme

	// Layout state
	sidebarWidth float32
	previewWidth float32
	showSidebar  bool
	showPreview  bool
	dualPane     bool
	vimMode      bool
	showHidden   bool

	// Navigation & Tabs
	tabs      []*Tab
	activeTab int
	rightTab  *Tab // used when dualPane is true
	homeDir   string
	favorites []favoriteItem
	cats      []store.Category

	// Preview state
	previewPlan    preview.Plan
	previewURL     string
	editMode       bool
	dirSummary     string
	nativeTextBody string

	// Quick-Jump fuzzy search modal state
	quickOpen     bool
	quickQuery    string
	quickLastQ    string
	quickHits     []search.Hit
	quickSelected int
	quickList     ui.ListState

	// Inline status toast
	statusNote string
}

func NewApp(eng *engine.Engine, startDir string) *App {
	home, _ := os.UserHomeDir()
	if startDir == "" {
		startDir = engine.DefaultStartDir()
	}
	p := theme.ForName(eng.Config.Theme)
	a := &App{
		eng:          eng,
		palette:      p,
		uiTheme:      theme.MyGoTheme(p),
		sidebarWidth: 224,
		previewWidth: 400,
		showSidebar:  true,
		showPreview:  true,
		vimMode:      eng.Config.VimMode,
		showHidden:   eng.Config.ShowHidden,
		homeDir:      home,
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
				a.loadTab(a.curTab())
			})
		}
	})
	a.syncPreview()
}

// OpenQuickJump opens the fuzzy search overlay (callable from global hotkey or menu).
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

func (a *App) curTab() *Tab {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		a.activeTab = 0
	}
	return a.tabs[a.activeTab]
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
		a.applyFilter(t)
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
	a.applyFilter(t)
	if t == a.curTab() {
		a.syncPreview()
	}
}

func (a *App) applyFilter(t *Tab) {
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
	t.Filtered = out
	if t.SelectedIdx >= len(t.Filtered) {
		t.SelectedIdx = max(0, len(t.Filtered)-1)
	}
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	if t.Dir != "" && t.Dir != dir {
		t.History = append(t.History, t.Dir)
		if len(t.History) > 30 {
			t.History = t.History[1:]
		}
	}
	t.HostID = hostID
	t.Dir = filepath.Clean(dir)
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.FilterText = ""
	t.SelectedIdx = 0
	a.loadTab(t)
	if selectFile != "" {
		for i, e := range t.Filtered {
			if e.Path == selectFile || e.Name == filepath.Base(selectFile) {
				t.SelectedIdx = i
				t.ListState.ScrollIntoView(i)
				break
			}
		}
	}
	a.eng.Search.RecordVisit(context.Background(), hostID, t.Dir)
	if t == a.curTab() {
		a.syncPreview()
	}
}

func (a *App) navigateCategory(t *Tab, cat store.Category) {
	t.CategoryID = cat.ID
	t.CategoryLbl = cat.Name
	t.FilterText = ""
	t.SelectedIdx = 0
	a.loadTab(t)
	a.syncPreview()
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
	ent, ok := a.selectedEntry(a.curTab())
	if !ok {
		a.previewPlan = preview.Plan{Kind: preview.KindNative}
		a.editMode = false
		a.dirSummary = ""
		return
	}
	if ent.IsDir {
		a.previewPlan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		a.editMode = false
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if sub, err := p.ListDir(context.Background(), ent.Path); err == nil {
				a.dirSummary = fmt.Sprintf("%d items inside", len(sub))
			} else {
				a.dirSummary = "Unable to inspect directory"
			}
		}
		return
	}

	// Ensure full stat with MIME sniffing for accurate plugin routing.
	if p, ok := a.eng.Registry.Get(ent.HostID); ok {
		if full, err := p.Stat(context.Background(), ent.Path); err == nil {
			ent = full
		}
	}
	plan := a.eng.Preview.Resolve(ent)
	a.previewPlan = plan
	a.editMode = false
	a.nativeTextBody = ""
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
		_, _ = a.wv.Page().Eval("window.sfSetEditMode && window.sfSetEditMode(" + flag + ")")
	}
}

func (a *App) toggleTheme() {
	if a.palette.Dark {
		a.palette = theme.Light
	} else {
		a.palette = theme.Dark
	}
	a.uiTheme = theme.MyGoTheme(a.palette)
	a.eng.Config.Theme = a.palette.Name
	a.eng.Preview.SetTheme(a.palette.Name)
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
	a.navigateTo(a.curTab(), hit.HostID, targetDir, selectPath)
	a.eng.Search.RecordVisit(context.Background(), hit.HostID, hit.Path)
}

func (a *App) openEntry(ent provider.Entry) {
	if ent.IsDir {
		a.navigateTo(a.curTab(), ent.HostID, ent.Path, "")
		return
	}
	if ent.HostID == provider.LocalHostID {
		_ = mygo.Shell.OpenPath(ent.Path)
	}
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

// View builds the full MyGo Native UI frame.
func (a *App) View(c *ui.Context) {
	c.SetTheme(a.uiTheme)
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
}

func (a *App) handleShortcuts(c *ui.Context) {
	// Global app shortcuts (always active)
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
	}
	if c.Shortcut(ui.Cmd, ui.KeyT) {
		t := &Tab{HostID: a.curTab().HostID, Dir: a.curTab().Dir}
		a.tabs = append(a.tabs, t)
		a.activeTab = len(a.tabs) - 1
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
			a.loadTab(a.curTab())
		}
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyPeriod) {
		a.showHidden = !a.showHidden
		a.applyFilter(a.curTab())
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

	// File list navigation (skip bare keys when typing in a text field)
	if c.FocusTakesText() {
		return
	}
	t := a.curTab()
	moveDown := c.Shortcut(0, ui.KeyDown) || (a.vimMode && c.Shortcut(0, ui.KeyJ))
	moveUp := c.Shortcut(0, ui.KeyUp) || (a.vimMode && c.Shortcut(0, ui.KeyK))
	goParent := c.Shortcut(0, ui.KeyBackspace) || (a.vimMode && c.Shortcut(0, ui.KeyH))
	openSel := c.Shortcut(0, ui.KeyEnter) || (a.vimMode && c.Shortcut(0, ui.KeyL))

	if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
		t.SelectedIdx++
		t.ListState.ScrollIntoView(t.SelectedIdx)
		a.syncPreview()
	}
	if moveUp && t.SelectedIdx > 0 {
		t.SelectedIdx--
		t.ListState.ScrollIntoView(t.SelectedIdx)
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
			a.openEntry(ent)
		}
	}
	if c.Shortcut(0, ui.KeySpace) {
		a.showPreview = !a.showPreview
		if a.showPreview {
			a.syncPreview()
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete) {
		if ent, ok := a.selectedEntry(t); ok {
			if err := a.eng.FileOps.Trash(context.Background(), ent.HostID, ent.Path); err == nil {
				a.statusNote = "Moved to Trash: " + ent.Name
				a.loadTab(t)
			} else {
				a.statusNote = "Trash failed: " + err.Error()
			}
		}
	}
}

func (a *App) viewSidebar(c *ui.Context) {
	p := a.palette
	t := a.curTab()

	ui.Column(c).Fill().Background(p.BgSidebar).Children(func() {
		// Brand header
		ui.Row(c).Height(42).PaddingX(12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, theme.IconLogo).Size(16, 16).TextColor(p.TextPrimary)
			ui.Text(c, "Smart Finder").FontSize(13).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			if a.iconBtn(c, theme.IconSidebar, "Toggle sidebar (⌘B)").Clicked() {
				a.showSidebar = false
			}
			if a.iconBtn(c, theme.IconSearch, "Quick Jump (⌘K)").Clicked() {
				a.quickOpen = true
				a.quickSelected = 0
				a.runQuickSearch()
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(6, 8, 16, 8).Gap(2).Children(func() {
				// FAVORITES
				a.sidebarSectionLabel(c, "Favorites")
				for _, fav := range a.favorites {
					active := t.CategoryID == "" && t.Dir == fav.Path
					if a.sidebarRow(c, fav.Icon, fav.Label, 0, active, ui.Color{}).Clicked() {
						a.navigateTo(t, provider.LocalHostID, fav.Path, "")
					}
				}

				// AI CATEGORIES
				a.sidebarSectionLabel(c, "AI Categories")
				for _, cat := range a.cats {
					active := t.CategoryID == cat.ID
					ic := categoryIcon(cat.Icon)
					if a.sidebarRow(c, ic, cat.Name, cat.Count, active, ui.Color{}).Clicked() {
						a.navigateCategory(t, cat)
					}
				}

				// DEVICES (local + future remote hosts)
				a.sidebarSectionLabel(c, "Devices")
				for _, h := range a.eng.Registry.Hosts() {
					dotColor := p.TextMuted
					if h.Online {
						dotColor = p.AccentSuccess
					}
					active := t.HostID == h.ID && t.CategoryID == "" && t.Dir == a.homeDir
					if a.sidebarRow(c, theme.IconDevice, h.Name, 0, active, dotColor).Clicked() {
						a.navigateTo(t, h.ID, a.homeDir, "")
					}
				}

				// COMPACT DIRECTORY TREE (siblings/children of active directory)
				if t.CategoryID == "" {
					a.sidebarSectionLabel(c, "Folders")
					parent := filepath.Dir(t.Dir)
					if parent != t.Dir {
						if a.sidebarRow(c, theme.IconFolder, ".. ("+filepath.Base(parent)+")", 0, false, ui.Color{}).Clicked() {
							a.navigateTo(t, t.HostID, parent, t.Dir)
						}
					}
					shown := 0
					for _, e := range t.Entries {
						if !e.IsDir || (!a.showHidden && e.IsHidden) {
							continue
						}
						if shown >= 12 {
							break
						}
						shown++
						if a.sidebarRow(c, theme.IconFolder, e.Name, 0, false, ui.Color{}).Clicked() {
							a.navigateTo(t, t.HostID, e.Path, "")
						}
					}
				}
			})
		})
	})
}

func (a *App) sidebarSectionLabel(c *ui.Context, title string) {
	ui.Box(c).Padding(12, 8, 4, 8).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted)
	})
}

func (a *App) sidebarRow(c *ui.Context, icon *ui.SVG, label string, count int, active bool, statusDot ui.Color) ui.Element {
	p := a.palette
	bg := ui.Color{}
	textCol := p.TextSecondary
	if active {
		bg = p.BgActive
		textCol = p.TextPrimary
	}
	row := ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	if active {
		row.Background(bg)
	}
	return row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(textCol)
		}
		ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if count > 0 {
			ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg).Children(func() {
				ui.Text(c, fmt.Sprint(count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
			})
		}
		if statusDot != (ui.Color{}) {
			ui.Box(c).Size(6, 6).Radius(99).Background(statusDot)
		}
	})
}

func (a *App) viewCenterAndPreview(c *ui.Context) {
	if a.showPreview {
		ui.Split(c, &a.previewWidth,
			func() { a.viewWorkspace(c) },
			func() { a.viewPreviewPane(c) },
		).Fill().SplitSecond().SplitLimits(ui.SplitLimits{FirstMin: 320, SecondMin: 280, SecondMax: 720}).SplitReset(400)
	} else {
		a.viewWorkspace(c)
	}
}

func (a *App) viewWorkspace(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Top Tab Bar
		ui.Row(c).FillWidth().Height(42).PaddingX(10).AlignItems(ui.Center).Gap(6).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			if !a.showSidebar {
				if a.iconBtn(c, theme.IconSidebar, "Show sidebar (⌘B)").Clicked() {
					a.showSidebar = true
				}
			}
			for i, tab := range a.tabs {
				idx := i
				active := idx == a.activeTab
				bg := ui.Color{}
				fg := p.TextSecondary
				if active {
					bg = p.BgActive
					fg = p.TextPrimary
				}
				el := ui.Row(c).Height(28).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
				if active {
					el.Background(bg)
				}
				el.Children(func() {
					ui.Icon(c, theme.IconFolder).Size(13, 13).TextColor(fg)
					ui.Text(c, tab.Title()).FontSize(12.5).TextColor(fg).SingleLine()
					if len(a.tabs) > 1 {
						closeBtn := ui.Box(c).Padding(2).Radius(4).Cursor(ui.CursorPointer).Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
						})
						if closeBtn.Clicked() {
							a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
							if a.activeTab >= len(a.tabs) {
								a.activeTab = len(a.tabs) - 1
							}
							a.syncPreview()
						}
					}
				})
				if el.Clicked() {
					a.activeTab = idx
					a.syncPreview()
				}
			}
			if a.iconBtn(c, theme.IconPlus, "New Tab (⌘T)").Clicked() {
				nt := &Tab{HostID: a.curTab().HostID, Dir: a.curTab().Dir}
				a.tabs = append(a.tabs, nt)
				a.activeTab = len(a.tabs) - 1
				a.loadTab(nt)
			}
			ui.Spacer(c)
			if a.pillToggle(c, "Split", a.dualPane).Clicked() {
				a.dualPane = !a.dualPane
			}
			if a.pillToggle(c, "Vim", a.vimMode).Clicked() {
				a.vimMode = !a.vimMode
			}
			themeLabel := "Light"
			if !a.palette.Dark {
				themeLabel = "Dark"
			}
			if a.pillToggle(c, themeLabel, false).Clicked() {
				a.toggleTheme()
			}
			if a.iconBtn(c, theme.IconPreview, "Toggle Preview (Space)").Clicked() {
				a.showPreview = !a.showPreview
				if a.showPreview {
					a.syncPreview()
				}
			}
		})

		// File Pane(s): single or optional dual-pane split
		if a.dualPane {
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				ui.Box(c).Grow(1).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
					a.viewFilePane(c, a.curTab(), true)
				})
				ui.Box(c).Grow(1).FillHeight().Children(func() {
					a.viewFilePane(c, a.rightTab, false)
				})
			})
		} else {
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				a.viewFilePane(c, a.curTab(), true)
			})
		}
	})
}

func (a *App) viewFilePane(c *ui.Context, t *Tab, primary bool) {
	p := a.palette
	ui.Column(c).Fill().Padding(10, 14, 0, 14).Gap(8).Children(func() {
		// Breadcrumb bar
		ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Gap(4).Children(func() {
			if t.CategoryID != "" {
				ui.Text(c, "AI Category").FontSize(12).TextColor(p.TextMuted)
				ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
				ui.Text(c, t.CategoryLbl).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
			} else {
				segs := breadcrumbSegments(t.Dir, a.homeDir)
				for i, seg := range segs {
					if i > 0 {
						ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
					}
					col := p.TextSecondary
					if i == len(segs)-1 {
						col = p.TextPrimary
					}
					btn := ui.Box(c).Padding(2, 4).Radius(4).Cursor(ui.CursorPointer).Children(func() {
						ui.Text(c, seg.label).FontSize(12.5).TextColor(col).SingleLine()
					})
					if btn.Clicked() {
						a.navigateTo(t, t.HostID, seg.path, "")
					}
				}
			}
			ui.Spacer(c)
			if primary && a.iconBtn(c, theme.IconTerminal, "Open folder in Terminal").Clicked() {
				a.openInTerminal(t.Dir, true)
			}
		})

		// Inline filter / quick-jump trigger input
		ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).Gap(8).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(p.TextMuted)
			prev := t.FilterText
			inp := ui.TextInput(c, &t.FilterText).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder("Filter folder, or press ⌘K for fuzzy jump (/ # ? @)...")
			if t.FilterText != prev {
				a.applyFilter(t)
				if primary {
					a.syncPreview()
				}
			}
			_ = inp
			kbd := ui.Box(c).Padding(2, 6).Radius(4).Background(p.BgKbd).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "⌘K").FontSize(11).TextColor(p.TextMuted)
			})
			if kbd.Clicked() {
				a.quickOpen = true
				a.quickSelected = 0
				a.runQuickSearch()
			}
		})

		compactCols := a.dualPane

		// Column header
		ui.Row(c).FillWidth().Height(26).PaddingX(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Text(c, "Name").FontSize(11.5).TextColor(p.TextMuted).Grow(1)
			if !compactCols {
				ui.Text(c, "Tag").FontSize(11.5).TextColor(p.TextMuted).Width(74)
			}
			ui.Text(c, "Size").FontSize(11.5).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
			if !compactCols {
				ui.Text(c, "Modified").FontSize(11.5).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
			}
		})

		if t.ErrMsg != "" {
			ui.Box(c).Padding(16).Children(func() {
				ui.Text(c, "Error: "+t.ErrMsg).FontSize(12.5).TextColor(p.AccentDanger)
			})
			return
		}
		if len(t.Filtered) == 0 {
			ui.Box(c).Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Empty directory or no matching files").FontSize(13).TextColor(p.TextMuted)
			})
			return
		}

		// Virtualized File List
		ui.List(c, &t.ListState, len(t.Filtered), func(i int) {
			ent := t.Filtered[i]
			selected := i == t.SelectedIdx
			row := ui.Row(c).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
			if selected {
				row.Background(p.BgActive)
			}
			row.Children(func() {
				ic := entryIcon(ent)
				icCol := p.TextSecondary
				if selected {
					icCol = p.TextPrimary
				}
				ui.Icon(c, ic).Size(15, 15).TextColor(icCol)
				ui.Text(c, ent.Name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)

				if !compactCols {
					// Subtle monochrome tag pill
					tagBox := ui.Box(c).Width(74).AlignItems(ui.Start)
					tagBox.Children(func() {
						if tag := entryTag(ent); tag != "" {
							ui.Box(c).Padding(1, 6).Radius(99).Border(1, p.BorderDefault).Children(func() {
								ui.Text(c, "#"+tag).FontSize(10.5).TextColor(p.TextSecondary)
							})
						}
					})
				}

				sizeTxt := "--"
				if !ent.IsDir {
					sizeTxt = formatSize(ent.Size)
				}
				ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
				if !compactCols {
					ui.Text(c, formatRelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
				}
			})
			if row.DoubleClicked() {
				t.SelectedIdx = i
				a.openEntry(ent)
			} else if row.Clicked() {
				t.SelectedIdx = i
				if primary {
					a.syncPreview()
				}
			}
		}).Grow(1).FillWidth()
	})
}

func (a *App) viewPreviewPane(c *ui.Context) {
	p := a.palette
	plan := a.previewPlan
	ent := plan.Entry

	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Top Preview Header
		ui.Row(c).FillWidth().Height(42).PaddingX(14).AlignItems(ui.Center).Gap(8).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			title := "Preview"
			if ent.Name != "" {
				title = ent.Name
			}
			ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
			if plan.PluginName != "" {
				ui.Box(c).Padding(2, 7).Radius(5).Border(1, p.BorderDefault).Children(func() {
					ui.Text(c, plan.PluginName).FontSize(11).TextColor(p.TextSecondary)
				})
			}
		})

		// Secondary Action Strip (Preview/Edit segmented toggle + Open/Terminal)
		if ent.Path != "" {
			ui.Row(c).FillWidth().Height(36).PaddingX(14).AlignItems(ui.Center).Gap(8).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				if plan.Editable {
					ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
						if a.segBtn(c, "Preview", !a.editMode).Clicked() {
							a.setEditMode(false)
						}
						if a.segBtn(c, "Edit", a.editMode).Clicked() {
							a.setEditMode(true)
						}
					})
				} else {
					meta := ent.MimeType
					if !ent.IsDir {
						meta = fmt.Sprintf("%s · %s", formatSize(ent.Size), ent.MimeType)
					}
					ui.Text(c, meta).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
				ui.Spacer(c)
				if a.iconBtn(c, theme.IconExternal, "Open in default app").Clicked() && ent.HostID == provider.LocalHostID {
					_ = mygo.Shell.OpenPath(ent.Path)
				}
				if a.iconBtn(c, theme.IconTerminal, "Open in Terminal").Clicked() {
					a.openInTerminal(ent.Path, ent.IsDir)
				}
			})
		}

		// Preview Content Area: Hybrid Native UI vs Embedded ui.WebView
		if (plan.Kind == preview.KindWebView || plan.Kind == preview.KindCLI) && a.wv != nil {
			ui.WebView(c, a.wv).Grow(1).FillWidth()
		} else {
			a.viewNativePreviewFallback(c, ent)
		}
	})
}

func (a *App) viewNativePreviewFallback(c *ui.Context, ent provider.Entry) {
	p := a.palette
	if a.nativeTextBody != "" {
		// Native text/code preview fallback when running without an OS WebView (e.g. minimal Linux/headless).
		lines := strings.Split(a.nativeTextBody, "\n")
		if len(lines) > 40 {
			lines = lines[:40]
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14).Gap(2).Children(func() {
				for idx, line := range lines {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Text(c, fmt.Sprintf("%3d", idx+1)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).Width(28).TextAlign(ui.End)
						ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
					})
				}
			})
		})
		return
	}

	ui.Column(c).Grow(1).FillWidth().Padding(24).Gap(12).AlignItems(ui.Start).Children(func() {
		if ent.Path == "" {
			ui.Text(c, "Select a file to preview").FontSize(13).TextColor(p.TextMuted)
			return
		}
		ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Icon(c, entryIcon(ent)).Size(28, 28).TextColor(p.TextSecondary)
		})
		ui.Text(c, ent.Name).FontSize(15).FontWeight(500).TextColor(p.TextPrimary)
		if ent.IsDir && a.dirSummary != "" {
			ui.Text(c, a.dirSummary).FontSize(12.5).TextColor(p.TextSecondary)
		}
		a.kvRow(c, "Path", ent.Path)
		if !ent.IsDir {
			a.kvRow(c, "Size", formatSize(ent.Size))
		}
		a.kvRow(c, "Type", ent.MimeType)
		a.kvRow(c, "Modified", ent.ModTime.Format("2006-01-02 15:04:05"))
	})
}

func (a *App) kvRow(c *ui.Context, k, v string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, k).FontSize(12).TextColor(a.palette.TextMuted).Width(68)
		ui.Text(c, v).FontSize(12).TextColor(a.palette.TextSecondary).Grow(1)
	})
}

func (a *App) viewQuickJumpModal(c *ui.Context) {
	p := a.palette
	pq := search.ParseQuery(a.quickQuery)

	ui.Column(c).Width(640).MaxHeight(450).Background(p.BgElevated).Children(func() {
		// Top Search Input + Mode Pills
		ui.Row(c).FillWidth().Height(48).PaddingX(14).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(16, 16).TextColor(p.TextSecondary)
			inp := ui.TextInput(c, &a.quickQuery).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder("Fuzzy jump path (e.g. sf/int/pv)...")
			if a.quickQuery != a.quickLastQ {
				a.quickSelected = 0
				a.runQuickSearch()
			}
			_ = inp
			a.modePill(c, "/ Dirs", pq.Mode == search.ModeDirsOnly, "/")
			a.modePill(c, "# AI", pq.Mode == search.ModeCategory, "#")
			a.modePill(c, "? Content", pq.Mode == search.ModeContent, "?")
			a.modePill(c, "@ Host", pq.Mode == search.ModeHost, "@")
		})

		// Section header
		ui.Row(c).FillWidth().Padding(8, 14, 4, 14).Children(func() {
			ui.Text(c, "BEST MATCHES · FRECENCY").FontSize(10.5).FontWeight(500).TextColor(p.TextMuted)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d hits", len(a.quickHits))).FontSize(10.5).TextColor(p.TextMuted)
		})

		// Results list
		if len(a.quickHits) == 0 {
			ui.Box(c).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "No matching paths in index").FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.List(c, &a.quickList, len(a.quickHits), func(i int) {
				hit := a.quickHits[i]
				sel := i == a.quickSelected
				row := ui.Row(c).FillWidth().Height(36).PaddingX(10).Gap(8).
					AlignItems(ui.Center).Radius(7).Cursor(ui.CursorPointer)
				if sel {
					row.Background(p.BgActive)
				}
				row.Children(func() {
					ic := theme.IconFile
					if hit.IsDir {
						ic = theme.IconFolder
					}
					ui.Icon(c, ic).Size(15, 15).TextColor(p.TextSecondary)
					ui.Text(c, hit.DisplayPath).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateStart().Grow(1)
					if len(hit.Tags) > 0 {
						ui.Box(c).Padding(1, 6).Radius(4).Border(1, p.BorderDefault).Children(func() {
							ui.Text(c, "#"+hit.Tags[0]).FontSize(10.5).TextColor(p.TextSecondary)
						})
					}
					ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgKbd).Children(func() {
						ui.Text(c, "@"+string(hit.HostID)).FontSize(10.5).TextColor(p.TextMuted)
					})
				})
				if row.Clicked() {
					a.activateQuickHit(hit)
				}
			}).Height(296).FillWidth().PaddingX(8).PaddingY(4)
		}

		// Footer shortcut hints
		ui.Row(c).FillWidth().Height(34).PaddingX(14).AlignItems(ui.Center).Gap(14).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			a.kbdHint(c, "↵", "Jump to Folder")
			a.kbdHint(c, "⌘↵", "Open")
			a.kbdHint(c, "⌥↵", "Terminal")
			ui.Spacer(c)
			a.kbdHint(c, "Esc", "Close")
		})
	})
}

func (a *App) modePill(c *ui.Context, label string, active bool, prefix string) {
	p := a.palette
	bg := p.BgInput
	fg := p.TextMuted
	if active {
		bg = p.BgActive
		fg = p.TextPrimary
	}
	b := ui.Box(c).Padding(2, 6).Radius(5).Background(bg).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(fg)
	})
	if b.Clicked() {
		a.quickQuery = prefix
		a.runQuickSearch()
	}
}

func (a *App) kbdHint(c *ui.Context, key, label string) {
	p := a.palette
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
			ui.Text(c, key).FontSize(10.5).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted)
	})
}

func (a *App) viewStatusBar(c *ui.Context) {
	p := a.palette
	t := a.curTab()
	st := a.eng.Indexer.Status()

	idxTxt := fmt.Sprintf("Index Ready · %d paths", st.Indexed)
	if st.Indexing {
		idxTxt = "Indexing..."
	}
	vimTxt := "VIM: OFF"
	if a.vimMode {
		vimTxt = "VIM: ON"
	}

	ui.Row(c).FillWidth().Height(26).PaddingX(12).AlignItems(ui.Center).Gap(12).
		Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
		ui.Text(c, fmt.Sprintf("%d items", len(t.Filtered))).FontSize(11).TextColor(p.TextMuted)
		if ent, ok := a.selectedEntry(t); ok && !ent.IsDir {
			ui.Text(c, "· "+formatSize(ent.Size)).FontSize(11).TextColor(p.TextMuted)
		}
		ui.Text(c, "· "+idxTxt).FontSize(11).TextColor(p.TextMuted)
		if a.statusNote != "" {
			ui.Text(c, "· "+a.statusNote).FontSize(11).TextColor(p.TextSecondary)
		}
		ui.Spacer(c)
		ui.Text(c, vimTxt).FontSize(11).TextColor(p.TextMuted)
		ui.Text(c, "⌘K Quick Jump").FontSize(11).TextColor(p.TextMuted)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	return ui.Box(c).Padding(5).Radius(6).Cursor(ui.CursorPointer).Tooltip(tip).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(a.palette.TextSecondary)
	})
}

func (a *App) pillToggle(c *ui.Context, label string, active bool) ui.Element {
	p := a.palette
	bg := ui.Color{}
	fg := p.TextMuted
	if active {
		bg = p.BgActive
		fg = p.TextPrimary
	}
	b := ui.Box(c).Padding(3, 8).Radius(5).Border(1, p.BorderSubtle).Cursor(ui.CursorPointer)
	if active {
		b.Background(bg)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(fg)
	})
}

func (a *App) segBtn(c *ui.Context, label string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(2, 9).Radius(5).Cursor(ui.CursorPointer)
	fg := p.TextMuted
	if active {
		b.Background(p.BgActive)
		fg = p.TextPrimary
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
}

type crumb struct {
	label string
	path  string
}

func breadcrumbSegments(dir, home string) []crumb {
	clean := filepath.Clean(dir)
	var out []crumb
	if home != "" && strings.HasPrefix(clean, home) {
		out = append(out, crumb{label: "~", path: home})
		rest := strings.TrimPrefix(clean[len(home):], string(os.PathSeparator))
		cur := home
		if rest != "" {
			for _, part := range strings.Split(rest, string(os.PathSeparator)) {
				cur = filepath.Join(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
		}
		return out
	}
	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := "/"
	out = append(out, crumb{label: "/", path: "/"})
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		out = append(out, crumb{label: part, path: cur})
	}
	return out
}

func buildFavorites(home string) []favoriteItem {
	items := []favoriteItem{}
	if home != "" {
		items = append(items, favoriteItem{Label: "Home", Path: home, Icon: theme.IconHome})
		for _, sub := range []struct {
			name string
			icon *ui.SVG
		}{
			{"Desktop", theme.IconDevice},
			{"Downloads", theme.IconDownload},
			{"Documents", theme.IconDoc},
			{"projects", theme.IconCode},
			{"Projects", theme.IconCode},
		} {
			p := filepath.Join(home, sub.name)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				items = append(items, favoriteItem{Label: sub.name, Path: p, Icon: sub.icon})
			}
		}
	}
	return items
}

func categoryIcon(icon string) *ui.SVG {
	switch icon {
	case "code":
		return theme.IconCode
	case "image":
		return theme.IconImage
	case "archive":
		return theme.IconArchive
	default:
		return theme.IconDoc
	}
}

func entryIcon(e provider.Entry) *ui.SVG {
	if e.IsDir {
		return theme.IconFolder
	}
	switch e.Ext {
	case ".go", ".rs", ".ts", ".tsx", ".js", ".py", ".json", ".yaml", ".yml", ".toml", ".sh":
		return theme.IconCode
	case ".md", ".txt", ".pdf", ".csv", ".tsv":
		return theme.IconDoc
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".mp4", ".mov":
		return theme.IconImage
	case ".zip", ".tar", ".gz", ".tgz", ".7z":
		return theme.IconArchive
	default:
		return theme.IconFile
	}
}

func entryTag(e provider.Entry) string {
	if len(e.Tags) > 0 {
		return e.Tags[0]
	}
	if e.IsDir {
		return ""
	}
	switch e.Ext {
	case ".go", ".rs", ".ts", ".js", ".py", ".sh":
		return "code"
	case ".json", ".yaml", ".yml", ".toml":
		return "conf"
	case ".md", ".txt", ".pdf", ".csv":
		return "docs"
	case ".png", ".jpg", ".jpeg", ".webp", ".svg":
		return "media"
	case ".zip", ".tar", ".gz", ".tgz":
		return "arch"
	default:
		return ""
	}
}

func formatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}

func formatRelTime(t time.Time) string {
	if t.IsZero() {
		return "--"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}
