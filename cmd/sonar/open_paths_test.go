package main

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func testFileURLForPath(t *testing.T, path string) string {
	t.Helper()
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" && len(p) >= 2 && p[1] == ':' {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func TestParseOpenArgsMultiplePathsRelativeAndSpecialCharacters(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "项目 文件夹")
	file := filepath.Join(dir, "说明 文档.txt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	relDir := filepath.Join("nested", "相对 目录")
	dashRel := "-dash file.txt"

	got := parseOpenArgs([]string{"--unknown-flag", "-ignored-dash", relDir, file, "--", dashRel, file}, root)
	want := []string{filepath.Join(root, relDir), file, filepath.Join(root, dashRel)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseOpenArgs = %#v, want %#v", got, want)
	}

	urlArgs := []string{dir, testFileURLForPath(t, file), dir}
	gotURL := parseOpenArgs(urlArgs, root)
	wantURL := []string{dir, file}
	if !reflect.DeepEqual(gotURL, wantURL) {
		t.Fatalf("parseOpenArgs with file URL = %#v, want %#v", gotURL, wantURL)
	}
	if gotEmpty := parseOpenArgs([]string{"--help", "-v", "--"}, root); len(gotEmpty) != 0 {
		t.Fatalf("flag-only args parsed as %#v, want no paths", gotEmpty)
	}
}

func TestResolveOpenTargetsFiltersMissingAndClassifies(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "folder")
	file := filepath.Join(root, "file.txt")
	missing := filepath.Join(root, "missing.txt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := resolveOpenTargets([]string{file, missing, dir, file, dir}, os.Stat)
	want := []openTarget{
		{Path: file, IsDir: false},
		{Path: dir, IsDir: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolveOpenTargets = %#v, want %#v", got, want)
	}
	if paths := openTargetPaths(got); !reflect.DeepEqual(paths, []string{file, dir}) {
		t.Fatalf("openTargetPaths = %#v", paths)
	}
}

func TestSecondInstanceRequestRouting(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "项目 文件夹")
	file := filepath.Join(folder, "报告 final.txt")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}
	relFolder := filepath.Join("项目 文件夹")

	// Forwarded folder/file paths open targets relative to the second instance working directory.
	req := secondInstanceRequestFromArgs([]string{relFolder, file}, root, os.Stat)
	if req.Send || len(req.OpenTargets) != 2 {
		t.Fatalf("secondInstanceRequest = %+v", req)
	}
	if req.OpenTargets[0].Path != folder || !req.OpenTargets[0].IsDir {
		t.Fatalf("folder target = %+v, want %s dir", req.OpenTargets[0], folder)
	}
	if req.OpenTargets[1].Path != file || req.OpenTargets[1].IsDir {
		t.Fatalf("file target = %+v, want %s file", req.OpenTargets[1], file)
	}

	// Existing "send" routing remains intact and is never treated as a folder path.
	absSend := filepath.Join(t.TempDir(), "abs", "b.txt")
	sendReq := secondInstanceRequestFromArgs([]string{"send", "--host", "ssh-prod", "a.txt", absSend}, root, os.Stat)
	if !sendReq.Send || sendReq.SendHost != "ssh-prod" || len(sendReq.SendPaths) != 2 {
		t.Fatalf("send request = %+v", sendReq)
	}
	if sendReq.SendPaths[0] != filepath.Join(root, "a.txt") || sendReq.SendPaths[1] != absSend {
		t.Fatalf("send paths = %#v", sendReq.SendPaths)
	}
	if malformedSend := secondInstanceRequestFromArgs([]string{"send"}, root, os.Stat); malformedSend.Send || len(malformedSend.OpenTargets) != 0 {
		t.Fatalf("malformed send should not open paths: %+v", malformedSend)
	}

	// A second launch without paths requests activation instead of opening bogus targets.
	if activation := secondInstanceRequestFromArgs(nil, root, os.Stat); activation.Send || len(activation.OpenTargets) != 0 {
		t.Fatalf("empty second instance = %+v", activation)
	}
	if bogus := secondInstanceRequestFromArgs([]string{"--unknown", "does-not-exist"}, root, os.Stat); len(bogus.OpenTargets) != 0 {
		t.Fatalf("missing paths should be ignored: %+v", bogus)
	}
}
