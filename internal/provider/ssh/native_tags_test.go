package sshprov

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
)

func TestShellArgEscapesHostilePaths(t *testing.T) {
	cases := map[string]string{
		"/tmp/plain.txt":       "'/tmp/plain.txt'",
		"/tmp/a b.txt":         "'/tmp/a b.txt'",
		"/tmp/it's here.txt":   `'/tmp/it'\''s here.txt'`,
		"/tmp/$(touch pwned)":  "'/tmp/$(touch pwned)'",
		"/tmp/`touch pwned`":   "'/tmp/`touch pwned`'",
		"/tmp/line\nbreak.txt": "'/tmp/line\nbreak.txt'",
	}
	for input, want := range cases {
		if got := shellArg(input); got != want {
			t.Fatalf("shellArg(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDecodeRemoteTagsHexAndMalformed(t *testing.T) {
	want := []provider.NativeTag{{Name: "客户 发票", Color: 4}, {Name: "Needs Review", Color: 7}}
	raw, err := nativetag.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeRemoteTags([]byte(strings.ToUpper(hex.EncodeToString(raw)) + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("decoded tags = %+v", got)
	}
	if got, err := decodeRemoteTags(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty tags = %+v err=%v", got, err)
	}
	for _, bad := range []string{"xyz", "bplist00", hex.EncodeToString([]byte("bplist00-truncated"))} {
		if _, err := decodeRemoteTags([]byte(bad)); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestDecodeRemoteTagsUnicodePathTagKeys(t *testing.T) {
	// Ensure Finder's UTF-16 branch works through the SSH hex transport.
	tags := []provider.NativeTag{{Name: "🚀 Launch", Color: 2}}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeRemoteTags([]byte(hex.EncodeToString(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != tags[0] {
		t.Fatalf("unicode tags = %+v", got)
	}
}
