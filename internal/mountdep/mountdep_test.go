package mountdep

import (
	"errors"
	"os"
	"testing"
	"time"
)

type fakeFileInfo struct{ name string }

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return 1 }
func (f fakeFileInfo) Mode() os.FileMode  { return 0 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return false }
func (f fakeFileInfo) Sys() any           { return nil }

func TestDetectFUSE(t *testing.T) {
	okStat := func(string) (os.FileInfo, error) { return fakeFileInfo{"fuse"}, nil }
	missing := func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }

	s := detectFUSE("linux", func(string) (string, error) { return "/usr/bin/fusermount3", nil }, okStat)
	if !s.Supported || !s.Ready || s.Component != "FUSE3" {
		t.Fatalf("ready status = %+v", s)
	}
	s = detectFUSE("linux", func(string) (string, error) { return "", errors.New("not found") }, okStat)
	if s.Ready || s.Action == "" {
		t.Fatalf("missing fusermount status = %+v", s)
	}
	s = detectFUSE("linux", func(string) (string, error) { return "/usr/bin/fusermount3", nil }, missing)
	if s.Ready || s.Action == "" {
		t.Fatalf("missing /dev/fuse status = %+v", s)
	}
}

func TestDetectWinFsp(t *testing.T) {
	okStat := func(string) (os.FileInfo, error) { return fakeFileInfo{"dll"}, nil }
	missing := func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	getenv := func(k string) string {
		if k == "ProgramFiles(x86)" {
			return `C:\Program Files (x86)`
		}
		return ""
	}
	s := detectWinFsp("windows", `C:\Program Files (x86)\WinFsp\`, "2.0.23075", true, missing, getenv)
	if !s.Ready || s.Version != "2.0.23075" || s.Component != "WinFsp" {
		t.Fatalf("registry status = %+v", s)
	}
	s = detectWinFsp("windows", "", "", false, okStat, getenv)
	if !s.Ready {
		t.Fatalf("dll fallback status = %+v", s)
	}
	s = detectWinFsp("windows", "", "", false, missing, getenv)
	if s.Ready || s.Action == "" || s.InstallURL != WinFspDownloadURL {
		t.Fatalf("not installed status = %+v", s)
	}
}

func TestDetectFSKit(t *testing.T) {
	s := detectFSKit("darwin", "15.5", func() (bool, error) { return true, nil })
	if s.Supported || s.Ready || s.Action == "" {
		t.Fatalf("macOS 15 status = %+v", s)
	}
	s = detectFSKit("darwin", "26.0", func() (bool, error) { return false, nil })
	if !s.Supported || s.Ready || s.Action == "" {
		t.Fatalf("disabled extension status = %+v", s)
	}
	s = detectFSKit("darwin", "26.4.1", func() (bool, error) { return true, nil })
	if !s.Supported || !s.Ready {
		t.Fatalf("enabled extension status = %+v", s)
	}
	s = detectFSKit("darwin", "27.3.1", func() (bool, error) { return false, errors.New("boom") })
	if !s.Supported || s.Ready || s.Detail == "" {
		t.Fatalf("error extension status = %+v", s)
	}
	if parseMajorVersion("") != 0 || parseMajorVersion("26.1") != 26 || parseMajorVersion(" 27 ") != 27 {
		t.Fatal("parseMajorVersion mismatch")
	}
}
