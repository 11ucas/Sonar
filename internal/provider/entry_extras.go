package provider

import (
	"encoding/json"
	"errors"
	"time"
)

// EntryExtras holds optional metadata that most directory entries do not need.
// Keep Entry.Extras nil unless at least one optional field is populated.
type EntryExtras struct {
	AddedTime         time.Time  `json:"addedTime,omitzero"` // Time this entry was added to its parent directory.
	TrashDeletedAt    time.Time  `json:"trashDeletedAt,omitzero"`
	CloudStub         string     `json:"cloudStub,omitempty"` // On-disk path for legacy .name.icloud stub files.
	TrashOriginalPath string     `json:"trashOriginalPath,omitempty"`
	TrashBlockReason  string     `json:"trashBlockReason,omitempty"`
	TrashInfoPath     string     `json:"trashInfoPath,omitempty"`
	CloudState        CloudState `json:"cloudState,omitempty"`
	CloudAppDir       bool       `json:"cloudAppDir,omitempty"` // True for top-level aggregated iCloud App container folders.
	TrashManaged      bool       `json:"trashManaged,omitempty"`
	TrashRestorable   bool       `json:"trashRestorable,omitempty"`
}

// IsZero reports whether x is nil or all optional fields are zero.
func (x *EntryExtras) IsZero() bool {
	return x == nil ||
		(x.AddedTime.IsZero() &&
			x.TrashDeletedAt.IsZero() &&
			x.CloudStub == "" &&
			x.TrashOriginalPath == "" &&
			x.TrashBlockReason == "" &&
			x.TrashInfoPath == "" &&
			x.CloudState == CloudNone &&
			!x.CloudAppDir &&
			!x.TrashManaged &&
			!x.TrashRestorable)
}

// EnsureExtras returns the entry's optional metadata, allocating it on first use.
func (e *Entry) EnsureExtras() *EntryExtras {
	if e.Extras == nil {
		e.Extras = &EntryExtras{}
	}
	return e.Extras
}

func (e *Entry) clearExtrasIfZero() {
	if e.Extras.IsZero() {
		e.Extras = nil
	}
}

// AddedTime returns the time this entry was added to its parent directory.
func (e Entry) AddedTime() time.Time {
	if e.Extras == nil {
		return time.Time{}
	}
	return e.Extras.AddedTime
}

// CloudState returns the local iCloud materialization state.
func (e Entry) CloudState() CloudState {
	if e.Extras == nil {
		return CloudNone
	}
	return e.Extras.CloudState
}

// CloudStub returns the on-disk path for a legacy .name.icloud stub file.
func (e Entry) CloudStub() string {
	if e.Extras == nil {
		return ""
	}
	return e.Extras.CloudStub
}

// CloudAppDir reports whether this is an aggregated iCloud App container folder.
func (e Entry) CloudAppDir() bool {
	return e.Extras != nil && e.Extras.CloudAppDir
}

// TrashManaged reports whether this entry comes from a managed local trash.
func (e Entry) TrashManaged() bool {
	return e.Extras != nil && e.Extras.TrashManaged
}

// TrashOriginalPath returns the original path recorded for a trashed entry.
func (e Entry) TrashOriginalPath() string {
	if e.Extras == nil {
		return ""
	}
	return e.Extras.TrashOriginalPath
}

// TrashDeletedAt returns the recorded deletion time of a trashed entry.
func (e Entry) TrashDeletedAt() time.Time {
	if e.Extras == nil {
		return time.Time{}
	}
	return e.Extras.TrashDeletedAt
}

// TrashRestorable reports whether a trashed entry can be restored.
func (e Entry) TrashRestorable() bool {
	return e.Extras != nil && e.Extras.TrashRestorable
}

// TrashBlockReason returns the reason a trashed entry cannot be restored.
func (e Entry) TrashBlockReason() string {
	if e.Extras == nil {
		return ""
	}
	return e.Extras.TrashBlockReason
}

// TrashInfoPath returns the platform trash metadata path for a trashed entry.
func (e Entry) TrashInfoPath() string {
	if e.Extras == nil {
		return ""
	}
	return e.Extras.TrashInfoPath
}

