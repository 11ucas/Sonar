package workspace

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
)

func TestRewriteMemberPathsExactAndNested(t *testing.T) {
	root := string(filepath.Separator)
	proj := filepath.Join(root, "proj")
	nested := filepath.Join(proj, "sub", "file.txt")
	sibling := filepath.Join(root, "proj-other", "x")
	moved := filepath.Join(root, "moved")
	movedNested := filepath.Join(moved, "sub", "file.txt")
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "local", Path: proj, Name: "proj", IsDir: true},
			{HostID: "local", Path: nested, Name: "file.txt", IsDir: false, Ext: ".txt"},
			{HostID: "local", Path: sibling, Name: "x", IsDir: false},
			{HostID: "ssh-1", Path: "/proj/sub", Name: "sub", IsDir: true},
		},
	}}
	n := RewriteMemberPaths(items, provider.LocalHostID, proj, moved)
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	if got := items[0].Members[0].Path; got != moved {
		t.Fatalf("exact member = %q, want %q", got, moved)
	}
	if got := items[0].Members[1].Path; got != movedNested {
		t.Fatalf("nested member = %q, want %q", got, movedNested)
	}
	if items[0].Members[1].Name != "file.txt" {
		t.Fatalf("nested name = %q, want file.txt", items[0].Members[1].Name)
	}
	if got := items[0].Members[2].Path; got != sibling {
		t.Fatalf("prefix-sibling must not rewrite, got %q", got)
	}
	if got := items[0].Members[3].Path; got != "/proj/sub" {
		t.Fatalf("other-host member must not rewrite, got %q", got)
	}
}

func TestRewriteMemberPathsLocalRelative(t *testing.T) {
	oldPath := "proj"
	nested := filepath.Join("proj", "sub", "file.txt")
	newPath := "moved"
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "local", Path: oldPath, Name: "proj", IsDir: true},
			{HostID: "local", Path: nested, Name: "file.txt", IsDir: false, Ext: ".txt"},
		},
	}}
	if n := RewriteMemberPaths(items, provider.LocalHostID, oldPath, newPath); n != 2 {
		t.Fatalf("relative changed = %d, want 2", n)
	}
	if got := items[0].Members[0].Path; got != newPath {
		t.Fatalf("relative exact = %q, want %q", got, newPath)
	}
	wantNested := filepath.Join(newPath, "sub", "file.txt")
	if got := items[0].Members[1].Path; got != wantNested {
		t.Fatalf("relative nested = %q, want %q", got, wantNested)
	}
}

func TestRewriteMemberPathsWindows(t *testing.T) {
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "ssh-win", Path: `C:\proj\sub\a.txt`, Name: "a.txt", IsDir: false, Ext: ".txt"},
		},
	}}
	n := RewriteMemberPaths(items, "ssh-win", `C:\proj`, `D:\work`)
	if n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	if got := items[0].Members[0].Path; got != `D:\work\sub\a.txt` {
		t.Fatalf("windows nested = %q", got)
	}
}

func TestMemberKeyDedupe(t *testing.T) {
	ws := config.WorkspaceConfig{Members: []config.WorkspaceMemberConfig{
		{HostID: "local", Path: "/a/b"},
	}}
	if !ContainsMember(ws, provider.LocalHostID, "/a//b") {
		t.Fatalf("cleaned duplicate must be contained")
	}
	if ContainsMember(ws, provider.LocalHostID, "/a/c") {
		t.Fatalf("different path must not be contained")
	}
	if ContainsMember(ws, "ssh-1", "/a/b") {
		t.Fatalf("different host same path must not be contained")
	}
	// Parent+child overlap is allowed (Q12).
	if ContainsMember(ws, provider.LocalHostID, "/a/b/c") {
		t.Fatalf("child of a member is a distinct member")
	}
}

func TestNameTakenCaseInsensitive(t *testing.T) {
	items := []config.WorkspaceConfig{
		{ID: "ws-1", Name: "My Project"},
		{ID: "ws-2", Name: "Other"},
	}
	if !NameTaken(items, " my project ", "") {
		t.Fatalf("trimmed case-insensitive name must be taken")
	}
	if NameTaken(items, "My Project", "ws-1") {
		t.Fatalf("excluding self must not flag its own name")
	}
	if NameTaken(items, "Fresh", "") {
		t.Fatalf("fresh name must be free")
	}
}

