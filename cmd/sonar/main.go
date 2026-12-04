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
	"strings"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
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

func runGUI() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load warning: %v (using defaults)", err)
	}

	eng, err := engine.New(cfg, engine.Options{
		TrashFn: mygo.Shell.TrashItemResult,
	})
	if err != nil {
		log.Fatalf("failed to initialize engine: %v", err)
	}
	defer eng.Close()

	startDir := engine.DefaultStartDir()
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		if st, err := os.Stat(os.Args[1]); err == nil && st.IsDir() {
			startDir = os.Args[1]
		}
	}

	app := mainwin.NewApp(eng, startDir)
	defer app.Close()
	app.EnableConfigPersistence()

	var tray *mygo.Tray

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Sonar",
			Width:     1320,
			Height:    840,
			MinWidth:  920,
			MinHeight: 580,
			Content:   ui.View(app.View),
		})
		app.AttachWindow(win)

		if cfg.GlobalShortcut != "" {
			if err := mygo.GlobalShortcut.Register(cfg.GlobalShortcut, func() {
				app.OpenQuickJump()
			}); err != nil {
				log.Printf("global shortcut (%s) unavailable: %v", cfg.GlobalShortcut, err)
			}
		}

		// Register system tray (gracefully skipped on Linux desktops without appindicator3).
		tr := i18n.New(cfg.Language)
		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: tr.T("tray.open"),
				Click: func(*mygo.MenuItem, *mygo.Window) { app.ShowWindow() },
			},
			{
				Label:       tr.T("tray.quick_jump"),
				Accelerator: cfg.GlobalShortcut,
				Click:       func(*mygo.MenuItem, *mygo.Window) { app.OpenQuickJump() },
			},
			{
				Label: tr.T("tray.reindex"),
				Click: func(*mygo.MenuItem, *mygo.Window) { app.ReindexAsync() },
			},
			mygo.Separator(),
			{
				Label: tr.T("tray.quit"),
				Role:  mygo.RoleQuit,
			},
		})
		t, err := mygo.NewTray(mygo.TrayOptions{
			Icon:           renderTrayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        "Sonar",
			Menu:           trayMenu,
		})
		if err != nil {
			log.Printf("system tray unavailable: %v", err)
		} else {
			tray = t
			_ = tray
		}
	})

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
