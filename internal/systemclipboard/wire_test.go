package systemclipboard

import (
	"bytes"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHDropRoundTripUnicodeAndSpaces(t *testing.T) {
	paths := []string{`C:\Users\测试 User\报告 2026.pdf`, `D:\资料`}
	data, err := encodeHDrop(paths)
	if err != nil {
		t.Fatalf("encodeHDrop: %v", err)
	}
	if len(data) < dropFilesHeaderSize || data[0] != dropFilesHeaderSize {
		t.Fatalf("unexpected header: %v", data[:4])
	}
	if data[16] != 1 {
		t.Fatalf("expected fWide=1, got %d", data[16])
	}
	got := decodeHDrop(data)
	if len(got) != len(paths) {
		t.Fatalf("decoded %d paths, want %d: %#v", len(got), len(paths), got)
	}
	for i := range paths {
		if got[i] != paths[i] {
			t.Fatalf("path %d = %q, want %q", i, got[i], paths[i])
		}
	}
}

func TestHDropDecodeAnsiAndMalformed(t *testing.T) {
	// DROPFILES with fWide=0 and two ANSI paths.
	buf := make([]byte, dropFilesHeaderSize)
	buf[0] = dropFilesHeaderSize
	buf[16] = 0
	buf = append(buf, []byte("C:\\a.txt\x00C:\\b.txt\x00\x00")...)
	got := decodeHDrop(buf)
	if len(got) != 2 || got[0] != `C:\a.txt` || got[1] != `C:\b.txt` {
		t.Fatalf("ansi hdrop = %#v", got)
	}
	if decodeHDrop([]byte{1, 2, 3}) != nil {
		t.Fatal("short hdrop should decode to nil")
	}
	if got := decodeHDrop(append([]byte(nil), make([]byte, dropFilesHeaderSize)...)); len(got) != 0 {
		t.Fatalf("empty hdrop = %#v", got)
	}
	if _, err := encodeHDrop(nil); err == nil {
		t.Fatal("empty path list must fail")
	}
	if _, err := encodeHDrop([]string{"bad\x00path"}); err == nil {
		t.Fatal("NUL path must fail")
	}
}

func TestDropEffectRoundTrip(t *testing.T) {
	copyData := encodeDropEffect(false)
	if !bytes.Equal(copyData, []byte{1, 0, 0, 0}) {
		t.Fatalf("copy effect bytes = %v", copyData)
	}
	if decodeDropEffect(copyData) {
		t.Fatal("copy effect decoded as cut")
	}
	cutData := encodeDropEffect(true)
	if !bytes.Equal(cutData, []byte{2, 0, 0, 0}) {
		t.Fatalf("cut effect bytes = %v", cutData)
	}
	if !decodeDropEffect(cutData) {
		t.Fatal("cut effect did not decode as cut")
	}
	if decodeDropEffect([]byte{3, 0, 0, 0}) {
		t.Fatal("COPY|MOVE must not report cut")
	}
	if decodeDropEffect([]byte{4, 0, 0, 0}) {
		t.Fatal("LINK must not report cut")
	}
	if decodeDropEffect([]byte{2, 0}) {
		t.Fatal("short effect must not report cut")
	}
}

func TestURIListRoundTripAndFiltering(t *testing.T) {
	if runtime.GOOS == "windows" {
		dir := t.TempDir()
		p1 := filepath.Join(dir, "hello world.txt")
		p2 := filepath.Join(dir, "数据 #1.txt")
		data, err := encodeURIList([]string{p1, p2})
		if err != nil {
			t.Fatalf("encodeURIList: %v", err)
		}
		if !bytes.Contains(data, []byte("\r\n")) {
			t.Fatalf("expected CRLF line endings: %q", data)
		}
		got := decodeURIList(data)
		if len(got) != 2 || got[0] != p1 || got[1] != p2 {
			t.Fatalf("decoded = %#v, want %#v", got, []string{p1, p2})
		}
	} else {
		data, err := encodeURIList([]string{"/tmp/hello world.txt", "/tmp/数据 #1.txt"})
		if err != nil {
			t.Fatalf("encodeURIList: %v", err)
		}
		raw := string(data)
		if !strings.Contains(raw, "file:///tmp/hello%20world.txt") {
			t.Fatalf("encoded URI list = %q", raw)
		}
		if !strings.HasSuffix(raw, "\r\n") {
			t.Fatalf("URI list must end with CRLF: %q", raw)
		}
		got := decodeURIList(data)
		want := []string{"/tmp/hello world.txt", "/tmp/数据 #1.txt"}
		if len(got) != len(want) {
			t.Fatalf("decoded = %#v, want %#v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("decoded[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	}

	// Windows drive URL decodes consistently even when tests run on Unix.
	got := decodeURIList([]byte("# comment\r\nfile:///C:/Users/a%20b.txt\r\nhttps://example.com/x\r\nfile://remote/share/y\r\nfile:///C:/Users/a%20b.txt\r\n"))
	if len(got) != 2 {
		t.Fatalf("filtered decoded = %#v", got)
	}
	if got[0] != `C:\Users\a b.txt` {
		t.Fatalf("drive path = %q", got[0])
	}
	if !strings.HasSuffix(got[1], filepath.Join("share", "y")) || !strings.HasPrefix(got[1], `\\remote`) {
		t.Fatalf("UNC path = %q", got[1])
	}

	if _, err := encodeURIList(nil); err == nil {
		t.Fatal("empty list must fail")
	}
	if _, err := encodeURIList([]string{"relative/path"}); err != nil {
		// Relative paths are allowed by the codec; the native backends validate.
		t.Fatalf("unexpected relative path error: %v", err)
	}
	raw, err := fileURLString(`C:\Users\a b.txt`)
	if err != nil || raw != "file:///C:/Users/a%20b.txt" {
		t.Fatalf("fileURLString = %q, %v", raw, err)
	}
}
