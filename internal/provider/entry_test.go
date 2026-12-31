package provider

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
	"unsafe"
)

func TestEntrySizeBudget(t *testing.T) {
	const maxEntrySize = 200
	if got := unsafe.Sizeof(Entry{}); got > maxEntrySize {
		t.Fatalf("unsafe.Sizeof(Entry{}) = %d, want <= %d", got, maxEntrySize)
	}
}

func TestEntryJSONRoundTripPreservesFlatWireSchema(t *testing.T) {
	added := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	deleted := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	entry := Entry{
		HostID:     LocalHostID,
		Path:       "/Users/alice/Documents/report.pdf",
		SourcePath: "/source/report.pdf",
		Name:       "report.pdf",
		Ext:        ".pdf",
		MimeType:   "application/pdf",
		Symlink:    "report-target.pdf",
		Size:       12345,
		ModTime:    time.Date(2026, 12, 31, 10, 11, 12, 345000000, time.UTC),
		NativeTags: []NativeTag{{Name: "Work", Color: 2}},
		Extras: &EntryExtras{
			AddedTime:         added,
			CloudState:        CloudDownloading,
			CloudStub:         "/stub/report.pdf.icloud",
			CloudAppDir:       true,
			TrashManaged:      true,
			TrashOriginalPath: "/original/report.pdf",
			TrashDeletedAt:    deleted,
			TrashRestorable:   true,
			TrashBlockReason:  "in use",
			TrashInfoPath:     "/trash/info/report.pdf.trashinfo",
		},
		Mode:            0o644,
		IsDir:           false,
		IsHidden:        true,
		NativeTagsKnown: true,
	}

	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	legacyWire := struct {
		HostID            HostID      `json:"hostId"`
		Path              string      `json:"path"`
		SourcePath        string      `json:"sourcePath,omitempty"`
		Name              string      `json:"name"`
		Ext               string      `json:"ext"`
		IsDir             bool        `json:"isDir"`
		Size              int64       `json:"size"`
		Mode              uint32      `json:"mode,omitempty"`
		ModTime           time.Time   `json:"modTime"`
		AddedTime         time.Time   `json:"addedTime,omitzero"`
		MimeType          string      `json:"mimeType"`
		IsHidden          bool        `json:"isHidden"`
		Symlink           string      `json:"symlink,omitempty"`
		NativeTags        []NativeTag `json:"nativeTags,omitempty"`
		NativeTagsKnown   bool        `json:"nativeTagsKnown,omitempty"`
		CloudState        CloudState  `json:"cloudState,omitempty"`
		CloudStub         string      `json:"cloudStub,omitempty"`
		CloudAppDir       bool        `json:"cloudAppDir,omitempty"`
		TrashManaged      bool        `json:"trashManaged,omitempty"`
		TrashOriginalPath string      `json:"trashOriginalPath,omitempty"`
		TrashDeletedAt    time.Time   `json:"trashDeletedAt,omitempty"`
		TrashRestorable   bool        `json:"trashRestorable,omitempty"`
		TrashBlockReason  string      `json:"trashBlockReason,omitempty"`
		TrashInfoPath     string      `json:"trashInfoPath,omitempty"`
	}{
		HostID:            entry.HostID,
		Path:              entry.Path,
		SourcePath:        entry.SourcePath,
		Name:              entry.Name,
		Ext:               entry.Ext,
		IsDir:             entry.IsDir,
		Size:              entry.Size,
		Mode:              entry.Mode,
		ModTime:           entry.ModTime,
		AddedTime:         added,
		MimeType:          entry.MimeType,
		IsHidden:          entry.IsHidden,
		Symlink:           entry.Symlink,
		NativeTags:        entry.NativeTags,
		NativeTagsKnown:   entry.NativeTagsKnown,
		CloudState:        CloudDownloading,
		CloudStub:         entry.Extras.CloudStub,
		CloudAppDir:       true,
		TrashManaged:      true,
		TrashOriginalPath: entry.Extras.TrashOriginalPath,
		TrashDeletedAt:    deleted,
		TrashRestorable:   true,
		TrashBlockReason:  entry.Extras.TrashBlockReason,
		TrashInfoPath:     entry.Extras.TrashInfoPath,
	}
	legacyData, err := json.Marshal(legacyWire)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(legacyData) {
		t.Fatalf("wire format changed:\n got: %s\nwant: %s", data, legacyData)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, nested := fields["extras"]; nested {
		t.Fatal("optional metadata must stay flat instead of using an extras object")
	}
	for _, key := range []string{
		"addedTime", "cloudState", "cloudStub", "cloudAppDir",
		"trashManaged", "trashOriginalPath", "trashDeletedAt",
		"trashRestorable", "trashBlockReason", "trashInfoPath",
	} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("marshaled Entry missing flat field %q: %s", key, data)
		}
	}

	var got Entry
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, entry) {
		t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, entry)
	}
	if got.Extras == nil {
		t.Fatal("round trip dropped optional metadata")
	}

	remarshaled, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var originalFields, remarshaledFields map[string]any
	if err := json.Unmarshal(data, &originalFields); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(remarshaled, &remarshaledFields); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(remarshaledFields, originalFields) {
		t.Fatalf("remarshaled JSON changed:\n got: %s\nwant: %s", remarshaled, data)
	}
}

