package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
)

// NativeTagChange is one tri-state tag edit: Add=true applies the tag,
// while Add=false removes every case-insensitive match.
type NativeTagChange struct {
	Tag provider.NativeTag
	Add bool
}

// NativeTagSnapshot is the on-disk state captured before a compound tag edit.
type NativeTagSnapshot struct {
	HostID provider.HostID
	Path   string
	Tags   []provider.NativeTag
}

type NativeTagApplyResult struct {
	Updated   int
	Unchanged int
	Label     string
	IndexErr  error
}

// NativeTagApplyError reports the path where a compound edit failed and whether
// already-written paths were successfully rolled back.
type NativeTagApplyError struct {
	Path       string
	Err        error
	RolledBack bool
	Rollback   error
}

func (e *NativeTagApplyError) Error() string {
	msg := fmt.Sprintf("native tag update failed for %s: %v", e.Path, e.Err)
	if e.Rollback != nil {
		msg += "; rollback incomplete: " + e.Rollback.Error()
	} else if e.RolledBack {
		msg += "; changes were rolled back"
	}
	return msg
}

func (e *NativeTagApplyError) Unwrap() error { return e.Err }

func (e *Engine) nativeTagProvider(hostID provider.HostID) (provider.NativeTagProvider, bool) {
	p, ok := e.Registry.Get(hostID)
	if !ok || !p.Capabilities().NativeTags {
		return nil, false
	}
	tags, ok := p.(provider.NativeTagProvider)
	return tags, ok
}

// NativeTagsSupported reports host-level Finder tag capability, not index availability.
func (e *Engine) NativeTagsSupported(hostID provider.HostID) bool {
	_, ok := e.nativeTagProvider(hostID)
	return ok
}

// NativeTagIndexSupported reports whether this host can power the host-scoped
// Finder-style Tags sidebar. SSH-only Macs support direct read/write but have no index.
func (e *Engine) NativeTagIndexSupported(hostID provider.HostID) bool {
	p, ok := e.Registry.Get(hostID)
	return ok && (p.Kind() == "local" || p.Kind() == "daemon") && p.Capabilities().NativeTags && e.NativeTagsSupported(hostID)
}

// RefreshHostCapabilities negotiates optional daemon features such as native tags,
// remote OS, and remote sidebar favorites, persisting changes to the host cache.
func (e *Engine) RefreshHostCapabilities(ctx context.Context, hostID provider.HostID) error {
	p, ok := e.Registry.Get(hostID)
	if !ok {
		return nil
	}
	if dp, ok := p.(*remote.DaemonProvider); ok {
		before := dp.Config()
		if _, err := dp.Ping(ctx); err != nil {
			return err
		}
		after := dp.Config()
		if !daemonMetadataEqual(before, after) {
			_ = e.persistDaemonMetadata(ctx, hostID, after)
			e.notifyHostChange(HostChangeUpdated, hostID)
		}
		return nil
	}
	return nil
}

func (e *Engine) NativeTagSummaries(ctx context.Context, hostID provider.HostID) ([]store.NativeTagSummary, error) {
	if !e.NativeTagIndexSupported(hostID) {
		return nil, nil
	}
	return e.Store.ListNativeTagsForHost(ctx, string(hostID))
}

// NativeTagColor returns the host's most common color for a tag key.
func (e *Engine) NativeTagColor(ctx context.Context, hostID provider.HostID, tagName string) (uint8, bool) {
	color, ok, err := e.Store.NativeTagColorForHost(ctx, string(hostID), nativetag.Key(tagName))
	if err != nil {
		return 0, false
	}
	return color, ok
}

func (e *Engine) ReadNativeTags(ctx context.Context, hostID provider.HostID, path string) ([]provider.NativeTag, error) {
	tp, ok := e.nativeTagProvider(hostID)
	if !ok {
		return nil, provider.ErrNativeTagsUnsupported
	}
	return tp.ReadNativeTags(ctx, path)
}

// WriteNativeTags writes the filesystem source of truth and refreshes the cached index.
func (e *Engine) WriteNativeTags(ctx context.Context, hostID provider.HostID, path string, tags []provider.NativeTag) error {
	tp, ok := e.nativeTagProvider(hostID)
	if !ok {
		return provider.ErrNativeTagsUnsupported
	}
	if err := nativetag.Validate(tags); err != nil {
		return err
	}
	if err := tp.WriteNativeTags(ctx, path, tags); err != nil {
		return err
	}
	return e.syncNativeTagIndex(ctx, NativeTagSnapshot{HostID: hostID, Path: path, Tags: tags})
}

