package mainwin

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/egoist/mygo/ui"
)

func TestIsImagePrimary(t *testing.T) {
	file := func(name string) provider.Entry {
		return provider.Entry{Name: name}
	}
	hidden := func(name string) provider.Entry {
		return provider.Entry{Name: name, IsHidden: true}
	}
	dir := func(name string) provider.Entry {
		return provider.Entry{Name: name, IsDir: true}
	}
	images := func(n int, ext string) []provider.Entry {
		out := make([]provider.Entry, n)
		for i := range out {
			out[i] = file(fmt.Sprintf("img-%d%s", i, ext))
		}
		return out
	}
	with := func(base []provider.Entry, extra ...provider.Entry) []provider.Entry {
		return append(append([]provider.Entry{}, base...), extra...)
	}

	fourJPG := images(4, ".jpg")
	cases := []struct {
		name       string
		entries    []provider.Entry
		showHidden bool
		want       bool
	}{
		{name: "exactly 80 percent", entries: with(fourJPG, file("notes.txt")), want: true},
		{name: "below 80 percent", entries: with(fourJPG, file("a.txt"), file("b.txt")), want: false},
		{name: "only three images", entries: images(3, ".png"), want: false},
		{name: "directories ignored", entries: with(fourJPG, dir("album"), dir("more")), want: true},
		{name: "junk ignored", entries: with(fourJPG, file(".DS_Store"), file("Thumbs.db"), file("desktop.ini"), file(".localized")), want: true},
		{name: "sidecars ignored", entries: with(fourJPG, file("img-0.xmp"), file("img-1.aae"), file("img-2.thm"), file("img-3.pp3"), file("img-0.on1"), file("img-1.dop")), want: true},
		{name: "raw counts", entries: images(4, ".CR2"), want: true},
		{name: "hidden ignored while concealed", entries: with(fourJPG, hidden("secret.txt"), hidden("other.txt")), showHidden: false, want: true},
		{name: "hidden counted when shown", entries: with(fourJPG, hidden("a.txt"), hidden("b.txt")), showHidden: true, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isImagePrimary(tc.entries, tc.showHidden); got != tc.want {
				t.Fatalf("isImagePrimary() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestImageFolderAutoGrid(t *testing.T) {
	root := t.TempDir()
	plain := filepath.Join(root, "plain")
	album := filepath.Join(root, "album")
	sidecar := filepath.Join(root, "sidecar")
	hidden := filepath.Join(root, "hidden")
	few := filepath.Join(root, "few")
	repo := filepath.Join(root, "repo")
	repoAlbum := filepath.Join(repo, "album")

	writeNamed := func(dir string, names ...string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	writeNamed(plain, "readme.txt")
	writeNamed(album, "a.jpg", "b.jpg", "c.png", "d.webp", "notes.txt")
	writeNamed(sidecar, "a.jpg", "b.jpg", "c.jpg", "d.jpg", "a.xmp", "b.aae", "c.CR2", "d.dng", ".DS_Store")
	if err := os.MkdirAll(filepath.Join(sidecar, "extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeNamed(hidden, "a.jpg", "b.jpg", "c.jpg", "d.jpg", ".n1.txt", ".n2.txt", ".n3.txt", ".n4.txt", ".n5.txt")
	writeNamed(few, "a.jpg", "b.jpg", "c.jpg")
	writeNamed(repo, "a.jpg", "b.jpg", "c.jpg", "d.jpg")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeNamed(repoAlbum, "a.png", "b.png", "c.png", "d.png")

	app, _ := newTestAppForTree(t, plain)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if app.curViewMode() != ViewList || app.preferredViewMode != ViewList {
		t.Fatalf("plain dir view=%v preferred=%v, want list/list", app.curViewMode(), app.preferredViewMode)
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, album, "")
	tt.Frame()
	if !app.curTab().ImagePrimary || app.curViewMode() != ViewGrid || app.preferredViewMode != ViewList {
		t.Fatalf("album view=%v preferred=%v primary=%v", app.curViewMode(), app.preferredViewMode, app.curTab().ImagePrimary)
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	tt.Frame()
	if app.curViewMode() != ViewList {
		t.Fatalf("leaving album should restore preferred list, got %v", app.curViewMode())
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, album, "")
	app.SetViewMode(ViewList)
	if app.curViewMode() != ViewList || app.preferredViewMode != ViewList {
		t.Fatalf("manual list inside album changed preference: view=%v preferred=%v", app.curViewMode(), app.preferredViewMode)
	}
	app.refreshTabPreserveSelection(app.curTab())
	if app.curViewMode() != ViewList || !app.curTab().ImagePrimary {
		t.Fatalf("refresh should keep the manual list override, view=%v primary=%v", app.curViewMode(), app.curTab().ImagePrimary)
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	app.navigateTo(app.curTab(), provider.LocalHostID, album, "")
	if app.curViewMode() != ViewGrid || app.preferredViewMode != ViewList {
		t.Fatalf("re-entering album should reapply grid without changing preference, view=%v preferred=%v", app.curViewMode(), app.preferredViewMode)
	}

	app.SetViewMode(ViewTree)
	if app.preferredViewMode != ViewList {
		t.Fatalf("manual tree inside album changed preference to %v", app.preferredViewMode)
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	if app.curViewMode() != ViewList {
		t.Fatalf("plain dir after manual tree override = %v, want list", app.curViewMode())
	}

	for _, dir := range []string{sidecar, hidden} {
		app.navigateTo(app.curTab(), provider.LocalHostID, dir, "")
		if !app.curTab().ImagePrimary || app.curViewMode() != ViewGrid {
			t.Fatalf("%s should be image grid, primary=%v view=%v", dir, app.curTab().ImagePrimary, app.curViewMode())
		}
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, few, "")
	if app.curTab().ImagePrimary || app.curViewMode() != ViewList {
		t.Fatalf("three images should stay list, primary=%v view=%v", app.curTab().ImagePrimary, app.curViewMode())
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, repo, "")
	if !app.curTab().IsGitRepo || !app.curTab().ImagePrimary || app.curViewMode() != ViewTree {
		t.Fatalf("image git root should stay tree, git=%v primary=%v view=%v", app.curTab().IsGitRepo, app.curTab().ImagePrimary, app.curViewMode())
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, repoAlbum, "")
	if app.curTab().IsGitRepo || app.curViewMode() != ViewGrid || app.preferredViewMode != ViewList {
		t.Fatalf("album inside repo view=%v git=%v preferred=%v", app.curViewMode(), app.curTab().IsGitRepo, app.preferredViewMode)
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, repo, "")
	app.SetGitAutoTree(false)
	if app.curViewMode() != ViewGrid {
		t.Fatalf("disabling git auto tree on an image repo should fall through to grid, got %v", app.curViewMode())
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	app.navigateTo(app.curTab(), provider.LocalHostID, repo, "")
	if app.curViewMode() != ViewGrid || app.preferredViewMode != ViewList {
		t.Fatalf("image repo with git auto tree off view=%v preferred=%v", app.curViewMode(), app.preferredViewMode)
	}

	app.SetGitAutoTree(true)
	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	app.navigateTo(app.curTab(), provider.LocalHostID, repo, "")
	if app.curViewMode() != ViewTree {
		t.Fatalf("re-enabling git auto tree should restore tree, got %v", app.curViewMode())
	}

	app.SetImageAutoGrid(false)
	if app.curViewMode() != ViewTree {
		t.Fatalf("image setting must not override an open git tree, got %v", app.curViewMode())
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, album, "")
	if app.curViewMode() != ViewList {
		t.Fatalf("image auto grid off should keep preferred list, got %v", app.curViewMode())
	}
	app.SetViewMode(ViewGrid)
	if app.preferredViewMode != ViewList {
		t.Fatalf("manual grid inside an image folder should not change preference, got %v", app.preferredViewMode)
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, plain, "")
	if app.curViewMode() != ViewList {
		t.Fatalf("plain dir preferred changed to %v", app.curViewMode())
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, album, "")
	app.SetImageAutoGrid(true)
	if app.curViewMode() != ViewGrid || app.preferredViewMode != ViewList {
		t.Fatalf("enabling image auto grid view=%v preferred=%v", app.curViewMode(), app.preferredViewMode)
	}

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.HasText("Image Folder Grid") {
		t.Fatal("expected General settings to show Image Folder Grid")
	}
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("图片文件夹默认网格") {
		t.Fatal("expected Chinese General settings to show 图片文件夹默认网格")
	}
}

func TestS3ImageFolderUsesFirstPageOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("list-type") != "2" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, "<ListBucketResult>")
		switch q.Get("prefix") {
		case "start/":
			if q.Get("continuation-token") == "more" {
				for i := 0; i < 10; i++ {
					fmt.Fprintf(w, "<Contents><Key>start/note-%d.txt</Key><Size>1</Size></Contents>", i)
				}
			} else {
				fmt.Fprint(w, "<IsTruncated>true</IsTruncated><NextContinuationToken>more</NextContinuationToken>")
				for _, name := range []string{"a.jpg", "b.jpg", "c.png", "d.webp"} {
					fmt.Fprintf(w, "<Contents><Key>start/%s</Key><Size>1</Size></Contents>", name)
				}
			}
		case "start/mixed/":
			if q.Get("continuation-token") == "rest" {
				for i := 0; i < 8; i++ {
					fmt.Fprintf(w, "<Contents><Key>start/mixed/later-%d.jpg</Key><Size>1</Size></Contents>", i)
				}
			} else {
				fmt.Fprint(w, "<IsTruncated>true</IsTruncated><NextContinuationToken>rest</NextContinuationToken>")
				for _, name := range []string{"a.jpg", "b.jpg", "c.txt", "d.txt"} {
					fmt.Fprintf(w, "<Contents><Key>start/mixed/%s</Key><Size>1</Size></Contents>", name)
				}
			}
		default:
			t.Errorf("unexpected prefix %q", q.Get("prefix"))
		}
		fmt.Fprint(w, "</ListBucketResult>")
	}))
	defer server.Close()

	app := newS3DirectoryTestApp(t, server.URL)
	tab := app.curTab()
	if !tab.ImagePrimary || tab.ViewMode != ViewGrid || tab.s3Next == "" || app.preferredViewMode != ViewList {
		t.Fatalf("first S3 page should open grid, primary=%v view=%v next=%q preferred=%v", tab.ImagePrimary, tab.ViewMode, tab.s3Next, app.preferredViewMode)
	}
	app.loadMoreS3(tab)
	if tab.ViewMode != ViewGrid || !tab.ImagePrimary || tab.s3Next != "" {
		t.Fatalf("loading more must not change the grid decision, view=%v primary=%v next=%q entries=%d", tab.ViewMode, tab.ImagePrimary, tab.s3Next, len(tab.Entries))
	}

	mixed, err := s3prov.Child("/", "mixed", true)
	if err != nil {
		t.Fatal(err)
	}
	app.navigateTo(tab, tab.HostID, mixed, "")
	if tab.ImagePrimary || tab.ViewMode != ViewList || tab.s3Next == "" {
		t.Fatalf("short first page should stay list, primary=%v view=%v next=%q", tab.ImagePrimary, tab.ViewMode, tab.s3Next)
	}
	app.loadMoreS3(tab)
	if tab.ImagePrimary || tab.ViewMode != ViewList {
		t.Fatalf("later image pages must not flip the view, primary=%v view=%v entries=%d", tab.ImagePrimary, tab.ViewMode, len(tab.Entries))
	}
}
