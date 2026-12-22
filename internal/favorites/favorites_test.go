package favorites

import (
	"encoding/json"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestDisplayFallbackForOS(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		label    string
		targetOS string
		want     string
	}{
		{name: "explicit label wins", path: `C:\Users\Alice\Work`, label: "My Work", targetOS: "windows", want: "My Work"},
		{name: "windows dir basename", path: `C:\Users\Alice\Work`, targetOS: "windows", want: "Work"},
		{name: "windows trailing slash", path: `C:\Users\Alice\Work\`, targetOS: "windows", want: "Work"},
		{name: "windows drive root", path: `C:\`, targetOS: "windows", want: `C:\`},
		{name: "windows lowercase drive", path: `d:/Projects/Sonar/`, targetOS: "windows", want: "Sonar"},
		{name: "unix dir basename", path: `/Users/alice/Projects`, targetOS: "darwin", want: "Projects"},
		{name: "unix root", path: `/`, targetOS: "linux", want: "/"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DisplayFallbackForOS(tc.path, tc.label, tc.targetOS); got != tc.want {
				t.Fatalf("DisplayFallbackForOS(%q, %q, %q) = %q, want %q", tc.path, tc.label, tc.targetOS, got, tc.want)
			}
		})
	}
}

func TestCleanWindowsPath(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: `c:\Users\Alice\Desktop\`, want: `C:\Users\Alice\Desktop`},
		{in: `C:/Users/Alice/./Downloads/`, want: `C:\Users\Alice\Downloads`},
		{in: `c:\`, want: `C:\`},
		{in: `c:`, want: `C:\`},
		{in: `\\server\share\docs\`, want: `\\server\share\docs`},
	}
	for _, tc := range tests {
		if got := CleanWindowsPath(tc.in); got != tc.want {
			t.Fatalf("CleanWindowsPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWrapOptionalJSONDistinguishesNilAndEmpty(t *testing.T) {
	type payload struct {
		Favorites *[]provider.Favorite `json:"favorites,omitempty"`
	}

	rawNil, err := json.Marshal(payload{})
	if err != nil {
		t.Fatal(err)
	}
	if string(rawNil) != `{}` {
		t.Fatalf("nil favorites marshaled as %s, want {}", rawNil)
	}

	rawEmpty, err := json.Marshal(payload{Favorites: WrapOptional(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if string(rawEmpty) != `{"favorites":[]}` {
		t.Fatalf("empty favorites marshaled as %s, want {\"favorites\":[]}", rawEmpty)
	}

	var decodedEmpty payload
	if err := json.Unmarshal(rawEmpty, &decodedEmpty); err != nil {
		t.Fatal(err)
	}
	if decodedEmpty.Favorites == nil || len(*decodedEmpty.Favorites) != 0 {
		t.Fatalf("expected non-nil empty slice after unmarshal, got %+v", decodedEmpty.Favorites)
	}

	var decodedNil payload
	if err := json.Unmarshal(rawNil, &decodedNil); err != nil {
		t.Fatal(err)
	}
	if decodedNil.Favorites != nil {
		t.Fatalf("expected nil slice after unmarshal of {}, got %+v", decodedNil.Favorites)
	}
}

func TestNormalizeKindRecognizesMediaKinds(t *testing.T) {
	for _, kind := range []string{KindPhotos, KindVideos, KindAudio} {
		if got := NormalizeKind("  " + kind + " "); got != kind {
			t.Fatalf("NormalizeKind(%q) = %q, want %q", kind, got, kind)
		}
	}
}

func TestParsePOSIXXDGUserDirs(t *testing.T) {
	content := "XDG_DESKTOP_DIR=\"$HOME/桌面\"\n" +
		"export XDG_DOCUMENTS_DIR=\"$" + "{HOME}/My Docs\"\n" +
		"XDG_PICTURES_DIR=\"Photos\"\n" +
		"XDG_MUSIC_DIR=\"$HOME\"\n" +
		"XDG_VIDEOS_DIR=\"$HOME/\"\n"
	got := ParsePOSIXXDGUserDirs(content, "/home/ops")
	want := map[string]string{
		"XDG_DESKTOP_DIR":   "/home/ops/桌面",
		"XDG_DOCUMENTS_DIR": "/home/ops/My Docs",
		"XDG_PICTURES_DIR":  "/home/ops/Photos",
	}
	if len(got) != len(want) {
		t.Fatalf("ParsePOSIXXDGUserDirs = %+v, want %+v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("ParsePOSIXXDGUserDirs[%q] = %q, want %q", k, got[k], v)
		}
	}
}