func TestEntryJSONLegacyFlatPayload(t *testing.T) {
	const legacy = `{
		"hostId":"local",
		"path":"/tmp/legacy.pdf.icloud",
		"name":"legacy.pdf",
		"ext":".pdf",
		"isDir":false,
		"size":42,
		"mode":420,
		"modTime":"2026-12-31T10:11:12Z",
		"addedTime":"2026-12-29T08:00:00Z",
		"mimeType":"application/pdf",
		"isHidden":false,
		"symlink":"target.pdf",
		"nativeTags":[{"name":"Work","color":2}],
		"nativeTagsKnown":true,
		"cloudState":1,
		"cloudStub":"/tmp/legacy.pdf.icloud",
		"cloudAppDir":true,
		"trashManaged":true,
		"trashOriginalPath":"/original/legacy.pdf",
		"trashDeletedAt":"2026-12-30T09:00:00Z",
		"trashRestorable":true,
		"trashBlockReason":"policy",
		"trashInfoPath":"/trash/info/legacy.pdf.trashinfo"
	}`
	var got Entry
	if err := json.Unmarshal([]byte(legacy), &got); err != nil {
		t.Fatal(err)
	}
	if got.Extras == nil {
		t.Fatal("legacy flat optional fields did not populate Extras")
	}
	if !got.AddedTime().Equal(time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)) ||
		got.CloudState() != CloudOnly ||
		got.CloudStub() != "/tmp/legacy.pdf.icloud" ||
		!got.CloudAppDir() ||
		!got.TrashManaged() ||
		got.TrashOriginalPath() != "/original/legacy.pdf" ||
		!got.TrashDeletedAt().Equal(time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)) ||
		!got.TrashRestorable() ||
		got.TrashBlockReason() != "policy" ||
		got.TrashInfoPath() != "/trash/info/legacy.pdf.trashinfo" {
		t.Fatalf("legacy optional fields were not preserved: %#v", got)
	}
}

func TestEntryJSONLegacyZeroTrashDeletedAt(t *testing.T) {
	const legacy = `{
		"hostId":"local",
		"path":"/tmp/plain.txt",
		"name":"plain.txt",
		"ext":".txt",
		"isDir":false,
		"size":1,
		"modTime":"2026-12-31T10:11:12Z",
		"mimeType":"text/plain",
		"isHidden":false,
		"trashDeletedAt":"0001-01-01T00:00:00Z"
	}`
	var got Entry
	if err := json.Unmarshal([]byte(legacy), &got); err != nil {
		t.Fatal(err)
	}
	if got.Extras != nil {
		t.Fatalf("zero trashDeletedAt should not allocate Extras: %#v", got.Extras)
	}
	if !got.TrashDeletedAt().IsZero() {
		t.Fatalf("TrashDeletedAt() = %v, want zero", got.TrashDeletedAt())
	}

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["trashDeletedAt"]; ok {
		t.Fatalf("zero trashDeletedAt should be omitted: %s", data)
	}
}

