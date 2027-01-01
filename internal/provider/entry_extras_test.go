package provider

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestEntrySizeBudget(t *testing.T) {
	// Entry is stored in large slices (100k files), so keep ordinary entries
	// compact. Rare metadata lives behind the Extras pointer.
	if got := unsafe.Sizeof(Entry{}); got > 200 {
		t.Fatalf("unsafe.Sizeof(Entry{}) = %d, want <= 200", got)
	}
}

func TestEntryNilExtrasGettersAreSafe(t *testing.T) {
	e := Entry{Path: "/tmp/a", Name: "a.txt"}
	if e.Extras != nil {
		t.Fatal("zero Entry should have nil Extras")
	}
	if !e.AddedTime().IsZero() || e.CloudState() != CloudNone || e.CloudStub() != "" || e.CloudAppDir() ||
		e.TrashManaged() || e.TrashOriginalPath() != "" || !e.TrashDeletedAt().IsZero() ||
		e.TrashRestorable() || e.TrashBlockReason() != "" || e.TrashInfoPath() != "" {
		t.Fatalf("unexpected non-zero extras getters on zero Entry: %+v", e)
	}
	if e.IsCloudOnly() || e.IsLegacyCloudStub() || e.LogicalPath() != "/tmp/a" {
		t.Fatalf("unexpected derived cloud state: %+v", e)
	}
}

func TestEntryExtrasCopyOnWrite(t *testing.T) {
	when := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	shared := &EntryExtras{AddedTime: when, CloudState: CloudOnly, TrashManaged: true, TrashOriginalPath: "/orig"}
	original := Entry{Path: "/trash/a", Name: "a", Extras: shared}
	clone := original

	if clone.Extras != original.Extras {
		t.Fatal("value copy should initially share the Extras pointer")
	}
	clone.SetCloudStub("/stub")
	if original.CloudStub() != "" || original.CloudState() != CloudOnly {
		t.Fatalf("modifying clone leaked into original: %+v", original)
	}
	if original.Extras == clone.Extras {
		t.Fatal("setter should detach the clone's Extras pointer")
	}
	if clone.AddedTime() != when || !clone.TrashManaged() || clone.TrashOriginalPath() != "/orig" || clone.CloudStub() != "/stub" {
		t.Fatalf("setter lost existing extras fields: %+v", clone)
	}

	clone2 := original
	clone2.UpdateExtras(func(ex *EntryExtras) {
		ex.TrashOriginalPath = "/changed"
		ex.CloudState = CloudDownloading
	})
	if original.TrashOriginalPath() != "/orig" || original.CloudState() != CloudOnly {
		t.Fatalf("UpdateExtras leaked into original: %+v", original)
	}
	if clone2.TrashOriginalPath() != "/changed" || clone2.CloudState() != CloudDownloading {
		t.Fatalf("UpdateExtras did not apply changes: %+v", clone2)
	}

	// SetExtras copies the provided value, and clearing returns to nil extras.
	ex := EntryExtras{CloudAppDir: true}
	e := Entry{}
	e.SetExtras(&ex)
	ex.CloudAppDir = false
	if !e.CloudAppDir() {
		t.Fatal("SetExtras should copy the source extras")
	}
	e.SetCloudAppDir(false)
	if e.Extras != nil {
		t.Fatalf("all-zero extras should collapse to nil, got %+v", e.Extras)
	}
	e.SetTrashManaged(true)
	e.ClearExtras()
	if e.Extras != nil || e.TrashManaged() {
		t.Fatal("ClearExtras should drop all extras")
	}
}

