package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	mcpgw "github.com/11ucas/sonar/internal/mcp"
	"github.com/11ucas/sonar/internal/mcp/clientcfg"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/11ucas/sonar/internal/ui/spacehud"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	defaultWindowWidth  = 1080
	defaultWindowHeight = 760
	minWindowWidth      = 920
	minWindowHeight     = 580
)

func main() {
	prepareCLIStandardStreams(os.Args[1:])
	if len(os.Args) > 1 {
		if handled, code := handleEarlyCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
			if code != 0 {
				os.Exit(code)
			}
			return
		}
		switch os.Args[1] {
		case "index":
			runCLIIndex()
			return
		case "search":
			runCLISearch(os.Args[2:])
			return
		case "daemon":
			runDaemon(os.Args[2:])
			return
		case "connect":
			runConnect(os.Args[2:])
			return
		case "mcp":
			runCLIMCP(os.Args[2:])
			return
		case "send":
			runGUI()
			return
		case "-v", "--version", "version":
			fmt.Println(version.String())
			return
		}
	}

	runGUI()
}

func handleEarlyCLI(args []string, stdout, stderr io.Writer) (handled bool, exitCode int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usageText())
		return true, 0
	case "classify", "organize":
		fmt.Fprintf(stderr, "sonar %s has been retired; AI classification and folder organizing are no longer available. Use Finder tags and #tag search instead.\n", args[0])
		return true, 1
	default:
		return false, 0
	}
}

type startupProfiler struct {
	start   time.Time
	verbose bool

	mu      sync.Mutex
	entries []string
}

func newStartupProfiler() *startupProfiler {
	return &startupProfiler{
		start:   time.Now(),
		verbose: os.Getenv("SONAR_STARTUP_PROFILE") != "",
	}
}

func (p *startupProfiler) mark(stage string, dur time.Duration) {
	if p == nil {
		return
	}
	since := time.Since(p.start).Round(time.Millisecond)
	var line string
	if dur > 0 {
		line = fmt.Sprintf("+%6dms  %-26s (dur=%v)", since.Milliseconds(), stage, dur.Round(time.Microsecond))
	} else {
		line = fmt.Sprintf("+%6dms  %s", since.Milliseconds(), stage)
	}
	p.mu.Lock()
	p.entries = append(p.entries, line)
	p.mu.Unlock()
	if p.verbose {
		log.Printf("[startup] %s", line)
	}
}

func (p *startupProfiler) flushToFile(path string) {
	if p == nil || path == "" {
		return
	}
	p.mu.Lock()
	lines := append([]string(nil), p.entries...)
	p.mu.Unlock()
	if len(lines) == 0 {
		return
	}
	header := fmt.Sprintf("Sonar %s (%s/%s) startup profile @ %s\n",
		version.Version, runtime.GOOS, runtime.GOARCH, p.start.Format(time.RFC3339))
	content := header + strings.Join(lines, "\n") + "\n"
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(content), 0o644)
}

func parseSendArgs(args []string, workingDir string) (hostID provider.HostID, paths []string, ok bool) {
	// args may include argv[0] when coming from os.Args or OnSecondInstance.
	i := 0
	if len(args) > 0 && args[0] != "send" {
		i = 1
	}
	if i >= len(args) || args[i] != "send" {
		return "", nil, false
	}
	i++
	for i < len(args) {
		arg := args[i]
		if arg == "--host" && i+1 < len(args) {
			hostID = provider.HostID(strings.TrimSpace(args[i+1]))
			i += 2
			continue
		}
		if strings.HasPrefix(arg, "--host=") {
			hostID = provider.HostID(strings.TrimSpace(strings.TrimPrefix(arg, "--host=")))
			i++
			continue
		}
		if arg == "--" {
			i++
			for ; i < len(args); i++ {
				p := args[i]
				if workingDir != "" && !filepath.IsAbs(p) {
					p = filepath.Join(workingDir, p)
				}
				paths = append(paths, filepath.Clean(p))
			}
			break
		}
		if strings.HasPrefix(arg, "-") {
			i++
			continue
		}
		p := arg
		if workingDir != "" && !filepath.IsAbs(p) {
			p = filepath.Join(workingDir, p)
		}
		paths = append(paths, filepath.Clean(p))
		i++
	}
	return hostID, paths, len(paths) > 0
}

