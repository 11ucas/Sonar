package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image/color"
	"image/png"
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
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "index":
			runCLIIndex()
			return
		case "search":
			runCLISearch(strings.Join(os.Args[2:], " "))
			return
		case "classify":
			target := ""
			if len(os.Args) > 2 {
				target = os.Args[2]
			}
			runCLIClassify(target)
			return
		case "organize":
			target := "."
			if len(os.Args) > 2 {
				target = os.Args[2]
			}
			runCLIOrganize(target)
			return
		case "daemon":
			runDaemon(os.Args[2:])
			return
		case "-v", "--version", "version":
			fmt.Println(version.String())
			return
		case "-h", "--help", "help":
			printUsage()
			return
		}
	}

	runGUI()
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

func runGUI() {
	prof := newStartupProfiler()
	prof.mark("main.start", 0)

	tCfg := time.Now()
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load warning: %v (using defaults)", err)
	}
	cfg.GlobalShortcut = shortcut.EffectiveGlobalShortcut(cfg.Shortcuts, cfg.GlobalShortcut)
	prof.mark("config.Load", time.Since(tCfg))

	mygo.Theme.SetSource(mainwin.ThemeSourceForMode(cfg.Theme))

	startDir := engine.DefaultStartDir()
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		if st, err := os.Stat(os.Args[1]); err == nil && st.IsDir() {
			startDir = os.Args[1]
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
		eng, engErr = engine.New(cfg, engine.Options{
			TrashFn:       mygo.Shell.TrashItemResult,
			DeferIndexing: runtime.GOOS == "darwin",
			OnTiming: func(stage string, dur time.Duration) {
				prof.mark("engine."+stage, dur)
			},
		})
		prof.mark("engine.New.total", time.Since(tEng))
	}()
	defer func() {
		<-engReady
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
		appsByWindow     = make(map[*mygo.Window]*mainwin.App)
		menuLang         string
		menuKey          string
		registeredGlobal string
		captureSuspended bool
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
		if cur := appForWindow(mygo.FocusedWindow()); cur != nil {
			return cur
		}
		winMu.Lock()
		defer winMu.Unlock()
		if len(openApps) == 0 {
			return nil
		}
		return openApps[len(openApps)-1]
	}

	var openWindow func(hostID provider.HostID, dir string, isInitial bool) *mainwin.App

	// On macOS, replace MyGo's default File -> Close Window (Cmd+W -> performClose:)
	// with tab-aware Close Tab (Cmd+W) so pressing Cmd+W closes tabs one by one
	// before closing the window, without quitting the application.
	applyMacAppMenu := func(lang string) {
		if runtime.GOOS != "darwin" {
			return
		}
		norm := i18n.Normalize(lang)
		km := shortcut.NewKeymap(nil, "")
		if eng != nil {
			km = shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut)
		}
		newTab := km.Accelerator(shortcut.ActionNewTab)
		closeTab := km.Accelerator(shortcut.ActionCloseTabOrWindow)
		closeWindow := km.Accelerator(shortcut.ActionCloseWindow)
		winMu.Lock()
		suspended := captureSuspended
		key := fmt.Sprintf("%s|%s|%s|%s|%t", norm, newTab, closeTab, closeWindow, suspended)
		same := menuLang == norm && menuKey == key && mygo.App.Menu() != nil
		menuLang = norm
		menuKey = key
		winMu.Unlock()
		if same {
			return
		}
		if suspended {
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}}))
			return
		}
		tr := i18n.New(norm)
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{
				Label: tr.T("appmenu.file"),
				Submenu: []*mygo.MenuItem{
					{
						Label: tr.T("appmenu.new_window"),
						Click: func(*mygo.MenuItem, *mygo.Window) {
							go openWindow(provider.LocalHostID, startDir, false)
						},
					},
					{
						Label:       tr.T("appmenu.new_tab"),
						Accelerator: newTab,
						Click: func(_ *mygo.MenuItem, win *mygo.Window) {
							if cur := appForWindow(win); cur != nil {
								cur.OpenNewTab()
							} else {
								go openWindow(provider.LocalHostID, startDir, false)
							}
						},
					},
					mygo.Separator(),
					{
						Label:       tr.T("appmenu.close_tab"),
						Accelerator: closeTab,
						Click: func(_ *mygo.MenuItem, win *mygo.Window) {
							if cur := appForWindow(win); cur != nil {
								cur.CloseActiveTabOrWindow()
							}
						},
					},
					{
						Label:       tr.T("appmenu.close_window"),
						Accelerator: closeWindow,
						Click: func(_ *mygo.MenuItem, win *mygo.Window) {
							if win != nil {
								win.Close()
							}
						},
					},
				},
			},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu},
			{Role: mygo.RoleWindowMenu},
		}))
	}

	globalHotkeyCallback := func() {
		if cur := activeApp(); cur != nil {
			cur.OpenQuickJump()
			return
		}
		go func() {
			a := openWindow(provider.LocalHostID, startDir, false)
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

	openWindow = func(hostID provider.HostID, dir string, isInitial bool) *mainwin.App {
		tWin := time.Now()
		winApp := mainwin.NewAppForHostDeferred(eng, hostID, dir)
		winApp.EnableConfigPersistence()
		winApp.SetOpenWindowHandler(func(h provider.HostID, targetDir string) {
			go openWindow(h, targetDir, false)
		})
		winApp.SetShortcutCaptureHandler(suspendShortcutCapture)
		winApp.SetGlobalShortcutHandler(applyGlobalShortcut)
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
			updateTrayQuickJumpAccelerator(effectiveGlobalShortcut())
		})

		firstFrameCh := make(chan struct{})
		if isInitial {
			var firstOnce sync.Once
			winApp.SetOnFirstFrame(func() {
				firstOnce.Do(func() {
					prof.mark("ui.first_frame", 0)
					close(firstFrameCh)
					winApp.StartMacOSPermissionOnboarding()
				})
			})
			winApp.SetOnStartupTiming(func(stage string, dur time.Duration) {
				prof.mark("ui."+stage, dur)
			})
		} else {
			// Every window needs a permission snapshot so its Settings card and
			// manual reindex gate reflect the current macOS privacy state.
			winApp.SetOnFirstFrame(winApp.StartMacOSPermissionOnboarding)
		}

		winOpts := mygo.WindowOptions{
			Title:           winApp.WindowTitle(),
			Width:           1320,
			Height:          840,
			MinWidth:        920,
			MinHeight:       580,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  42,
			BackgroundColor: winApp.CanvasBackgroundHex(),
			Content:         ui.View(winApp.View),
		}
		if runtime.GOOS == "darwin" {
			// Center 12pt macOS traffic lights inside the 42px top bar: (42 - 12) / 2 = 15.
			winOpts.TrafficLightPosition = &mygo.Point{X: 14, Y: 15}
		} else {
			// On Linux and Windows, draw unified top-right window controls vertically centered in the 42px top bar.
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
		winMu.Unlock()

		win.OnClose(func(*mygo.CloseEvent) {
			wasS3 := winApp.UsesS3()
			winApp.Close()
			winMu.Lock()
			delete(appsByWindow, win)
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
		})

		if isInitial {
			// Defer non-critical OS integrations (updater, global shortcut, tray icon) until
			// after the initial window paints its first frame so launch never stalls behind them.
			go func() {
				select {
				case <-firstFrameCh:
				case <-time.After(150 * time.Millisecond):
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
								go openWindow(provider.LocalHostID, startDir, false)
							}
						},
					},
					trayQuickJump,
					{
						Label: tr.T("tray.reindex"),
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if cur := activeApp(); cur != nil {
								cur.ReindexAsync()
							} else if runtime.GOOS == "darwin" && !eng.IndexingStarted() {
								go func() {
									a := openWindow(provider.LocalHostID, startDir, false)
									a.ReindexAsync()
								}()
							} else if eng.IndexingStarted() {
								go eng.Indexer.ScanAll(context.Background())
							}
						},
					},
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
				prof.mark("tray.created", time.Since(tTray))

				startupLogPath := filepath.Join(config.DataDir(), "startup.log")
				prof.flushToFile(startupLogPath)
				time.AfterFunc(1200*time.Millisecond, func() {
					prof.flushToFile(startupLogPath)
				})
			}()
		}

		return winApp
	}

	defer func() {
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
		if cur := activeApp(); cur != nil {
			cur.ShowWindow()
			return
		}
		<-engReady
		if engErr == nil && eng != nil {
			openWindow(provider.LocalHostID, startDir, false)
		}
	})

	mygo.App.WhenReady(func() {
		prof.mark("mygo.WhenReady", 0)
		<-engReady
		if engErr != nil {
			log.Fatalf("failed to initialize engine: %v", engErr)
		}
		openWindow(provider.LocalHostID, startDir, true)
		winMu.Lock()
		initialReady = true
		winMu.Unlock()
		applyMacAppMenu(cfg.Language)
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
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	st := eng.Indexer.Status()
	fmt.Printf("Indexed %d paths into %s\n", st.Indexed, config.DBPath())
}

func runCLISearch(query string) {
	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	hits := eng.Search.Search(context.Background(), query, 20)
	for i, h := range hits {
		kind := "F"
		if h.IsDir {
			kind = "D"
		}
		fmt.Printf("%2d. [%s] %.3f  %s\n", i+1, kind, h.Score, h.DisplayPath)
	}
}

func runCLIClassify(dir string) {
	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	roots := cfg.AI.ContentRoots
	if dir != "" {
		roots = []string{dir}
	}
	ctx := context.Background()
	stats := eng.AI.ScanContentAndEnqueue(ctx, roots)
	processed := eng.AI.ProcessBatch(ctx, 100)
	fmt.Printf("Content scan: scanned=%d extracted=%d skipped=%d enqueued=%d | classified=%d\n",
		stats.Scanned, stats.Extracted, stats.Skipped, stats.Enqueued, processed)
}

func runCLIOrganize(dir string) {
	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{DisableWatcher: true})
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	plan, err := eng.AI.BuildOrganizePlan(context.Background(), provider.LocalHostID, dir)
	if err != nil {
		log.Fatal(err)
	}
	if len(plan.Proposals) == 0 {
		fmt.Printf("No files need organizing in %s\n", plan.RootDir)
		return
	}
	fmt.Printf("Organize Plan (dry-run) for %s (%d files):\n", plan.RootDir, len(plan.Proposals))
	for _, p := range plan.Proposals {
		fmt.Printf("  %-32s -> %-18s  [%s]\n", p.FileName, p.TargetFolder+"/"+p.FileName, p.Reason)
	}
}