func TestEntryJSONOmitsEmptyOptionalFields(t *testing.T) {
	plain := Entry{Path: "/plain.txt", Name: "plain.txt"}
	data, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"addedTime", "cloudState", "cloudStub", "cloudAppDir",
		"trashManaged", "trashOriginalPath", "trashDeletedAt",
		"trashRestorable", "trashBlockReason", "trashInfoPath",
	} {
		if _, ok := fields[key]; ok {
			t.Fatalf("plain Entry unexpectedly marshaled %q: %s", key, data)
		}
	}
	var decoded Entry
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Extras != nil {
		t.Fatalf("plain Entry allocated Extras during JSON round trip: %#v", decoded.Extras)
	}

	cloudOnly := Entry{Name: "cloud.bin", Extras: &EntryExtras{CloudState: CloudOnly}}
	data, err = json.Marshal(cloudOnly)
	if err != nil {
		t.Fatal(err)
	}
	fields = map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["cloudState"]) != "1" {
		t.Fatalf("cloudState = %s, want 1", fields["cloudState"])
	}
	for _, key := range []string{"addedTime", "trashDeletedAt", "trashManaged", "cloudStub"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("zero optional field %q was not omitted: %s", key, data)
		}
	}

	emptyExtras := Entry{Name: "empty", Extras: &EntryExtras{}}
	data, err = json.Marshal(emptyExtras)
	if err != nil {
		t.Fatal(err)
	}
	decoded = Entry{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Extras != nil {
		t.Fatalf("empty Extras should normalize to nil, got %#v", decoded.Extras)
	}
}

func TestEntryExtrasAccessorsAndSetters(t *testing.T) {
	added := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	deleted := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	var entry Entry
	if entry.Extras != nil ||
		!entry.AddedTime().IsZero() ||
		entry.CloudState() != CloudNone ||
		entry.CloudStub() != "" ||
		entry.CloudAppDir() ||
		entry.TrashManaged() ||
		entry.TrashOriginalPath() != "" ||
		!entry.TrashDeletedAt().IsZero() ||
		entry.TrashRestorable() ||
		entry.TrashBlockReason() != "" ||
		entry.TrashInfoPath() != "" {
		t.Fatalf("zero Entry accessors allocated or returned non-zero values: %#v", entry)
	}

	entry.SetAddedTime(time.Time{})
	entry.SetCloudState(CloudNone)
	entry.SetCloudStub("")
	entry.SetCloudAppDir(false)
	entry.SetTrashManaged(false)
	entry.SetTrashOriginalPath("")
	entry.SetTrashDeletedAt(time.Time{})
	entry.SetTrashRestorable(false)
	entry.SetTrashBlockReason("")
	entry.SetTrashInfoPath("")
	if entry.Extras != nil {
		t.Fatalf("setting zero optional values allocated Extras: %#v", entry.Extras)
	}

	entry.SetAddedTime(added)
	entry.SetCloudState(CloudOnly)
	entry.SetCloudStub("/stub/file.pdf.icloud")
	entry.SetCloudAppDir(true)
	entry.SetTrashManaged(true)
	entry.SetTrashOriginalPath("/original/file.pdf")
	entry.SetTrashDeletedAt(deleted)
	entry.SetTrashRestorable(true)
	entry.SetTrashBlockReason("policy")
	entry.SetTrashInfoPath("/trash/info/file.pdf.trashinfo")
	if entry.Extras == nil {
		t.Fatal("setting optional values did not allocate Extras")
	}
	if !entry.AddedTime().Equal(added) ||
		entry.CloudState() != CloudOnly ||
		entry.CloudStub() != "/stub/file.pdf.icloud" ||
		!entry.CloudAppDir() ||
		!entry.TrashManaged() ||
		entry.TrashOriginalPath() != "/original/file.pdf" ||
		!entry.TrashDeletedAt().Equal(deleted) ||
		!entry.TrashRestorable() ||
		entry.TrashBlockReason() != "policy" ||
		entry.TrashInfoPath() != "/trash/info/file.pdf.trashinfo" {
		t.Fatalf("accessors did not return set values: %#v", entry)
	}

	entry.SetCloudState(CloudNone)
	if entry.Extras == nil {
		t.Fatal("clearing one field should keep non-empty Extras")
	}
	entry.SetAddedTime(time.Time{})
	entry.SetCloudStub("")
	entry.SetCloudAppDir(false)
	entry.SetTrashManaged(false)
	entry.SetTrashOriginalPath("")
	entry.SetTrashDeletedAt(time.Time{})
	entry.SetTrashRestorable(false)
	entry.SetTrashBlockReason("")
	entry.SetTrashInfoPath("")
	if entry.Extras != nil {
		t.Fatalf("clearing all optional fields should release Extras: %#v", entry.Extras)
	}
}
