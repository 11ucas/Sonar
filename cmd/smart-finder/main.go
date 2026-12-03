package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/smart-finder/smart-finder/internal/config"
	"github.com/smart-finder/smart-finder/internal/engine"
	"github.com/smart-finder/smart-finder/internal/ui/mainwin"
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
		case "daemon":
			fmt.Println("smart-finder daemon mode is scheduled for v0.3 (see docs/architecture.md)")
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

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Smart Finder",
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
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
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

func printUsage() {
	fmt.Println(`Smart Finder — Cross-platform monochrome file manager (Go + MyGo)

Usage:
  smart-finder [dir]         Launch the desktop GUI (optional initial directory)
  smart-finder index         Run a one-shot local path index scan
  smart-finder search <q>    Fuzzy search indexed paths (supports /, #, ?, @ prefixes)
  smart-finder daemon        (v0.3) Run headless remote host daemon`)
}