func runDaemon(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	listen := fs.String("listen", "0.0.0.0:9842", "TLS listen address")
	name := fs.String("name", "", "display name advertised to paired clients")
	pair := fs.Bool("pair", true, "generate and print a one-time 6-digit pairing code on startup")
	_ = fs.Parse(args)

	cfg, _ := config.Load()
	eng, err := engine.New(cfg, engine.Options{})
	if err != nil {
		log.Fatalf("failed to start sonar engine: %v", err)
	}
	defer eng.Close()

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(config.ConfigDir(), "identity"),
		DisplayName: *name,
		LocalFS:     eng.Registry.Local(),
		Store:       eng.Store,
		Search:      eng.Search,
	})
	if err != nil {
		log.Fatalf("failed to initialize daemon: %v", err)
	}
	if err := srv.Start(*listen); err != nil {
		log.Fatalf("failed to bind mTLS listener on %s: %v", *listen, err)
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

func printUsage() {
	fmt.Println(`Sonar — Cross-platform monochrome file manager (Go + MyGo)

Usage:
  sonar [dir]                Launch the desktop GUI (optional initial directory)
  sonar index                Run a one-shot local path index scan
  sonar search <q>           Fuzzy search indexed paths (supports /, #, ?, @ prefixes)
  sonar classify [dir]       Extract content into FTS5 and run rule/AI classification
  sonar organize <dir>       Preview non-destructive folder organize plan (dry-run)
  sonar daemon [flags]       Run headless mTLS remote host daemon (--listen, --name, --pair)`)
}
