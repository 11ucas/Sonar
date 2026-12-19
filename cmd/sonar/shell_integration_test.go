package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecondInstanceNewWindowAndOpenFlags(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "报告 2026.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	req := secondInstanceRequestFromArgs([]string{"--new-window", file}, root, os.Stat)
	if !req.NewWindow || req.Send || len(req.OpenTargets) != 1 || req.OpenTargets[0].Path != file {
		t.Fatalf("--new-window request = %+v", req)
	}
	emptyNew := secondInstanceRequestFromArgs([]string{"--new-window"}, root, os.Stat)
	if !emptyNew.NewWindow || len(emptyNew.OpenTargets) != 0 {
		t.Fatalf("bare --new-window request = %+v", emptyNew)
	}
	// Jump List "Open Sonar" has no paths and must activate the existing window.
	activate := secondInstanceRequestFromArgs([]string{"--open"}, root, os.Stat)
	if activate.NewWindow || activate.Send || len(activate.OpenTargets) != 0 {
		t.Fatalf("--open request = %+v", activate)
	}
	// Flags after -- are literal path arguments, not options.
	literalName := "--new-window"
	literal := filepath.Join(root, literalName)
	if err := os.WriteFile(literal, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	literalReq := secondInstanceRequestFromArgs([]string{"--", literalName}, root, os.Stat)
	if literalReq.NewWindow || len(literalReq.OpenTargets) != 1 || literalReq.OpenTargets[0].Path != literal {
		t.Fatalf("literal -- request = %+v", literalReq)
	}
}

func TestJumpListTasksLocalizedAndCarryArgs(t *testing.T) {
	en := jumpListTasks("en")
	if len(en) != 2 {
		t.Fatalf("EN jump list tasks = %d, want 2", len(en))
	}
	if en[0].Title != "New Window" || en[1].Title != "Open Sonar" {
		t.Fatalf("EN jump list titles = %q / %q", en[0].Title, en[1].Title)
	}
	if en[0].Description == "" || en[1].Description == "" {
		t.Fatal("EN jump list descriptions must not be empty")
	}
	if len(en[0].Args) != 1 || en[0].Args[0] != "--new-window" {
		t.Fatalf("new window args = %v", en[0].Args)
	}
	if len(en[1].Args) != 1 || en[1].Args[0] != "--open" {
		t.Fatalf("open args = %v", en[1].Args)
	}

	zh := jumpListTasks("zh-CN")
	if zh[0].Title != "新建窗口" || zh[1].Title != "打开 Sonar" {
		t.Fatalf("ZH jump list titles = %q / %q", zh[0].Title, zh[1].Title)
	}
	for i, task := range zh {
		if task.Title == "" || task.Description == "" || len(task.Args) == 0 {
			t.Errorf("zh task[%d] missing fields: %+v", i, task)
		}
	}
	for i, task := range en {
		if task.Title == "" || task.Description == "" || len(task.Args) == 0 {
			t.Errorf("en task[%d] missing fields: %+v", i, task)
		}
	}

	// No-op on non-Windows and safe before MyGo's app loop is ready.
	applyJumpListTasks("en")
}
