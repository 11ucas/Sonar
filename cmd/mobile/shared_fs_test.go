package mobile

import (
	"context"
	"errors"
	"testing"
)

type stubSharedDocs struct {
	listJSON string
	statJSON string
}

func (s *stubSharedDocs) ListJSON(string) (string, error)               { return s.listJSON, nil }
func (s *stubSharedDocs) StatJSON(string) (string, error)               { return s.statJSON, nil }
func (s *stubSharedDocs) AccessVersion(string) (int64, error)           { return 1, nil }
func (s *stubSharedDocs) OpenReadFD(string) (int64, error)              { return 0, errors.New("unsupported") }
func (s *stubSharedDocs) SaveNewFile(string, string, *ShareAccess) error { return errors.New("unsupported") }
func (s *stubSharedDocs) MakeDirectory(string) error                    { return errors.New("unsupported") }
func (s *stubSharedDocs) RenameDocument(string, string) error           { return errors.New("unsupported") }
func (s *stubSharedDocs) DeleteFile(string) error                       { return errors.New("unsupported") }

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