func TestEntryExtrasJSONRoundTrip(t *testing.T) {
	added := time.Date(2026, 1, 2, 3, 4, 5, 600, time.UTC)
	deleted := time.Date(2026, 2, 3, 4, 5, 6, 700, time.UTC)
	full := Entry{
		HostID:          LocalHostID,
		Path:            "/tmp/full.txt",
		SourcePath:      "/orig/full.txt",
		Name:            "full.txt",
		Ext:             ".txt",
		IsDir:           false,
		Size:            42,
		Mode:            0o640,
		ModTime:         time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC),
		MimeType:        "text/plain",
		IsHidden:        true,
		Symlink:         "target",
		NativeTags:      []NativeTag{{Name: "Work", Color: 2}},
		NativeTagsKnown: true,
		Extras: &EntryExtras{
			AddedTime:         added,
			CloudState:        CloudOnly,
			CloudStub:         "/tmp/.full.txt.icloud",
			CloudAppDir:       true,
			TrashManaged:      true,
			TrashOriginalPath: "/orig/full.txt",
			TrashDeletedAt:    deleted,
			TrashRestorable:   true,
			TrashBlockReason:  "cross-volume",
			TrashInfoPath:     "/tmp/full.txt.trashinfo",
		},
	}
	cases := []struct {
		name string
		in   Entry
	}{
		{"full", full},
		{"zero", Entry{}},
		{"trash-only", Entry{Name: "t", Extras: &EntryExtras{
			TrashManaged: true, TrashOriginalPath: "/orig/t", TrashDeletedAt: deleted, TrashRestorable: true,
			TrashBlockReason: "busy", TrashInfoPath: "/info",
		}}},
		{"cloud-only", Entry{Name: "c", Extras: &EntryExtras{
			CloudState: CloudDownloading, CloudStub: "/stub", CloudAppDir: true,
		}}},
		{"added-only", Entry{Name: "a", Extras: &EntryExtras{AddedTime: added}}},
		{"native-tags", Entry{Name: "n", NativeTags: []NativeTag{{Name: "Red", Color: 1}, {Name: "Blue", Color: 4}}, NativeTagsKnown: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			var out Entry
			if err := json.Unmarshal(data, &out); err != nil {
				t.Fatalf("unmarshal %s: %v", data, err)
			}
			again, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(again) != string(data) {
				t.Fatalf("round-trip JSON mismatch:\n got %s\nwant %s", again, data)
			}
			if !out.AddedTime().Equal(tc.in.AddedTime()) || out.CloudState() != tc.in.CloudState() ||
				out.CloudStub() != tc.in.CloudStub() || out.CloudAppDir() != tc.in.CloudAppDir() ||
				out.TrashManaged() != tc.in.TrashManaged() || out.TrashOriginalPath() != tc.in.TrashOriginalPath() ||
				!out.TrashDeletedAt().Equal(tc.in.TrashDeletedAt()) || out.TrashRestorable() != tc.in.TrashRestorable() ||
				out.TrashBlockReason() != tc.in.TrashBlockReason() || out.TrashInfoPath() != tc.in.TrashInfoPath() {
				t.Fatalf("round-trip extras mismatch: got %+v want %+v", out, tc.in)
			}
			if tc.name == "zero" && out.Extras != nil {
				t.Fatalf("zero JSON should decode to nil Extras, got %+v", out.Extras)
			}
		})
	}
}

func TestEntryJSONZeroAndLegacyOmission(t *testing.T) {
	data, err := json.Marshal(Entry{})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"addedTime", "cloudState", "cloudStub", "cloudAppDir", "trashManaged",
		"trashOriginalPath", "trashDeletedAt", "trashRestorable", "trashBlockReason", "trashInfoPath"} {
		if strings.Contains(string(data), "\""+key+"\"") {
			t.Fatalf("zero Entry JSON should omit %q: %s", key, data)
		}
	}
	if !strings.Contains(string(data), `"modTime":"0001-01-01T00:00:00Z"`) {
		t.Fatalf("zero Entry JSON changed modTime encoding: %s", data)
	}

	var fromLegacy Entry
	legacy := `{"hostId":"local","path":"/x","name":"x","ext":"","isDir":false,"size":0,"modTime":"2025-01-01T00:00:00Z","trashDeletedAt":"0001-01-01T00:00:00Z","mimeType":"","isHidden":false}`
	if err := json.Unmarshal([]byte(legacy), &fromLegacy); err != nil {
		t.Fatal(err)
	}
	if fromLegacy.Extras != nil {
		t.Fatalf("legacy zero trashDeletedAt should not allocate Extras: %+v", fromLegacy.Extras)
	}
}