func TestCleanPathBaseNameExtAndLookup(t *testing.T) {
	localRaw := string(filepath.Separator) + "a//b/../c.txt"
	if got, want := CleanPathForHost(provider.LocalHostID, localRaw), filepath.Clean(localRaw); got != want {
		t.Fatalf("local clean = %q, want %q", got, want)
	}
	localFile := filepath.Join(string(filepath.Separator), "docs", "report.PDF")
	if got := BaseName(provider.LocalHostID, localFile); got != "report.PDF" {
		t.Fatalf("local base = %q", got)
	}
	if got := ExtOf(provider.LocalHostID, localFile); got != ".pdf" {
		t.Fatalf("local ext = %q", got)
	}
	if got := BaseName(provider.LocalHostID, filepath.Join("docs", "report.PDF")); got != "report.PDF" {
		t.Fatalf("local relative base = %q", got)
	}
	if got := CleanPathForHost("ssh-1", "/srv//app/../data/"); got != "/srv/data" {
		t.Fatalf("remote posix clean = %q", got)
	}
	if got := CleanPathForHost("ssh-win", " c:/Work//proj/../App "); got != `C:\Work\App` {
		t.Fatalf("remote windows clean = %q", got)
	}
	if got := BaseName("ssh-win", `C:\Work\App`); got != "App" {
		t.Fatalf("windows base = %q", got)
	}
	if got := BaseName("ssh-1", "/srv/data/"); got != "data" {
		t.Fatalf("posix base = %q", got)
	}
	if got := ExtOf("ssh-win", `C:\Work\REPORT.PDF`); got != ".pdf" {
		t.Fatalf("windows ext = %q", got)
	}
	m := config.WorkspaceMemberConfig{HostID: "ssh-1", Path: "/srv/data", Name: "", ModTime: "not-a-time"}
	if got := DisplayNameOf(m); got != "data" {
		t.Fatalf("fallback display = %q", got)
	}
	if !CachedModTimeOf(m).IsZero() {
		t.Fatalf("invalid modtime must parse as zero")
	}
	m.ModTime = "2026-12-25T10:00:00Z"
	if got := CachedModTimeOf(m); got.UTC().Format(time.RFC3339) != m.ModTime {
		t.Fatalf("cached modtime = %v", got)
	}
	items := []config.WorkspaceConfig{
		{ID: "ws-a", Name: "A"},
		{ID: "ws-b", Name: "B"},
	}
	if idx := IndexOf(items, "ws-b"); idx != 1 {
		t.Fatalf("IndexOf = %d", idx)
	}
	if idx := IndexOf(items, "missing"); idx != -1 {
		t.Fatalf("IndexOf missing = %d", idx)
	}
	if ws, ok := Find(items, "ws-a"); !ok || ws.Name != "A" {
		t.Fatalf("Find = %+v ok=%v", ws, ok)
	}
	if a, b := NewID(), NewID(); !strings.HasPrefix(a, "ws-") || !strings.HasPrefix(b, "ws-") || a == b {
		t.Fatalf("NewID must be unique with ws- prefix: %q %q", a, b)
	}
}

func TestRewriteMemberPathsLocalWindowsStylePath(t *testing.T) {
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "local", Path: `C:\proj`, Name: "proj", IsDir: true},
			{HostID: "local", Path: `c:\PROJ\sub\a.TXT`, Name: "a.TXT", IsDir: false, Ext: ".txt"},
		},
	}}
	if n := RewriteMemberPaths(items, provider.LocalHostID, `C:\proj`, `D:\work`); n != 2 {
		t.Fatalf("local windows-style changed = %d, want 2", n)
	}
	if got := items[0].Members[0].Path; got != `D:\work` {
		t.Fatalf("local windows-style exact = %q", got)
	}
	if got := items[0].Members[1].Path; got != `D:\work\sub\a.TXT` {
		t.Fatalf("local windows-style nested = %q", got)
	}
	if got := BaseName(provider.LocalHostID, `C:\Proj\file.txt`); got != "file.txt" {
		t.Fatalf("local windows-style base = %q", got)
	}
}

func TestRewriteMemberPathsWindowsCaseInsensitiveAndNoop(t *testing.T) {
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "ssh-win", Path: `c:\proj`, Name: "proj", IsDir: true},
			{HostID: "ssh-win", Path: `C:\PROJ\sub\a.TXT`, Name: "a.TXT", IsDir: false, Ext: ".txt"},
			{HostID: "ssh-win", Path: `C:\proj2\a.txt`, Name: "a.txt"},
		},
	}}
	if n := RewriteMemberPaths(items, "ssh-win", `c:\proj`, `D:\New`); n != 2 {
		t.Fatalf("windows case-insensitive changed = %d, want 2", n)
	}
	if got := items[0].Members[0].Path; got != `D:\New` || items[0].Members[0].Name != "New" {
		t.Fatalf("exact windows member = %+v", items[0].Members[0])
	}
	if got := items[0].Members[1].Path; got != `D:\New\sub\a.TXT` || items[0].Members[1].Ext != ".txt" {
		t.Fatalf("nested windows member = %+v", items[0].Members[1])
	}
	if got := items[0].Members[2].Path; got != `C:\proj2\a.txt` {
		t.Fatalf("sibling prefix must not rewrite: %q", got)
	}
	if n := RewriteMemberPaths(items, "ssh-win", `C:\proj`, `c:\proj`); n != 0 {
		t.Fatalf("same cleaned path must be no-op, got %d", n)
	}
}

func TestContainsMemberWindowsPathNormalization(t *testing.T) {
	ws := config.WorkspaceConfig{Members: []config.WorkspaceMemberConfig{
		{HostID: "ssh-win", Path: `C:\Work\a.txt`},
	}}
	if !ContainsMember(ws, "ssh-win", "c:/work//a.txt") {
		t.Fatalf("windows path should match after normalization")
	}
	if ContainsMember(ws, "ssh-linux", `C:\Work\a.txt`) {
		t.Fatalf("different host must not match")
	}
}

func TestMemberFromEntryCache(t *testing.T) {
	entPath := filepath.Join(string(filepath.Separator), "docs", "report.PDF")
	ent := provider.Entry{HostID: provider.LocalHostID, Path: entPath, IsDir: false}
	m := MemberFromEntry(ent)
	if m.Path != CleanPathForHost(provider.LocalHostID, entPath) {
		t.Fatalf("member path = %q, want cleaned %q", m.Path, CleanPathForHost(provider.LocalHostID, entPath))
	}
	if m.Name != "report.PDF" || m.Ext != ".pdf" {
		t.Fatalf("unexpected cache: %+v", m)
	}
	if got := DisplayNameOf(m); got != "report.PDF" {
		t.Fatalf("display = %q", got)
	}
	m.Alias = "Quarterly"
	if got := DisplayNameOf(m); got != "Quarterly" {
		t.Fatalf("alias display = %q", got)
	}
}