func runGUI() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	trayOnly := false
	dataDirOverride := ""
	guiArgs := make([]string, 0, len(os.Args[1:]))
	for i := 0; i < len(os.Args[1:]); i++ {
		arg := os.Args[1:][i]
		switch {
		case arg == "--tray-only":
			trayOnly = true
		case strings.HasPrefix(arg, "--data-dir="):
			dataDirOverride = strings.TrimSpace(strings.TrimPrefix(arg, "--data-dir="))
		case arg == "--data-dir":
			if i+1 < len(os.Args[1:]) {
				dataDirOverride = strings.TrimSpace(os.Args[1:][i+1])
				i++
			}
		default:
			guiArgs = append(guiArgs, arg)
		}
	}
	if dataDirOverride != "" {
		if err := os.MkdirAll(dataDirOverride, 0o700); err != nil {
			log.Printf("data dir override (%s) unavailable: %v", dataDirOverride, err)
			dataDirOverride = ""
		}
	}
	if err := fileops.EnsureOpenWithRegistered(); err != nil {
		log.Printf("open-with registration warning: %v", err)
	}
	prof := newStartupProfiler()
	prof.mark("main.start", 0)
	ensureWindowsShellIntegration()

	cwd, _ := os.Getwd()
	initialSendHost, initialSendPaths, hasInitialSend := parseSendArgs(os.Args, cwd)

	tCfg := time.Now()
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load warning: %v (using defaults)", err)
	}
	cfg.GlobalShortcut = shortcut.EffectiveGlobalShortcut(cfg.Shortcuts, cfg.GlobalShortcut)
	prof.mark("config.Load", time.Since(tCfg))

	mygo.Theme.SetSource(mainwin.ThemeSourceForMode(cfg.Theme))

	var initialOpenTargets []openTarget
	if !hasInitialSend && !isSendInvocation(guiArgs) {
		initialOpenTargets = resolveOpenTargets(parseOpenArgs(guiArgs, cwd), os.Stat)
	}
	startDir := engine.DefaultStartDir()
	if !hasInitialSend && len(initialOpenTargets) > 0 {
		first := initialOpenTargets[0]
		if first.IsDir {
			startDir = first.Path
		} else {
			startDir = filepath.Dir(first.Path)
		}
	}

	// Initialize Engine concurrently with AppKit/GTK bootstrap so SQLite open,
	// identity loading, and loopback server setup overlap with native GUI startup.
	var (
		eng      *engine.Engine
		engErr   error
		engReady = make(chan struct{})
	)
	go func() {
		defer close(engReady)
		tEng := time.Now()
		engOpts := engine.Options{
			TrashFn: mygo.Shell.TrashItemResult,

			OnTiming: func(stage string, dur time.Duration) {
				prof.mark("engine."+stage, dur)
			},
		}
		if dataDirOverride != "" {
			engOpts.DBPath = filepath.Join(dataDirOverride, "index.db")
			engOpts.IdentityDir = filepath.Join(dataDirOverride, "identity")
		}
		eng, engErr = engine.New(cfg, engOpts)
		prof.mark("engine.New.total", time.Since(tEng))
	}()
	var mcpGateway *mcpgw.Gateway
	defer func() {
		<-engReady
		if mcpGateway != nil {
			_ = mcpGateway.Stop()
		}
		if eng != nil {
			_ = eng.Close()
		}
	}()

	var (
		tray             *mygo.Tray
		trayQuickJump    *mygo.MenuItem
		winMu            sync.Mutex
		initialReady     bool
		openApps         []*mainwin.App
		spaceWindow      *mainwin.App
		appsByWindow     = make(map[*mygo.Window]*mainwin.App)
		menuLang         string
		menuKey          string
		registeredGlobal string
		captureSuspended bool

		routeMu          sync.Mutex
		pendingOpenMu    sync.Mutex
		pendingOpenPaths []string
		routeReady       bool
	)

	appForWindow := func(win *mygo.Window) *mainwin.App {
		if win == nil {
			return nil
		}
		winMu.Lock()
		defer winMu.Unlock()
		return appsByWindow[win]
	}

	activeApp := func() *mainwin.App {
		if cur := appForWindow(mygo.FocusedWindow()); cur != nil && !cur.IsImageEditor() {
			return cur
		}
		winMu.Lock()
		defer winMu.Unlock()
		for i := len(openApps) - 1; i >= 0; i-- {
			if !openApps[i].IsImageEditor() {
				return openApps[i]
			}
		}
		return nil
	}

	var openWindow func(target mainwin.WindowTarget, isInitial bool) *mainwin.App
	var openSpaceWindow func() *mainwin.App
	var spaceHUD *spacehud.Controller
	trayReady := make(chan struct{})
	var trayReadyOnce sync.Once
	markTrayReady := func() { trayReadyOnce.Do(func() { close(trayReady) }) }

	// On macOS, install a Finder-aligned native menu bar localized to Sonar's
	// active language, with tab-aware Close Tab (Cmd+W), dynamic view/sort/nav
	// state, and shortcut-safe accelerators.
	applyMacAppMenu := func(lang string) {
		if runtime.GOOS != "darwin" {
			return
		}
		norm := i18n.Normalize(lang)
		km := shortcut.NewKeymap(nil, "")
		if eng != nil {
			km = shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut)
		}
		var state mainwin.MenuState
		if focused := appForWindow(mygo.FocusedWindow()); focused != nil {
			state = focused.MenuState()
		} else if cur := activeApp(); cur != nil {
			state = cur.MenuState()
		}
		winMu.Lock()
		suspended := captureSuspended
		key := macMenuKey(norm, km, state, suspended)
		langChanged := menuLang != norm
		same := !langChanged && menuKey == key && mygo.App.Menu() != nil
		menuLang = norm
		menuKey = key
		winMu.Unlock()
		if same {
			return
		}
		if langChanged {
			mygo.App.SetLocale(norm)
		}
		ensureApp := func(win *mygo.Window, fn func(*mainwin.App)) {
			if cur := appForWindow(win); cur != nil && !cur.IsImageEditor() {
				fn(cur)
				return
			}
			if cur := activeApp(); cur != nil {
				fn(cur)
				return
			}
			go func() {
				if a := openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false); a != nil {
					fn(a)
				}
			}()
		}
		targetApp := func(win *mygo.Window) *mainwin.App {
			if cur := appForWindow(win); cur != nil && !cur.IsImageEditor() {
				return cur
			}
			return activeApp()
		}
		items := buildMacMenuTemplate(norm, km, state, suspended, macMenuActions{
			About: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenSettingsModal(mainwin.SettingsTabAbout) })
			},
			CheckUpdates: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.CheckForUpdates() })
			},
			Settings: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenSettingsModal(mainwin.SettingsTabGeneral) })
			},
			NewWindow: func() {
				go openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
			},
			NewTab: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.OpenNewTab()
				} else {
					go openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
				}
			},
			NewFolder: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.NewFolder()
				}
			},
			NewFile: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.NewFile()
				}
			},
			OpenSelected: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.OpenSelected()
				}
			},
			OpenInNewTab: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.OpenSelectedInNewTab()
				}
			},
			OpenInNewWindow: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.OpenSelectedInNewWindow()
				}
			},
			Rename: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.RenameSelected()
				}
			},
			ToggleSpace: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.ToggleSpaceForSelected()
				}
			},
			MoveToTrash: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.TrashSelected()
				}
			},
			EmptyTrash: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.EmptyTrash()
				}
			},
			CloseTab: func(win *mygo.Window) {
				if cur := appForWindow(win); cur != nil {
					cur.CloseActiveTabOrWindow()
				}
			},
			ClosePreviewTab: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.CloseActivePreviewTab()
				}
			},
			CloseWindow: func(win *mygo.Window) {
				if win != nil {
					win.Close()
				}
			},
			CopyPath: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.CopySelectedPath()
				}
			},
			FindInFolder: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.FindInFolder()
				}
			},
			QuickJump: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenQuickJump() })
			},
			SetViewMode: func(win *mygo.Window, mode mainwin.ViewMode) {
				if cur := targetApp(win); cur != nil {
					cur.SetViewMode(mode)
				}
			},
			SetSortField: func(win *mygo.Window, field mainwin.SortField) {
				if cur := targetApp(win); cur != nil {
					cur.SetSortField(field)
				}
			},
			SetSortDesc: func(win *mygo.Window, desc bool) {
				if cur := targetApp(win); cur != nil {
					cur.SetSortDesc(desc)
				}
			},
			ToggleSidebar: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.ToggleSidebar()
				}
			},
			TogglePreview: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.TogglePreview()
				}
			},
			ToggleHiddenFiles: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.ToggleHiddenFiles()
				}
			},
			SplitPreviewRight: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.SplitPreviewRight()
				}
			},
			SplitPreviewDown: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.SplitPreviewDown()
				}
			},
			SplitDirVertical: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.SplitDirVertical()
				}
			},
			SplitDirHorizontal: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.SplitDirHorizontal()
				}
			},
			Refresh: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.RefreshActiveView()
				}
			},
			GoBack: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.GoBack()
				}
			},
			GoForward: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.GoForward()
				}
			},
			GoParent: func(win *mygo.Window) {
				if cur := targetApp(win); cur != nil {
					cur.GoParent()
				}
			},
			GoRecent: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.GoRecent() })
			},
			GoLocalDir: func(win *mygo.Window, dir string) {
				ensureApp(win, func(a *mainwin.App) { a.GoLocalDir(dir) })
			},
			GoICloudDrive: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.GoICloudDrive() })
			},
			GoTrash: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.GoTrash() })
			},
			OpenSpace: func() {
				go openSpaceWindow()
			},
			GoToFolder: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.EditPath() })
			},
			ConnectServer: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenConnectServer() })
			},
			ShowShortcuts: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.ToggleShortcutsModal() })
			},
			ShowMacOSPermissions: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenMacOSPermissionGuide() })
			},
			OpenReleaseNotes: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenReleaseNotes() })
			},
			OpenReportIssue: func(win *mygo.Window) {
				ensureApp(win, func(a *mainwin.App) { a.OpenReportIssue() })
			},
		})
		mygo.App.SetMenu(mygo.NewMenu(items))
	}

	globalHotkeyCallback := func() {
		if cur := activeApp(); cur != nil {
			cur.OpenQuickJump()
			return
		}
		go func() {
			a := openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
			a.OpenQuickJump()
		}()
	}

	effectiveGlobalShortcut := func() string {
		if eng == nil {
			return cfg.GlobalShortcut
		}
		return shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut).
			Accelerator(shortcut.ActionGlobalQuickJump)
	}

	updateTrayQuickJumpAccelerator := func(acc string) {
		if trayQuickJump != nil {
			trayQuickJump.SetAccelerator(acc)
		}
	}

	applyGlobalShortcut := func(acc string) error {
		acc = strings.TrimSpace(acc)
		winMu.Lock()
		old := registeredGlobal
		winMu.Unlock()

		if old != "" {
			mygo.GlobalShortcut.Unregister(old)
		}
		if acc == "" {
			winMu.Lock()
			registeredGlobal = ""
			winMu.Unlock()
			updateTrayQuickJumpAccelerator("")
			return nil
		}
		if err := mygo.GlobalShortcut.Register(acc, globalHotkeyCallback); err != nil {
			if old != "" {
				if restoreErr := mygo.GlobalShortcut.Register(old, globalHotkeyCallback); restoreErr != nil {
					log.Printf("global shortcut restore (%s) failed: %v", old, restoreErr)
					old = ""
				}
			}
			winMu.Lock()
			registeredGlobal = old
			winMu.Unlock()
			return err
		}
		winMu.Lock()
		registeredGlobal = acc
		winMu.Unlock()
		updateTrayQuickJumpAccelerator(acc)
		return nil
	}

	suspendShortcutCapture := func(active bool) {
		winMu.Lock()
		if captureSuspended == active {
			winMu.Unlock()
			return
		}
		captureSuspended = active
		old := registeredGlobal
		winMu.Unlock()

		if active {
			if old != "" {
				mygo.GlobalShortcut.Unregister(old)
			}
			applyMacAppMenu(eng.Config.Language)
			return
		}

		desired := effectiveGlobalShortcut()
		if desired != "" {
			if err := mygo.GlobalShortcut.Register(desired, globalHotkeyCallback); err != nil {
				log.Printf("global shortcut restore (%s) failed: %v", desired, err)
				desired = ""
			}
		}
		winMu.Lock()
		registeredGlobal = desired
		winMu.Unlock()
		updateTrayQuickJumpAccelerator(desired)
		applyMacAppMenu(eng.Config.Language)
	}

	// startupIntegrations defers the non-critical OS integrations (updater,
	// global shortcut, tray icon, search index) until after the initial window
	// paints its first frame. It is also the startup path for --tray-only,
	// where no main window exists and firstFrame is nil.
	startupIntegrations := func(firstFrame <-chan struct{}) {
		go func() {
			if firstFrame != nil {
				select {
				case <-firstFrame:
				case <-time.After(150 * time.Millisecond):
				}
			}

			if eng.Updater != nil && !version.IsLocalSigned() {
				eng.Updater.SetRelaunchHandler(func() {
					mygo.App.Relaunch()
				})
				eng.Updater.Start(context.Background())
			}

			tHot := time.Now()
			if acc := effectiveGlobalShortcut(); acc != "" {
				if err := applyGlobalShortcut(acc); err != nil {
					log.Printf("global shortcut (%s) unavailable: %v", acc, err)
				}
			}
			prof.mark("global_shortcut.register", time.Since(tHot))

			// Register system tray (gracefully skipped on Linux desktops without appindicator3).
			tTray := time.Now()
			tr := i18n.New(cfg.Language)
			trayIcon := renderTrayIconPNG()
			trayQuickJump = &mygo.MenuItem{
				Label:       tr.T("tray.quick_jump"),
				Accelerator: effectiveGlobalShortcut(),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					globalHotkeyCallback()
				},
			}
			trayMenu := mygo.NewMenu([]*mygo.MenuItem{
				{
					Label: tr.T("tray.open"),
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if cur := activeApp(); cur != nil {
							cur.ShowWindow()
						} else {
							go openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
						}
					},
				},
				trayQuickJump,

				mygo.Separator(),
				{
					Label: tr.T("tray.quit"),
					Role:  mygo.RoleQuit,
				},
			})
			t, err := mygo.NewTray(mygo.TrayOptions{
				Icon:           trayIcon,
				IconIsTemplate: true,
				ToolTip:        "Sonar",
				Menu:           trayMenu,
			})
			if err != nil {
				log.Printf("system tray unavailable: %v", err)
			} else {
				winMu.Lock()
				tray = t
				winMu.Unlock()
			}
			markTrayReady()
			prof.mark("tray.created", time.Since(tTray))

			// In --tray-only mode there is no window to keep the app alive, so a
			// failed tray would leave an invisible process holding the MCP
			// gateway (and the single-instance lock). Exit instead.
			winMu.Lock()
			missingTray := tray == nil
			winMu.Unlock()
			if trayOnly && missingTray {
				log.Printf("no window or system tray available; exiting")
				mygo.App.Quit()
				return
			}

			if eng.LocalSearchIndexSupported() {
				eng.StartLocalSearchIndex(engine.LocalIndexOptions{
					InitialDelay: 5 * time.Second,
				})
			}

			startupLogPath := filepath.Join(config.DataDir(), "startup.log")
			prof.flushToFile(startupLogPath)
			time.AfterFunc(1200*time.Millisecond, func() {
				prof.flushToFile(startupLogPath)
			})
		}()
	}

	openWindow = func(target mainwin.WindowTarget, isInitial bool) *mainwin.App {
		if target.IsImageEditor() {
			winMu.Lock()
			var existing *mainwin.App
			for _, a := range openApps {
				if a.IsImageEditor() && a.ImageEditorPath() == target.ImageEditorPath() {
					existing = a
					break
				}
			}
			winMu.Unlock()
			if existing != nil {
				if sid := target.ImageEditorSessionID(); sid != "" {
					eng.Preview.CloseImageEditor(sid)
				}
				existing.ShowWindow()
				return existing
			}
		}
		tWin := time.Now()
		winApp := mainwin.NewAppForWindowTargetDeferred(eng, target)
		winApp.EnableConfigPersistence()
		winApp.SetMCPStatusProvider(func() mainwin.MCPGatewayStatus {
			status := mcpGateway.Status()
			return mainwin.MCPGatewayStatus{
				Running:          status.Running,
				IPCAddr:          status.IPCAddr,
				HTTPAddr:         status.HTTPAddr,
				ConnectedClients: status.ConnectedClients,
				Error:            status.Error,
			}
		})
		winApp.SetOnMCPConfigChanged(func(cfg config.MCPConfig) {
			if err := mcpGateway.ApplyConfig(cfg); err != nil {
				log.Printf("MCP gateway reload failed: %v", err)
			}
		})
		winApp.SetMCPClientOptionsProvider(func() clientcfg.Options {
			return clientcfg.Options{BinaryPath: sonarExecutablePath()}
		})
		winApp.SetOpenWindowHandler(func(next mainwin.WindowTarget) {
			go openWindow(next, false)
		})
		winApp.SetOpenSpaceWindowHandler(func() {
			go openSpaceWindow()
		})
		winApp.SetSpaceAlreadyStagedHandler(func() {
			if spaceHUD != nil {
				spaceHUD.NotifyAlreadyStaged()
			}
		})
		winApp.SetShortcutCaptureHandler(suspendShortcutCapture)
		winApp.SetGlobalShortcutHandler(applyGlobalShortcut)
		winApp.SetOnMenuStateChanged(func() {
			if eng != nil {
				applyMacAppMenu(eng.Config.Language)
			}
		})
		winApp.SetOnPrefsChanged(func() {
			winMu.Lock()
			peers := append([]*mainwin.App(nil), openApps...)
			winMu.Unlock()
			for _, peer := range peers {
				if peer != winApp {
					peer.SyncFromConfig()
				}
			}
			applyMacAppMenu(eng.Config.Language)
			applyJumpListTasks(eng.Config.Language)
			updateTrayQuickJumpAccelerator(effectiveGlobalShortcut())
			if spaceHUD != nil {
				spaceHUD.SetLanguage(eng.Config.Language)
				spaceHUD.SetEnabled(eng.Config.SpaceNotchEnabled)
			}
		})

		firstFrameCh := make(chan struct{})
		if isInitial {
			var firstOnce sync.Once
			winApp.SetOnFirstFrame(func() {
				firstOnce.Do(func() {
					prof.mark("ui.first_frame", 0)
					close(firstFrameCh)
				})
			})
			winApp.SetOnStartupTiming(func(stage string, dur time.Duration) {
				prof.mark("ui."+stage, dur)
			})

		}

		winOpts := mygo.WindowOptions{
			Title:           winApp.WindowTitle(),
			Width:           defaultWindowWidth,
			Height:          defaultWindowHeight,
			MinWidth:        minWindowWidth,
			MinHeight:       minWindowHeight,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  53,
			BackgroundColor: winApp.CanvasBackgroundHex(),
			Content:         ui.View(winApp.View),
		}
		if runtime.GOOS == "darwin" {
			// Center 12pt macOS traffic lights with the right-side feature bar
			// (top pad 14 + 30px control / 2 = 29pt center -> 29 - 6 = 23).
			winOpts.TrafficLightPosition = &mygo.Point{X: 14, Y: 23}
		} else {
			// On Linux and Windows, draw unified top-right window controls vertically centered in the top bar.
			winOpts.HideWindowButtons = true
		}
		win := mygo.NewWindow(winOpts)
		winApp.AttachWindow(win)
		if isInitial {
			prof.mark("window.created", time.Since(tWin))
		}

		winMu.Lock()
		openApps = append(openApps, winApp)
		appsByWindow[win] = winApp
		if target.IsSpace() {
			spaceWindow = winApp
		}
		winMu.Unlock()

		win.OnClose(func(e *mygo.CloseEvent) {
			if winApp.HandleWindowClose(e) {
				return
			}
			wasS3 := winApp.UsesS3()
			winApp.Close()
			winMu.Lock()
			delete(appsByWindow, win)
			if spaceWindow == winApp {
				spaceWindow = nil
			}
			for i, existing := range openApps {
				if existing == winApp {
					openApps = append(openApps[:i], openApps[i+1:]...)
					break
				}
			}
			stillS3 := false
			if wasS3 {
				for _, other := range openApps {
					if other.UsesS3() {
						stillS3 = true
						break
					}
				}
			}
			winMu.Unlock()
			if wasS3 && !stillS3 {
				eng.ClearS3PreviewCaches()
			}
			if eng != nil {
				applyMacAppMenu(eng.Config.Language)
			}
		})

		if isInitial {
			startupIntegrations(firstFrameCh)
		}

		return winApp
	}

	openSpaceWindow = func() *mainwin.App {
		winMu.Lock()
		existing := spaceWindow
		winMu.Unlock()
		if existing != nil {
			existing.ShowSpaceView()
			return existing
		}
		return openWindow(mainwin.NewSpaceWindowTarget(), false)
	}

	defer func() {
		if spaceHUD != nil {
			spaceHUD.Close()
		}
		winMu.Lock()
		remaining := append([]*mainwin.App(nil), openApps...)
		openApps = nil
		clear(appsByWindow)
		winMu.Unlock()
		for _, a := range remaining {
			a.Close()
		}
	}()

	// Keep the application running when all windows are closed on macOS (and on
	// Windows/Linux while the system tray is active). Only explicit Quit (Cmd+Q /
	// Tray Quit) terminates the app.
	mygo.App.OnWindowAllClosed(func() {
		winMu.Lock()
		hasTray := tray != nil
		winMu.Unlock()
		if runtime.GOOS != "darwin" && !hasTray {
			mygo.App.Quit()
		}
	})

	openTargetsInActiveWindow := func(targets []openTarget) {
		if len(targets) == 0 {
			return
		}
		go func() {
			<-engReady
			if engErr != nil || eng == nil {
				return
			}
			routeMu.Lock()
			defer routeMu.Unlock()
			cur := activeApp()
			if cur == nil {
				cur = openWindow(windowTargetForOpenTarget(targets[0]), false)
				if cur == nil {
					return
				}
				targets = targets[1:]
			}
			cur.ShowWindow()
			for _, target := range targets {
				cur.OpenLocalPath(target.Path)
			}
			mygo.App.Focus()
		}()
	}

	activateExistingOrOpenWindow := func() {
		go func() {
			<-engReady
			if engErr != nil || eng == nil {
				return
			}
			routeMu.Lock()
			defer routeMu.Unlock()
			if cur := activeApp(); cur != nil {
				cur.ShowWindow()
				mygo.App.Focus()
				return
			}
			cur := openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
			if cur != nil {
				cur.ShowWindow()
				mygo.App.Focus()
			}
		}()
	}

	enqueueOpenPaths := func(paths []string) {
		if len(paths) == 0 {
			return
		}
		pendingOpenMu.Lock()
		if !routeReady {
			pendingOpenPaths = append(pendingOpenPaths, paths...)
			pendingOpenMu.Unlock()
			return
		}
		pendingOpenMu.Unlock()
		openTargetsInActiveWindow(resolveOpenTargets(paths, os.Stat))
	}

	// Re-open or show a window when the user clicks the macOS Dock icon with no visible windows.
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if hasVisibleWindows {
			return
		}
		winMu.Lock()
		ready := initialReady
		winMu.Unlock()
		if !ready {
			return
		}
		activateExistingOrOpenWindow()
	})

	openSendModal := func(hostID provider.HostID, paths []string) {
		if len(paths) == 0 {
			return
		}
		go func() {
			<-engReady
			if engErr != nil || eng == nil {
				return
			}
			routeMu.Lock()
			defer routeMu.Unlock()
			cur := activeApp()
			if cur == nil {
				cur = openWindow(mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir), false)
			}
			if cur == nil {
				return
			}
			cur.ShowWindow()
			cur.OpenSendToRemoteModalAsync(hostID, paths)
		}()
	}

	openNewWindow := func(targets []openTarget) {
		go func() {
			<-engReady
			if engErr != nil || eng == nil {
				return
			}
			routeMu.Lock()
			defer routeMu.Unlock()
			initialTarget := mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir)
			var remaining []openTarget
			if len(targets) > 0 {
				initialTarget = windowTargetForOpenTarget(targets[0])
				remaining = targets[1:]
			}
			cur := openWindow(initialTarget, false)
			if cur == nil {
				return
			}
			cur.ShowWindow()
			for _, target := range remaining {
				cur.OpenLocalPath(target.Path)
			}
			mygo.App.Focus()
		}()
	}

	// macOS Launch Services delivers files and folders opened from Finder or
	// other apps through application:openURLs:, which MyGo exposes as OnOpenFile.
	// Register before Run so paths opened during launch are captured as well.
	mygo.App.OnOpenFile(func(path string) {
		if runtime.GOOS != "darwin" {
			return
		}
		if normalized, ok := openPathFromArg(path); ok {
			enqueueOpenPaths([]string{normalized})
		}
	})

	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		req := secondInstanceRequestFromArgs(args, workingDir, os.Stat)
		if req.Send {
			openSendModal(req.SendHost, req.SendPaths)
			return
		}
		if req.NewWindow {
			openNewWindow(req.OpenTargets)
			return
		}
		if len(req.OpenTargets) == 0 {
			activateExistingOrOpenWindow()
			return
		}
		pendingOpenMu.Lock()
		ready := routeReady
		if !ready {
			for _, target := range req.OpenTargets {
				pendingOpenPaths = append(pendingOpenPaths, target.Path)
			}
		}
		pendingOpenMu.Unlock()
		if !ready {
			return
		}
		openTargetsInActiveWindow(req.OpenTargets)
	})

	mygo.App.WhenReady(func() {
		prof.mark("mygo.WhenReady", 0)
		<-engReady
		if engErr != nil {
			log.Fatalf("failed to initialize engine: %v", engErr)
		}
		gwOpts := mcpgw.GatewayOptions{}
		if dataDirOverride != "" {
			gwOpts.DataDir = dataDirOverride
		}
		mcpGateway = mcpgw.NewGateway(eng, gwOpts)
		if eng.Config.MCP.Enabled {
			if err := mcpGateway.Start(); err != nil {
				log.Printf("MCP gateway start failed: %v", err)
			}
		}

		pendingOpenMu.Lock()
		earlyOpenPaths := append([]string(nil), pendingOpenPaths...)
		pendingOpenPaths = nil
		pendingOpenMu.Unlock()

		targets := initialOpenTargets
		if !hasInitialSend && len(earlyOpenPaths) > 0 {
			combined := append(openTargetPaths(targets), earlyOpenPaths...)
			targets = resolveOpenTargets(combined, os.Stat)
		}
		initialTarget := mainwin.NewDirectoryWindowTarget(provider.LocalHostID, startDir)
		var remainingTargets []openTarget
		if !hasInitialSend && len(targets) > 0 {
			first := targets[0]
			initialTarget = windowTargetForOpenTarget(first)
			remainingTargets = targets[1:]
			if first.IsDir {
				startDir = first.Path
			} else {
				startDir = filepath.Dir(first.Path)
			}
		}

		var firstApp *mainwin.App
		if !trayOnly {
			firstApp = openWindow(initialTarget, true)
		}
		pendingOpenMu.Lock()
		routeReady = true
		latePaths := append([]string(nil), pendingOpenPaths...)
		pendingOpenPaths = nil
		pendingOpenMu.Unlock()
		if hasInitialSend && len(earlyOpenPaths) > 0 {
			latePaths = append(earlyOpenPaths, latePaths...)
		}

		winMu.Lock()
		initialReady = true
		winMu.Unlock()
		if firstApp != nil {
			for _, target := range remainingTargets {
				firstApp.OpenLocalPath(target.Path)
			}
			if len(latePaths) > 0 {
				enqueueOpenPaths(latePaths)
			}
		}
		if trayOnly {
			// No initial window means openWindow never runs, so create the tray
			// and other startup integrations here without showing a window.
			startupIntegrations(nil)
		}
		if runtime.GOOS == "darwin" && eng.Space != nil {
			go func() {
				// Wait for the system tray so spaceHUD can use a borderless MyGoFlyout
				// NSPanel (no NSWindowStyleMaskTitled gray rounded bezel on macOS 26/27).
				select {
				case <-trayReady:
				case <-time.After(3 * time.Second):
				}
				winMu.Lock()
				t := tray
				hud := spacehud.New(spacehud.Options{
					Service:         eng.Space,
					Language:        eng.Config.Language,
					Tray:            t,
					SonarDragFormat: mainwin.SonarDragFormatString(),
					DecodeSonarDrag: mainwin.DecodeSonarDragRefs,
				})
				hud.SetEnabled(eng.Config.SpaceNotchEnabled)
				spaceHUD = hud
				winMu.Unlock()
				hud.Start()
			}()
		}
		applyMacAppMenu(cfg.Language)
		applyJumpListTasks(cfg.Language)
		registerMacOSServices(func(paths []string) {
			openSendModal("", paths)
		})
		if hasInitialSend && firstApp != nil {
			firstApp.OpenSendToRemoteModal(initialSendHost, initialSendPaths)
		}
	})

	prof.mark("mygo.App.Run.enter", 0)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func renderTrayIconPNG() []byte {
	img := theme.IconLogo.Image(32, 32, color.Black)
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func runCLIIndex() {
	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true, DisableConnect: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	if !eng.LocalSearchIndexSupported() {
		fmt.Fprintln(os.Stderr, "This platform uses native OS search (Spotlight / Windows Search). Use sonar search <query> or sonar search --in <directory> <query>.")
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	eng.Indexer.ScanAll(ctx)
	st := eng.Indexer.Status()
	if st.Truncated {
		fmt.Printf("Indexed %d paths (reached entry limit; results may be partial).\n", st.Indexed)
		return
	}
	fmt.Printf("Indexed %d paths.\n", st.Indexed)
}

func runCLISearch(args []string) {
	flags := flag.NewFlagSet("search", flag.ExitOnError)
	dir := flags.String("in", "", "search this directory and its subdirectories")
	_ = flags.Parse(args)
	query := strings.Join(flags.Args(), " ")
	if strings.TrimSpace(query) == "" {
		fmt.Fprintln(os.Stderr, "Usage: sonar search [--in directory] <query>")
		return
	}
	if *dir != "" {
		abs, err := filepath.Abs(*dir)
		if err != nil {
			log.Fatal(err)
		}
		*dir = abs
	}
	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true, DisableConnect: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *dir == "" {
		eng.EnableCachedLocalSearchIndex(ctx)
	}
	result := eng.Search.Query(ctx, search.Request{Query: query, Directory: *dir, Limit: 20}, nil)
	for i, h := range result.Hits {
		kind := "F"
		if h.IsDir {
			kind = "D"
		}
		fmt.Printf("%2d. [%s] %s", i+1, kind, h.DisplayPath)
		if h.Line > 0 {
			fmt.Printf(":%d: %s", h.Line, h.Snippet)
		}
		fmt.Println()
	}
	switch result.Status {
	case search.Unavailable:
		fmt.Fprintln(os.Stderr, "Search is unavailable at this location. Use --in <directory> to search directly.")
	case search.Partial:
		fmt.Fprintln(os.Stderr, "Search results may be incomplete.")
	case search.Canceled:
		fmt.Fprintln(os.Stderr, "Search canceled.")
	}
}

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

func resolveDaemonIndexOptions(mode string, roots []string, cfg *config.Config) (enabled bool, opts engine.LocalIndexOptions, err error) {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized == "" {
		normalized = "auto"
	}
	var cleanedRoots []string
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		abs, absErr := filepath.Abs(r)
		if absErr != nil {
			return false, engine.LocalIndexOptions{}, fmt.Errorf("invalid --index-root %q: %w", r, absErr)
		}
		cleanedRoots = append(cleanedRoots, abs)
	}
	opts = engine.LocalIndexOptions{
		RescanInterval: 30 * time.Minute,
		Roots:          cleanedRoots,
	}
	switch normalized {
	case "off":
		return false, opts, nil
	case "on":
		opts.Force = true
		return true, opts, nil
	case "auto":
		if cfg != nil && config.NormalizeSearchIndexMode(cfg.SearchIndexMode) == config.SearchIndexOff {
			return false, opts, nil
		}
		return true, opts, nil
	default:
		return false, engine.LocalIndexOptions{}, fmt.Errorf("invalid --index value %q (expected auto, on, or off)", mode)
	}
}

func runDaemon(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	listen := fs.String("listen", "", "TLS listen address")
	name := fs.String("name", "", "display name advertised to paired clients")
	pair := fs.Bool("pair", true, "generate and print a one-time 6-digit pairing code on startup")
	connectMode := fs.Bool("connect", false, "run as a Sonar Connect relay host")
	relay := fs.String("relay", "", "Sonar Connect relay URL")
	hostSecretFile := fs.String("host-secret-file", "", "file containing the relay deployment password")
	indexMode := fs.String("index", "auto", "path-only search index on hosts without OS search: auto, on, or off")
	var indexRoots stringSliceFlag
	fs.Var(&indexRoots, "index-root", "directory root to index for global/federated search (repeatable or comma-separated)")
	_ = fs.Parse(args)

	cfg, _ := config.Load()
	startIndex, indexOpts, err := resolveDaemonIndexOptions(*indexMode, indexRoots, cfg)
	if err != nil {
		log.Fatal(err)
	}
	if len(indexOpts.Roots) > 0 {
		cfg.IndexRoots = indexOpts.Roots
	}
	eng, err := engine.New(cfg, engine.Options{DisableConnect: true})
	if err != nil {
		log.Fatalf("failed to start sonar engine: %v", err)
	}
	defer eng.Close()
	eng.SetReloadFavoritesFromDisk(true)
	if startIndex {
		eng.StartLocalSearchIndex(indexOpts)
	} else {
		eng.StopLocalSearchIndex()
	}

	if *connectMode {
		relayURL := resolveConnectRelayURL(*relay, cfg)
		secret, err := resolveConnectHostSecret(*hostSecretFile)
		if err != nil {
			log.Fatal(err)
		}
		listenAddr := strings.TrimSpace(*listen)
		if listenAddr == "" {
			listenAddr = "127.0.0.1:0"
		}
		if err := eng.StartConnectHostNamed(context.Background(), relayURL, secret, listenAddr, *name); err != nil {
			log.Fatalf("failed to start Sonar Connect host: %v", err)
		}
		relayLabel := "built-in"
		if relayURL != config.DefaultConnectRelayURL {
			relayLabel = relayURL
		}
		fmt.Printf("Sonar Connect host relay: %s\n", relayLabel)
		fmt.Printf("Device ID:   %s\n", eng.Identity.ShortID)
		fmt.Printf("Fingerprint: %s\n", eng.Identity.Fingerprint)

		var inviteMu sync.Mutex
		issueInvite := func(replacing bool) {
			inviteMu.Lock()
			defer inviteMu.Unlock()
			issueConnectInvite(context.Background(), eng, replacing)
		}
		online := make(chan struct{}, 1)
		unsubscribe := eng.AddOnConnectChange(func(status connectivity.HostStatus) {
			if status.State == connectivity.HostOnline {
				select {
				case online <- struct{}{}:
				default:
				}
			}
		})
		defer unsubscribe()
		go func() {
			select {
			case <-online:
				issueInvite(false)
			case <-time.After(30 * time.Second):
				if eng.ConnectStatus().State == connectivity.HostOnline {
					issueInvite(false)
					return
				}
				fmt.Fprintln(os.Stderr, "Sonar Connect is still reconnecting; press SIGHUP to retry the invitation.")
			}
		}()

		sigCh := make(chan os.Signal, 1)
		notifyDaemonSignals(sigCh)
		for sig := range sigCh {
			if isReloadSignal(sig) {
				fmt.Println("\nGenerating a new Sonar Connect invitation...")
				go issueInvite(true)
				continue
			}
			fmt.Println("\nShutting down Sonar Connect host...")
			return
		}
		return
	}

	listenAddr := strings.TrimSpace(*listen)
	if listenAddr == "" {
		listenAddr = "0.0.0.0:9842"
	}
	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(config.ConfigDir(), "identity"),
		DisplayName: *name,
		LocalFS:     eng.Registry.Local(),
		Store:       eng.Store,
		Search:      eng.Search,
		Favorites: func() ([]provider.Favorite, bool) {
			return eng.ResolveLocalFavorites(eng.Registry.Local().HomeDir()), true
		},
	})
	if err != nil {
		log.Fatalf("failed to initialize daemon: %v", err)
	}
	if err := srv.Start(listenAddr); err != nil {
		log.Fatalf("failed to bind mTLS listener on %s: %v", listenAddr, err)
	}
	defer srv.Close()

	fmt.Printf("Sonar Daemon listening on https://%s (TLS 1.3 mTLS)\n", srv.Addr())
	fmt.Printf("Device ID:   %s\n", srv.Identity().ShortID)
	fmt.Printf("Fingerprint: %s\n", srv.Identity().Fingerprint)
	if *pair {
		if code, err := srv.GeneratePairingCode(10 * time.Minute); err == nil {
			fmt.Printf("Pairing Code (valid 10m, single-use): %s\n", code)
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	fmt.Println("\nShutting down Sonar daemon...")
}

func resolveConnectRelayURL(cliValue string, cfg *config.Config) string {
	if value := strings.TrimSpace(cliValue); value != "" {
		return value
	}
	if value := strings.TrimSpace(os.Getenv("SONAR_CONNECT_BASE_URL")); value != "" {
		return value
	}
	if cfg != nil {
		return cfg.Connect.EffectiveRelayURL()
	}
	return config.DefaultConnectRelayURL
}

func resolveConnectHostSecret(filePath string) (string, error) {
	if strings.TrimSpace(filePath) != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return "", fmt.Errorf("read Sonar Connect deployment password: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	if value := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET")); value != "" {
		return value, nil
	}
	value, err := engine.LoadConnectHostSecret()
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(value), nil
}

