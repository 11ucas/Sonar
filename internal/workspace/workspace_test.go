package workspace

import (
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
)

func TestRewriteMemberPathsExactAndNested(t *testing.T) {
	items := []config.WorkspaceConfig{{
		ID: "ws-1", Name: "W",
		Members: []config.WorkspaceMemberConfig{
			{HostID: "local", Path: "/proj", Name: "proj", IsDir: true},
			{HostID: "local", Path: "/proj/sub/file.txt", Name: "file.txt", IsDir: false, Ext: ".txt"},
			{HostID: "local", Path: "/proj-other/x", Name: "x", IsDir: false},
			{HostID: "ssh-1", Path: "/proj/sub", Name: "sub", IsDir: true},
		},
	}}
	n := RewriteMemberPaths(items, provider.LocalHostID, "/proj", "/moved")
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	if got := items[0].Members[0].Path; got != "/moved" {
		t.Fatalf("exact member = %q, want /moved", got)
	}
	if got := items[0].Members[1].Path; got != "/moved/sub/file.txt" {
		t.Fatalf("nested member = %q, want /moved/sub/file.txt", got)
	}
	if items[0].Members[1].Name != "file.txt" {
		t.Fatalf("nested name = %q, want file.txt", items[0].Members[1].Name)
	}
	if got := items[0].Members[2].Path; got != "/proj-other/x" {
		t.Fatalf("prefix-sibling must not rewrite, got %q", got)
	}
	if got := items[0].Members[3].Path; got != "/proj/sub" {
		t.Fatalf("other-host member must not rewrite, got %q", got)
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

func TestMemberFromEntryCache(t *testing.T) {
	ent := provider.Entry{HostID: provider.LocalHostID, Path: "/docs/report.PDF", IsDir: false}
	m := MemberFromEntry(ent)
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