// SetAddedTime sets the entry's added time, clearing Extras when it becomes empty.
func (e *Entry) SetAddedTime(v time.Time) {
	if v.IsZero() {
		if e.Extras != nil {
			e.Extras.AddedTime = time.Time{}
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().AddedTime = v
}

// SetCloudState sets the entry's iCloud materialization state.
func (e *Entry) SetCloudState(v CloudState) {
	if v == CloudNone {
		if e.Extras != nil {
			e.Extras.CloudState = CloudNone
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().CloudState = v
}

// SetCloudStub sets the legacy iCloud stub path.
func (e *Entry) SetCloudStub(v string) {
	if v == "" {
		if e.Extras != nil {
			e.Extras.CloudStub = ""
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().CloudStub = v
}

// SetCloudAppDir marks the entry as an aggregated iCloud App container folder.
func (e *Entry) SetCloudAppDir(v bool) {
	if !v {
		if e.Extras != nil {
			e.Extras.CloudAppDir = false
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().CloudAppDir = true
}

// SetTrashManaged marks the entry as coming from a managed local trash.
func (e *Entry) SetTrashManaged(v bool) {
	if !v {
		if e.Extras != nil {
			e.Extras.TrashManaged = false
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashManaged = true
}

// SetTrashOriginalPath sets the original path recorded for a trashed entry.
func (e *Entry) SetTrashOriginalPath(v string) {
	if v == "" {
		if e.Extras != nil {
			e.Extras.TrashOriginalPath = ""
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashOriginalPath = v
}

// SetTrashDeletedAt sets the recorded deletion time of a trashed entry.
func (e *Entry) SetTrashDeletedAt(v time.Time) {
	if v.IsZero() {
		if e.Extras != nil {
			e.Extras.TrashDeletedAt = time.Time{}
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashDeletedAt = v
}

// SetTrashRestorable sets whether a trashed entry can be restored.
func (e *Entry) SetTrashRestorable(v bool) {
	if !v {
		if e.Extras != nil {
			e.Extras.TrashRestorable = false
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashRestorable = true
}

// SetTrashBlockReason sets the reason a trashed entry cannot be restored.
func (e *Entry) SetTrashBlockReason(v string) {
	if v == "" {
		if e.Extras != nil {
			e.Extras.TrashBlockReason = ""
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashBlockReason = v
}

// SetTrashInfoPath sets the platform trash metadata path for a trashed entry.
func (e *Entry) SetTrashInfoPath(v string) {
	if v == "" {
		if e.Extras != nil {
			e.Extras.TrashInfoPath = ""
			e.clearExtrasIfZero()
		}
		return
	}
	e.EnsureExtras().TrashInfoPath = v
}

type entryJSON struct {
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
	TrashDeletedAt    time.Time   `json:"trashDeletedAt,omitzero"`
	TrashRestorable   bool        `json:"trashRestorable,omitempty"`
	TrashBlockReason  string      `json:"trashBlockReason,omitempty"`
	TrashInfoPath     string      `json:"trashInfoPath,omitempty"`
}

func entryJSONFromEntry(e Entry) entryJSON {
	w := entryJSON{
		HostID:          e.HostID,
		Path:            e.Path,
		SourcePath:      e.SourcePath,
		Name:            e.Name,
		Ext:             e.Ext,
		IsDir:           e.IsDir,
		Size:            e.Size,
		Mode:            e.Mode,
		ModTime:         e.ModTime,
		MimeType:        e.MimeType,
		IsHidden:        e.IsHidden,
		Symlink:         e.Symlink,
		NativeTags:      e.NativeTags,
		NativeTagsKnown: e.NativeTagsKnown,
	}
	if x := e.Extras; x != nil {
		w.AddedTime = x.AddedTime
		w.CloudState = x.CloudState
		w.CloudStub = x.CloudStub
		w.CloudAppDir = x.CloudAppDir
		w.TrashManaged = x.TrashManaged
		w.TrashOriginalPath = x.TrashOriginalPath
		w.TrashRestorable = x.TrashRestorable
		w.TrashBlockReason = x.TrashBlockReason
		w.TrashInfoPath = x.TrashInfoPath
		w.TrashDeletedAt = x.TrashDeletedAt
	}
	return w
}

func (w entryJSON) entry() Entry {
	e := Entry{
		HostID:          w.HostID,
		Path:            w.Path,
		SourcePath:      w.SourcePath,
		Name:            w.Name,
		Ext:             w.Ext,
		MimeType:        w.MimeType,
		Symlink:         w.Symlink,
		Size:            w.Size,
		ModTime:         w.ModTime,
		NativeTags:      w.NativeTags,
		Mode:            w.Mode,
		IsDir:           w.IsDir,
		IsHidden:        w.IsHidden,
		NativeTagsKnown: w.NativeTagsKnown,
	}
	extras := EntryExtras{
		AddedTime:         w.AddedTime,
		CloudState:        w.CloudState,
		CloudStub:         w.CloudStub,
		CloudAppDir:       w.CloudAppDir,
		TrashManaged:      w.TrashManaged,
		TrashOriginalPath: w.TrashOriginalPath,
		TrashRestorable:   w.TrashRestorable,
		TrashBlockReason:  w.TrashBlockReason,
		TrashInfoPath:     w.TrashInfoPath,
		TrashDeletedAt:    w.TrashDeletedAt,
	}
	if !extras.IsZero() {
		e.Extras = &extras
	}
	return e
}

// MarshalJSON preserves the flat wire schema used by remote daemons, stores,
// and CLI consumers while omitting empty optional fields.
func (e Entry) MarshalJSON() ([]byte, error) {
	return json.Marshal(entryJSONFromEntry(e))
}

// UnmarshalJSON accepts the flat wire schema produced by older and newer
// versions, including zero-valued or absent optional fields.
func (e *Entry) UnmarshalJSON(data []byte) error {
	if e == nil {
		return errors.New("provider: cannot unmarshal Entry into nil pointer")
	}
	w := entryJSONFromEntry(*e)
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*e = w.entry()
	return nil
}
