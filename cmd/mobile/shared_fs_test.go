package mobile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

type stubSharedDocs struct {
	listJSON      string
	statJSON      string
	favoritesJSON string
}

func (s *stubSharedDocs) ListJSON(string) (string, error)     { return s.listJSON, nil }
func (s *stubSharedDocs) StatJSON(string) (string, error)     { return s.statJSON, nil }
func (s *stubSharedDocs) AccessVersion(string) (int64, error) { return 1, nil }
func (s *stubSharedDocs) OpenReadFD(string) (int64, error)    { return 0, errors.New("unsupported") }
func (s *stubSharedDocs) FavoritesJSON() (string, error) {
	if s.favoritesJSON == "" {
		return "[]", nil
	}
	return s.favoritesJSON, nil
}
func (s *stubSharedDocs) SaveNewFile(string, string, *ShareAccess) error {
	return errors.New("unsupported")
}
func (s *stubSharedDocs) MakeDirectory(string) error          { return errors.New("unsupported") }
func (s *stubSharedDocs) RenameDocument(string, string) error { return errors.New("unsupported") }
func (s *stubSharedDocs) DeleteFile(string) error             { return errors.New("unsupported") }

func TestSharedFSNormalizesDotfileHiddenFlag(t *testing.T) {
	fs := &sharedFS{
		docs: &stubSharedDocs{
			listJSON: `[
				{"path":"/Docs/.nomedia","name":".nomedia","isDir":false},
				{"path":"/Docs/.cache","name":".cache","isDir":true},
				{"path":"/Docs/readme.txt","name":"readme.txt","isDir":false}
			]`,
			statJSON: `{"path":"/Docs/.nomedia","name":".nomedia","isDir":false}`,
		},
	}

	entries, err := fs.ListDir(context.Background(), "/Docs")
	if err != nil {
		t.Fatalf("ListDir failed: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if !entries[0].IsHidden || !entries[1].IsHidden {
		t.Fatalf("expected dot-prefixed Android entries to be hidden: %+v", entries)
	}
	if entries[2].IsHidden {
		t.Fatalf("expected regular Android entry not to be hidden: %+v", entries[2])
	}

	st, err := fs.Stat(context.Background(), "/Docs/.nomedia")
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if !st.IsHidden {
		t.Fatalf("expected Stat on dotfile to set IsHidden=true: %+v", st)
	}
}

func TestSharedFSAdvertisesFavoritesAndRejectsReadOnlyWrites(t *testing.T) {
	fs := &sharedFS{
		docs: &stubSharedDocs{
			favoritesJSON: `[
				{"kind":"home","path":"/"},
				{"kind":"photos","path":"/Photos","readOnly":true},
				{"kind":"videos","path":"/Videos","readOnly":true}
			]`,
		},
		stageDir: t.TempDir(),
	}

	favorites, known := fs.HostFavorites()
	if !known || len(favorites) != 3 {
		t.Fatalf("HostFavorites = (%+v, %v), want 3 known favorites", favorites, known)
	}
	if !favorites[1].ReadOnly || favorites[1].Kind != "photos" || favorites[1].Path != "/Photos" {
		t.Fatalf("unexpected read-only favorite: %+v", favorites[1])
	}
	if fs.IsReadOnlyPath("/") || fs.IsReadOnlyPath("/Shared/a.txt") || fs.IsReadOnlyPath("/PhotosArchive/x") {
		t.Fatal("non-media paths must stay writable")
	}
	for _, p := range []string{"/Photos", "/Photos/DCIM/Camera/a.jpg", "/Videos/a.mp4"} {
		if !fs.IsReadOnlyPath(p) {
			t.Fatalf("IsReadOnlyPath(%q) = false, want true", p)
		}
	}

	ctx := context.Background()
	if err := fs.CreateFile(ctx, "/Photos/DCIM/a.jpg", strings.NewReader("x")); !errors.Is(err, provider.ErrReadOnly) {
		t.Fatalf("CreateFile error = %v, want ErrReadOnly", err)
	}
	if err := fs.MkdirSingle(ctx, "/Photos/New"); !errors.Is(err, provider.ErrReadOnly) {
		t.Fatalf("MkdirSingle error = %v, want ErrReadOnly", err)
	}
	if err := fs.RenameNoReplace(ctx, "/Photos/a.jpg", "/Photos/b.jpg"); !errors.Is(err, provider.ErrReadOnly) {
		t.Fatalf("RenameNoReplace error = %v, want ErrReadOnly", err)
	}
	if err := fs.RemoveSingle(ctx, "/Photos/a.jpg"); !errors.Is(err, provider.ErrReadOnly) {
		t.Fatalf("RemoveSingle error = %v, want ErrReadOnly", err)
	}
}