func issueConnectInvite(ctx context.Context, eng *engine.Engine, replacing bool) {
	url := ""
	if replacing {
		invite, err := eng.CreateConnectInvite(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Could not create Sonar Connect invitation: %v\n", err)
			return
		}
		fmt.Println("Previous invitation is no longer valid.")
		url = invite.URL
	} else {
		url = eng.ConnectStatus().InviteURL
		if url == "" {
			invite, err := eng.CreateConnectInvite(ctx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Could not create Sonar Connect invitation: %v\n", err)
				return
			}
			url = invite.URL
		}
	}
	fmt.Println("Sonar Connect invitation (valid until regenerated):")
	fmt.Println(url)
	if qr, err := qrcode.New(url, qrcode.Medium); err == nil {
		fmt.Println(qr.ToSmallString(false))
	}
}

func runConnect(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: sonar connect clients list|revoke [flags]")
		return
	}
	switch args[0] {
	case "clients":
		runConnectClients(args[1:])
	case "-h", "--help", "help":
		fmt.Println("Usage: sonar connect clients list|revoke [flags]")
	default:
		log.Fatalf("unknown connect command %q", args[0])
	}
}

func runConnectClients(args []string) {
	if len(args) == 0 {
		log.Fatal("usage: sonar connect clients list|revoke [flags]")
	}
	switch args[0] {
	case "list":
		runConnectClientsList(args[1:])
	case "revoke":
		runConnectClientsRevoke(args[1:])
	default:
		log.Fatalf("unknown connect clients command %q", args[0])
	}
}

