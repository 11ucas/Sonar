package mountfs

import (
	"errors"
	"testing"
)

func TestNormalizeVirtualPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
		bad  bool
	}{
		{"", "/", false},
		{"/", "/", false},
		{"//a//b/", "/a/b", false},
		{"/a/./b", "/a/b", false},
		{"a/b", "", true},
		{"/a/../b", "", true},
		{"/..", "", true},
		{"/a\x00b", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeVirtualPath(tc.in)
		if tc.bad {
			if !errors.Is(err, ErrInvalidPath) {
				t.Fatalf("normalizeVirtualPath(%q) err=%v, want ErrInvalidPath", tc.in, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("normalizeVirtualPath(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestPathMapperGeneric(t *testing.T) {
	p := newFakeProvider("daemon", map[string]string{"/docs/a.txt": "x"})
	m, err := newPathMapper(p, "/docs")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := m.providerPath("/", true); got != "/docs" {
		t.Fatalf("root provider path = %q, want /docs", got)
	}
	if got, _ := m.providerPath("/a.txt", false); got != "/docs/a.txt" {
		t.Fatalf("child provider path = %q", got)
	}
	m2, err := newPathMapper(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := m2.providerPath("/a/b", false); got != "/a/b" {
		t.Fatalf("root child path = %q", got)
	}
}

func TestPathMapperS3(t *testing.T) {
	p := newFakeProvider("s3", map[string]string{"/photos/2026/a b.txt": "x"})
	m, err := newPathMapper(p, "/photos/2026")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := m.providerPath("/", true); got != "/d-photos/d-2026" {
		t.Fatalf("s3 root = %q", got)
	}
	if got, _ := m.providerPath("/a b.txt", false); got != "/d-photos/d-2026/f-a%20b.txt" {
		t.Fatalf("s3 file = %q", got)
	}
	if got, _ := m.providerPath("/sub", true); got != "/d-photos/d-2026/d-sub" {
		t.Fatalf("s3 dir = %q", got)
	}
	root, _ := newPathMapper(p, "/")
	if got, _ := root.providerPath("/", true); got != "/" {
		t.Fatalf("s3 empty root = %q", got)
	}
	if got, _ := root.providerPath("/a/b.txt", false); got != "/d-a/f-b.txt" {
		t.Fatalf("s3 root file = %q", got)
	}
}
