package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseShellOpenArgs(t *testing.T) {
	work := t.TempDir()
	opts, ok := parseShellOpenArgs([]string{"--new-window", "带 空格/file.txt", "--open", "--", "-weird.txt"}, work)
	if !ok || !opts.NewWindow || len(opts.Paths) != 2 {
		t.Fatalf("parseShellOpenArgs = %+v ok=%v", opts, ok)
	}
	if want := filepath.Join(work, "带 空格/file.txt"); opts.Paths[0] != want {
		t.Errorf("relative path = %q, want %q", opts.Paths[0], want)
	}
	if want := filepath.Join(work, "-weird.txt"); opts.Paths[1] != want {
		t.Errorf("path after -- = %q, want %q", opts.Paths[1], want)
	}

	// Absolute Windows paths (drive and UNC) must not be joined to the current
	// working directory even when parsed on another platform.
	windowsPaths := []string{
		`C:\Users\张三\My Documents\a.txt`,
		`\\server\共享 文件夹\b.txt`,
	}
	opts, ok = parseShellOpenArgs(windowsPaths, work)
	if !ok || opts.NewWindow || len(opts.Paths) != 2 {
		t.Fatalf("windows paths parse = %+v ok=%v", opts, ok)
	}
	if runtime.GOOS == "windows" {
		for i, want := range windowsPaths {
			if opts.Paths[i] != want {
				t.Errorf("windows path[%d] = %q, want %q", i, opts.Paths[i], want)
			}
		}
	} else {
		for i, want := range windowsPaths {
			if filepath.IsAbs(opts.Paths[i]) && opts.Paths[i] != want {
				t.Errorf("windows path[%d] unexpectedly rewritten: %q want %q", i, opts.Paths[i], want)
			}
		}
	}

	opts, ok = parseShellOpenArgs([]string{"--open"}, work)
	if !ok || opts.NewWindow || len(opts.Paths) != 0 {
		t.Fatalf("--open parse = %+v ok=%v", opts, ok)
	}

	for _, args := range [][]string{
		nil,
		{"send", "a.txt"},
		{"index"},
		{"--unknown-flag"},
	} {
		if _, ok := parseShellOpenArgs(args, work); ok {
			t.Errorf("parseShellOpenArgs(%v) should not be recognized", args)
		}
	}
}

func TestLocalOpenTargetHandlesSpacesAndChinese(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "项目 目录")
	file := filepath.Join(dir, "报告 2026.txt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	gotDir, selected := localOpenTarget(dir)
	if gotDir != dir || selected != "" {
		t.Fatalf("directory target = (%q, %q), want (%q, %q)", gotDir, selected, dir, "")
	}
	gotDir, selected = localOpenTarget(file)
	if gotDir != dir || selected != file {
		t.Fatalf("file target = (%q, %q), want (%q, %q)", gotDir, selected, dir, file)
	}
	if gotDir, selected = localOpenTarget(""); gotDir != "" || selected != "" {
		t.Fatalf("empty target = (%q, %q)", gotDir, selected)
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
