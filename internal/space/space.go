package space

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// Item is one reference in the staging area. Staging never owns or moves the
// referenced file; it only remembers where the file lives until the user moves
// it out of the staging area or puts it back.
type Item struct {
	ID      string
	HostID  provider.HostID
	Path    string
	Name    string
	IsDir   bool
	AddedAt time.Time
}

// Entry converts the item into a provider entry for file operations.
func (it Item) Entry() provider.Entry {
	return provider.Entry{
		HostID: it.HostID,
		Path:   it.Path,
		Name:   it.Name,
		IsDir:  it.IsDir,
	}
}

// Ref is a source file or directory reference to add.
type Ref struct {
	HostID provider.HostID
	Path   string
	Name   string
	IsDir  bool
}

// AddResult reports which references were newly staged.
type AddResult struct {
	Added   []Item
	Skipped int
}

// EventKind describes a staging-area change.
type EventKind string

const (
	EventAdded   EventKind = "added"
	EventRemoved EventKind = "removed"
	EventChanged EventKind = "changed"
)

// Event is delivered to subscribers after a committed change.
type Event struct {
	Kind    EventKind
	At      time.Time
	Added   int
	Removed int
}

// Service owns staging-area persistence and change notifications.
type Service struct {
	st    *store.Store
	mu    sync.Mutex
	nowFn func() time.Time

	subMu sync.RWMutex
	subs  map[uint64]func(Event)
	next  uint64
}

// New creates the staging-area service.
func New(st *store.Store) *Service {
	return &Service{
		st:    st,
		nowFn: time.Now,
		subs:  map[uint64]func(Event){},
	}
}

// SetClock overrides the clock (tests).
func (s *Service) SetClock(fn func() time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.nowFn = fn
	s.mu.Unlock()
}

func (s *Service) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// Subscribe registers a change listener and returns an unsubscribe function.
func (s *Service) Subscribe(fn func(Event)) func() {
	if s == nil || fn == nil {
		return func() {}
	}
	s.subMu.Lock()
	id := s.next
	s.next++
	s.subs[id] = fn
	s.subMu.Unlock()
	return func() {
		s.subMu.Lock()
		delete(s.subs, id)
		s.subMu.Unlock()
	}
}

func (s *Service) notify(ev Event) {
	if s == nil {
		return
	}
	s.subMu.RLock()
	cbs := make([]func(Event), 0, len(s.subs))
	for _, fn := range s.subs {
		cbs = append(cbs, fn)
	}
	s.subMu.RUnlock()
	for _, fn := range cbs {
		fn(ev)
	}
}

func newItemID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
}

func recordToItem(rec store.SpaceRecord) Item {
	return Item{
		ID:      rec.ID,
		HostID:  provider.HostID(rec.HostID),
		Path:    rec.Path,
		Name:    rec.Name,
		IsDir:   rec.IsDir,
		AddedAt: time.Unix(0, rec.AddedAt),
	}
}

func itemToRecord(it Item) store.SpaceRecord {
	return store.SpaceRecord{
		ID:      it.ID,
		HostID:  string(it.HostID),
		Path:    it.Path,
		Name:    it.Name,
		IsDir:   it.IsDir,
		AddedAt: it.AddedAt.UnixNano(),
	}
}

// AddRefs stages source references. Existing host+path references are kept
// as-is; duplicates are not counted.
func (s *Service) AddRefs(ctx context.Context, refs []Ref) (AddResult, error) {
	if s == nil || s.st == nil {
		return AddResult{}, nil
	}
	s.mu.Lock()
	now := s.now()
	var res AddResult
	var newly []Item
	for _, ref := range refs {
		cleanPath := strings.TrimSpace(ref.Path)
		name := strings.TrimSpace(ref.Name)
		if ref.HostID == "" || cleanPath == "" || name == "" {
			continue
		}
		it := Item{
			ID:      newItemID(),
			HostID:  ref.HostID,
			Path:    cleanPath,
			Name:    name,
			IsDir:   ref.IsDir,
			AddedAt: now,
		}
		inserted, err := s.st.InsertSpaceItem(ctx, itemToRecord(it))
		if err != nil {
			s.mu.Unlock()
			return res, err
		}
		if inserted {
			newly = append(newly, it)
		} else {
			res.Skipped++
		}
	}
	res.Added = newly
	s.mu.Unlock()
	if len(newly) > 0 {
		s.notify(Event{Kind: EventAdded, At: now, Added: len(newly)})
	}
	return res, nil
}

// List returns everything currently staged, newest first.
func (s *Service) List(ctx context.Context) ([]Item, error) {
	if s == nil || s.st == nil {
		return nil, nil
	}
	recs, err := s.st.ListSpaceItems(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(recs))
	for _, rec := range recs {
		items = append(items, recordToItem(rec))
	}
	sortItems(items)
	return items, nil
}

func sortItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].AddedAt.Equal(items[j].AddedAt) {
			return items[i].AddedAt.After(items[j].AddedAt)
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
}

// Remove drops staging references by id. It never touches source files.
func (s *Service) Remove(ctx context.Context, ids []string) ([]Item, error) {
	if s == nil || s.st == nil || len(ids) == 0 {
		return nil, nil
	}
	s.mu.Lock()
	recs, err := s.st.DeleteSpaceItems(ctx, ids)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(recs))
	for _, rec := range recs {
		out = append(out, recordToItem(rec))
	}
	if len(out) > 0 {
		s.notify(Event{Kind: EventRemoved, At: s.now(), Removed: len(out)})
	}
	return out, nil
}

// RemoveMatching removes reference items on hostID matching paths. When
// includeUnderDirs is true, references under a selected directory are removed too.
func (s *Service) RemoveMatching(ctx context.Context, hostID provider.HostID, paths []string, includeUnderDirs bool) ([]Item, error) {
	if s == nil || s.st == nil || hostID == "" || len(paths) == 0 {
		return nil, nil
	}
	items, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(paths))
	for _, p := range paths {
		want[p] = true
	}
	var ids []string
	for _, it := range items {
		if it.HostID != hostID {
			continue
		}
		if want[it.Path] {
			ids = append(ids, it.ID)
			continue
		}
		if includeUnderDirs {
			for _, p := range paths {
				if strings.HasPrefix(it.Path, strings.TrimRight(p, "/\\")+"/") || strings.HasPrefix(it.Path, strings.TrimRight(p, "/\\")+`\`) {
					ids = append(ids, it.ID)
					break
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return s.Remove(ctx, ids)
}

// RemoveRefsByHostPaths removes exact reference matches.
func (s *Service) RemoveRefsByHostPaths(ctx context.Context, hostID provider.HostID, paths []string) ([]Item, error) {
	return s.RemoveMatching(ctx, hostID, paths, false)
}

// RemapRefs updates reference paths after a move or rename.
func (s *Service) RemapRefs(ctx context.Context, hostID provider.HostID, oldPath, newPath, newName string, isDir bool) error {
	if s == nil || s.st == nil {
		return nil
	}
	s.mu.Lock()
	err := s.st.RemapSpaceRefs(ctx, string(hostID), oldPath, newPath, newName, isDir)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.notify(Event{Kind: EventChanged, At: s.now()})
	return nil
}