func runConnectClientsList(args []string) {
	fs := flag.NewFlagSet("connect clients list", flag.ExitOnError)
	_ = fs.Parse(args)
	identityDir := filepath.Join(config.ConfigDir(), "identity")
	if err := connectivity.CheckHostStopped(identityDir); err != nil {
		log.Fatal(err)
	}
	allPeers := daemon.NewPeerTrustStore(filepath.Join(identityDir, "trusted_peers.json")).Peers()
	peers := make([]daemon.PeerRecord, 0, len(allPeers))
	for _, peer := range allPeers {
		if peer.IsRelayPeer() {
			peers = append(peers, peer)
		}
	}
	if len(peers) == 0 {
		fmt.Println("No paired Sonar Connect clients.")
		return
	}
	for _, peer := range peers {
		paired := "-"
		if peer.PairedAt > 0 {
			paired = time.Unix(peer.PairedAt, 0).Format("2006-01-02 15:04")
		}
		fmt.Printf("%s  %-28s  %s\n", peer.Fingerprint, peer.Name, paired)
	}
}

func runConnectClientsRevoke(args []string) {
	fs := flag.NewFlagSet("connect clients revoke", flag.ExitOnError)
	all := fs.Bool("all", false, "revoke every paired client")
	hostSecretFile := fs.String("host-secret-file", "", "file containing the relay deployment password")
	_ = fs.Parse(args)
	remaining := fs.Args()
	if !*all && len(remaining) != 1 {
		log.Fatal("usage: sonar connect clients revoke <fingerprint>|--all")
	}
	if *all && len(remaining) != 0 {
		log.Fatal("--all cannot be combined with a fingerprint")
	}

	identityDir := filepath.Join(config.ConfigDir(), "identity")
	if err := connectivity.CheckHostStopped(identityDir); err != nil {
		log.Fatal(err)
	}
	trust := daemon.NewPeerTrustStore(filepath.Join(identityDir, "trusted_peers.json"))
	var targets []daemon.PeerRecord
	if *all {
		for _, peer := range trust.Peers() {
			if peer.IsRelayPeer() {
				targets = append(targets, peer)
			}
		}
		if len(targets) == 0 {
			fmt.Println("No paired Sonar Connect clients.")
			return
		}
	} else {
		peer, ok := trust.Peer(remaining[0])
		if !ok || !peer.IsRelayPeer() {
			log.Fatalf("unknown Sonar Connect client %q", remaining[0])
		}
		targets = []daemon.PeerRecord{peer}
	}

	state, stateErr := connectivity.LoadHostState(identityDir)
	var worker *connectivity.WorkerClient
	if stateErr == nil && state.RelayURL != "" {
		secret, err := resolveConnectHostSecret(*hostSecretFile)
		if err != nil {
			log.Fatal(err)
		}
		worker, _ = connectivity.NewWorkerClient(state.RelayURL, secret)
	}

	for _, peer := range targets {
		if err := trust.RevokePeer(peer.Fingerprint); err != nil {
			log.Fatalf("revoke local access for %s: %v", peer.Fingerprint, err)
		}
		if worker != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := worker.RevokePeer(ctx, state.RoomID, state.HostToken, peer.Fingerprint)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: local access revoked, relay token cleanup failed: %v\n", err)
			}
		}
		fmt.Printf("Revoked %s (%s)\n", peer.Name, peer.Fingerprint)
	}
}

func usageText() string {
	return `Sonar — Cross-platform monochrome file manager (Go + MyGo)

Usage:
  sonar [path ...]           Launch the desktop GUI and open folders/files
  sonar index                Refresh the lightweight path index on hosts without OS search (Linux)
  sonar search [--in dir] <q> Search the system/path index or scan a specific directory
  sonar daemon [flags]       Run headless mTLS remote host daemon (--listen, --name, --pair, --index, --index-root)
  sonar daemon --connect     Run a Sonar Connect relay host (--relay, --host-secret-file, --index, --index-root)
  sonar connect clients ...  List or revoke paired Sonar Connect clients while the host is stopped
  sonar mcp [flags]          Serve the MCP Safe File Gateway over stdio (--when-closed=launch|headless|error)`
}
