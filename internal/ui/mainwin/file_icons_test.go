package mainwin

import (
	"image/color"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestEntryIcon(t *testing.T) {
	cases := []struct {
		name string
		ext  string
		dir  bool
		want *ui.SVG
	}{
		{name: "notes.pdf", dir: true, want: theme.FileFolder},
		{name: "Sample.APP", dir: true, want: theme.FileApp},
		{name: "README", want: theme.FileGeneric},
		{name: "file.unknown", want: theme.FileGeneric},
		{name: "notes.md", want: theme.FileText},
		{name: "report.PDF", want: theme.FilePDF},
		{name: "budget", ext: ".XLSX", want: theme.FileSheet},
		{name: "talk.key", want: theme.FileSlides},
		{name: "main.go", want: theme.FileCode},
		{name: "settings.toml", want: theme.FileConfig},
		{name: "photo.HEIC", want: theme.FileImage},
		{name: "clip.mov", want: theme.FileVideo},
		{name: "track.flac", want: theme.FileAudio},
		{name: "backup.tar.gz", want: theme.FileArchive},
		{name: "setup.msi", want: theme.FileApp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := entryIcon(provider.Entry{Name: tc.name, Ext: tc.ext, IsDir: tc.dir}); got != tc.want {
				t.Errorf("unexpected icon for %q (ext %q, directory %t)", tc.name, tc.ext, tc.dir)
			}
		})
	}
}

func TestEntryRowIconPreservesArtworkColor(t *testing.T) {
	app := &App{chromePlatform: "darwin"}
	entry := provider.Entry{Name: "main.go", Path: "/remote/main.go", HostID: "remote"}
	view := ui.NewTester(func(c *ui.Context) {
		app.viewEntryRowIcon(c, entry)
	}, 50, 50)
	view.SetScale(2)
	view.Frame()
	if !hasColorNear(view.Image(), color.RGBA{R: 0x64, G: 0x54, B: 0xe2, A: 0xff}, 20) {
		t.Fatal("expected the code icon's purple artwork to survive UI rendering")
	}
}

func TestUsesNativeAppIconOnlyForLocalMacApps(t *testing.T) {
	app := &App{chromePlatform: "darwin"}
	if !app.usesNativeAppIcon(provider.Entry{
		HostID: provider.LocalHostID,
		Path:   "/Applications/Sample.app",
		Name:   "Sample.app",
		IsDir:  true,
	}) {
		t.Fatal("expected a local macOS .app bundle to keep its native application icon")
	}

	cases := []struct {
		name string
		ent  provider.Entry
	}{
		{name: "local file", ent: provider.Entry{HostID: provider.LocalHostID, Path: "/Users/me/notes.txt", Name: "notes.txt"}},
		{name: "local folder", ent: provider.Entry{HostID: provider.LocalHostID, Path: "/Users/me/Documents", Name: "Documents", IsDir: true}},
		{name: "cloud-only app", ent: provider.Entry{HostID: provider.LocalHostID, Path: "/Applications/Sample.app", Name: "Sample.app", IsDir: true, Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly})}},
		{name: "remote app", ent: provider.Entry{HostID: "remote-mac", Path: "/Applications/Sample.app", Name: "Sample.app", IsDir: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if app.usesNativeAppIcon(tc.ent) {
				t.Fatalf("expected %s to use built-in vector artwork", tc.name)
			}
		})
	}

	app.SetChromePlatform("linux")
	if app.usesNativeAppIcon(provider.Entry{HostID: provider.LocalHostID, Path: "/home/me/Sample.app", Name: "Sample.app", IsDir: true}) {
		t.Fatal("expected non-macOS platforms to use built-in vector artwork")
	}
}
