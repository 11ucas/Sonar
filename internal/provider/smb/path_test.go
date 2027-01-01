package smb

import (
	"errors"
	"reflect"
	"testing"
)

func TestSplitPathNormalization(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"/", nil},
		{".", nil},
		{"/a/b.txt", []string{"a", "b.txt"}},
		{"\\a\\b.txt", []string{"a", "b.txt"}},
		{"a\\b/c", []string{"a", "b", "c"}},
		{"/a///./b/", []string{"a", "b"}},
		{"/Docs/报告 1.txt", []string{"Docs", "报告 1.txt"}},
	}
	for _, tc := range cases {
		got, err := splitPath(tc.in)
		if err != nil {
			t.Fatalf("splitPath(%q) error: %v", tc.in, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("splitPath(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

func TestSplitPathRejectsEscapes(t *testing.T) {
	bad := []string{
		"..",
		"/..",
		"/a/../b",
		"/a/.../b",
		"..\\secret",
		"a\\..\\b",
		"/a/.. /b",
		"/a/.../.. /b",
		"//a///./b/",
		"//server/share",
		"\\\\server\\share",
		"C:\\Windows",
		"C:/Windows",
		"/a/\x00b",
	}
	for _, in := range bad {
		if got, err := splitPath(in); err == nil {
			t.Fatalf("splitPath(%q) = %#v, want error", in, got)
		}
	}
}

func TestResolveWithRoot(t *testing.T) {
	p := New(Config{HostID: "smb-1", Addr: "server", Share: "data", Root: "Team\\Docs"})
	rp, err := p.resolve("/reports/../q1")
	if err == nil {
		t.Fatalf("expected traversal error, got %+v", rp)
	}
	rp, err = p.resolve("/reports\\q1.txt")
	if err != nil {
		t.Fatal(err)
	}
	if rp.display != "/reports/q1.txt" {
		t.Fatalf("display = %q", rp.display)
	}
	if rp.remote != "Team\\Docs\\reports\\q1.txt" {
		t.Fatalf("remote = %q", rp.remote)
	}
	root, err := p.resolve("/")
	if err != nil {
		t.Fatal(err)
	}
	if root.display != "/" || root.remote != "Team\\Docs" {
		t.Fatalf("root = %+v", root)
	}
}

func TestNewRejectsInvalidRoot(t *testing.T) {
	p := New(Config{Addr: "server", Share: "data", Root: "../outside"})
	if _, err := p.resolve("/file"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("resolve error = %v, want ErrPathEscape", err)
	}
}

func TestValidateConfig(t *testing.T) {
	valid := Config{Addr: "server", Share: "share", Root: "docs"}
	if err := ValidateConfig(valid); err != nil {
		t.Fatalf("valid config error: %v", err)
	}
	if err := ValidateConfig(Config{Addr: "server", Share: "share", Root: "Team\\Docs"}); err != nil {
		t.Fatalf("valid root error: %v", err)
	}
	for _, cfg := range []Config{
		{Share: "share"},
		{Addr: "server"},
		{Addr: "server", Share: "bad/share"},
		{Addr: "server", Share: "bad\\share"},
		{Addr: "server", Share: "share", Root: "../up"},
		{Addr: "server", Share: "share", Port: 70000},
		{Addr: "smb://server", Share: "share"},
	} {
		if err := ValidateConfig(cfg); err == nil {
			t.Fatalf("ValidateConfig(%+v) succeeded, want error", cfg)
		}
	}
}

func TestAddressDefaultsAndIPv6(t *testing.T) {
	cases := []struct {
		cfg  Config
		want string
	}{
		{Config{Addr: "server"}, "server:445"},
		{Config{Addr: "server", Port: 1445}, "server:1445"},
		{Config{Addr: "server:1445", Port: 445}, "server:1445"},
		{Config{Addr: "::1"}, "[::1]:445"},
		{Config{Addr: "[::1]", Port: 4450}, "[::1]:4450"},
		{Config{Addr: "[::1]:4451"}, "[::1]:4451"},
	}
	for _, tc := range cases {
		got, err := tc.cfg.address()
		if err != nil {
			t.Fatalf("address(%+v) error: %v", tc.cfg, err)
		}
		if got != tc.want {
			t.Fatalf("address(%+v) = %q, want %q", tc.cfg, got, tc.want)
		}
	}
}

func TestIsPathInsideCaseInsensitive(t *testing.T) {
	if !isPathInside([]string{"Docs", "sub", "a"}, []string{"docs", "SUB"}) {
		t.Fatal("expected case-insensitive inside")
	}
	if isPathInside([]string{"Docs", "sub"}, []string{"Docs", "sub"}) {
		t.Fatal("same path should not be inside")
	}
	if !samePath([]string{"Docs", "A"}, []string{"docs", "a"}) {
		t.Fatal("expected samePath case-insensitive")
	}
}