// ApplyNativeTags re-reads every selected path, merges all tri-state changes into
// the latest on-disk tags, writes them, and records one compound undo action.
func (e *Engine) ApplyNativeTags(ctx context.Context, hostID provider.HostID, paths []string, changes []NativeTagChange) (NativeTagApplyResult, error) {
	var result NativeTagApplyResult
	tp, ok := e.nativeTagProvider(hostID)
	if !ok {
		return result, provider.ErrNativeTagsUnsupported
	}
	if len(changes) == 0 || len(paths) == 0 {
		return result, nil
	}
	normalized, err := normalizeNativeTagChanges(changes)
	if err != nil {
		return result, err
	}

	uniquePaths := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		uniquePaths = append(uniquePaths, path)
	}
	if len(uniquePaths) == 0 {
		return result, nil
	}

	snapshots := make([]NativeTagSnapshot, 0, len(uniquePaths))
	nextTags := make([][]provider.NativeTag, 0, len(uniquePaths))
	changed := make([]bool, 0, len(uniquePaths))
	for _, path := range uniquePaths {
		current, err := tp.ReadNativeTags(ctx, path)
		if err != nil {
			return result, &NativeTagApplyError{Path: path, Err: fmt.Errorf("read latest tags: %w", err)}
		}
		merged := MergeNativeTagChanges(current, normalized)
		if err := nativetag.Validate(merged); err != nil {
			return result, &NativeTagApplyError{Path: path, Err: err}
		}
		snapshots = append(snapshots, NativeTagSnapshot{
			HostID: hostID,
			Path:   path,
			Tags:   append([]provider.NativeTag(nil), current...),
		})
		nextTags = append(nextTags, merged)
		changed = append(changed, !nativeTagsEqual(current, merged))
	}

	written := make([]int, 0, len(uniquePaths))
	for i, path := range uniquePaths {
		if !changed[i] {
			result.Unchanged++
			continue
		}
		if err := tp.WriteNativeTags(ctx, path, nextTags[i]); err != nil {
			rollbackErr := rollbackNativeTagSnapshots(ctx, tp, written, snapshots)
			return result, &NativeTagApplyError{
				Path:       path,
				Err:        err,
				RolledBack: len(written) > 0 && rollbackErr == nil,
				Rollback:   rollbackErr,
			}
		}
		written = append(written, i)
		result.Updated++
	}

	if result.Updated == 0 {
		return result, nil
	}
	result.Label = fmt.Sprintf("Apply Finder tags to %d item(s)", result.Updated)
	for _, i := range written {
		if err := e.syncNativeTagIndex(ctx, NativeTagSnapshot{HostID: hostID, Path: uniquePaths[i], Tags: nextTags[i]}); err != nil && result.IndexErr == nil {
			result.IndexErr = err
		}
	}
	e.FileOps.PushUndoAction(hostID, result.Label, func(undoCtx context.Context) error {
		return e.restoreNativeTagSnapshots(undoCtx, tp, snapshots)
	})
	return result, nil
}

func normalizeNativeTagChanges(changes []NativeTagChange) ([]NativeTagChange, error) {
	out := make([]NativeTagChange, 0, len(changes))
	index := make(map[string]int, len(changes))
	for _, change := range changes {
		change.Tag.Name = strings.TrimSpace(change.Tag.Name)
		if change.Tag.Name == "" {
			return nil, errors.New("tag name is empty")
		}
		key := nativetag.Key(change.Tag.Name)
		if idx, ok := index[key]; ok {
			out[idx] = change
			continue
		}
		index[key] = len(out)
		out = append(out, change)
	}
	for _, change := range out {
		if err := nativetag.Validate([]provider.NativeTag{change.Tag}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// MergeNativeTagChanges applies case-insensitive additions/removals while
// preserving the order and colors of untouched Finder tags.
func MergeNativeTagChanges(current []provider.NativeTag, changes []NativeTagChange) []provider.NativeTag {
	out := append([]provider.NativeTag(nil), current...)
	for _, change := range changes {
		key := nativetag.Key(change.Tag.Name)
		idx := -1
		for i := range out {
			if nativetag.Key(out[i].Name) == key {
				idx = i
				break
			}
		}
		if !change.Add {
			if idx >= 0 {
				out = append(out[:idx], out[idx+1:]...)
			}
			continue
		}
		tag := provider.NativeTag{Name: strings.TrimSpace(change.Tag.Name), Color: change.Tag.Color}
		if idx >= 0 {
			out[idx] = tag
			continue
		}
		out = append(out, tag)
	}
	return out
}

func nativeTagsEqual(a, b []provider.NativeTag) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func rollbackNativeTagSnapshots(ctx context.Context, tp provider.NativeTagProvider, written []int, snapshots []NativeTagSnapshot) error {
	var firstErr error
	for i := len(written) - 1; i >= 0; i-- {
		snap := snapshots[written[i]]
		if err := tp.WriteNativeTags(ctx, snap.Path, snap.Tags); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", snap.Path, err)
		}
	}
	return firstErr
}

func (e *Engine) restoreNativeTagSnapshots(ctx context.Context, tp provider.NativeTagProvider, snapshots []NativeTagSnapshot) error {
	var restoreErr error
	for _, snap := range snapshots {
		if err := tp.WriteNativeTags(ctx, snap.Path, snap.Tags); err != nil && restoreErr == nil {
			restoreErr = fmt.Errorf("%s: %w", snap.Path, err)
		}
		if err := e.syncNativeTagIndex(ctx, snap); err != nil && restoreErr == nil {
			restoreErr = err
		}
	}
	return restoreErr
}

func (e *Engine) syncNativeTagIndex(ctx context.Context, snap NativeTagSnapshot) error {
	p, ok := e.Registry.Get(snap.HostID)
	if !ok {
		return provider.ErrNativeTagsUnsupported
	}
	entry, err := p.Stat(ctx, snap.Path)
	if err != nil {
		return err
	}
	entry.NativeTags, entry.NativeTagsKnown = snap.Tags, true
	_, err = e.SyncNativeTagsForEntries(ctx, snap.HostID, []provider.Entry{entry})
	return err
}

// SyncNativeTagsForEntries refreshes the cached tag index from directory results.
func (e *Engine) SyncNativeTagsForEntries(ctx context.Context, hostID provider.HostID, entries []provider.Entry) (int, error) {
	records := make([]store.FileRecord, 0, len(entries))
	for _, entry := range entries {
		if !entry.NativeTagsKnown {
			continue
		}
		records = append(records, store.FileRecord{
			HostID:          string(hostID),
			Path:            entry.Path,
			Name:            entry.Name,
			IsDir:           entry.IsDir,
			Size:            entry.Size,
			NativeTags:      entry.NativeTags,
			NativeTagsKnown: true,
		})
	}
	synced, err := e.Store.SyncNativeTags(ctx, string(hostID), records)
	if err != nil {
		return 0, err
	}
	return len(synced), nil
}
