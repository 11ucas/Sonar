package space

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	// DefaultRetention is how long each staging item lives from its own added time.
	DefaultRetention = 7 * 24 * time.Hour
	// BurstGap groups items whose adjacent additions are no more than this apart.
	BurstGap = 5 * time.Minute
	// ActiveWindow is how long after the latest addition the HUD keeps showing.
	ActiveWindow = 5 * time.Minute
)

// Kind distinguishes source references from files owned by the staging area.
type Kind string

const (
	KindRef     Kind = "ref"
	KindManaged Kind = "managed"
)

// Item is one entry in the staging space.
type Item struct {
	ID        string
	HostID    provider.HostID
	Path      string
	Name      string
	IsDir     bool
	Kind      Kind
	AddedAt   time.Time
	ExpiresAt time.Time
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

// EventKind describes a staging-space change.
type EventKind string

const (
	EventAdded   EventKind = "added"
	EventRemoved EventKind = "removed"
	EventExpired EventKind = "expired"
	EventChanged EventKind = "changed"
)

// Event is delivered to subscribers after a committed change.
type Event struct {
	Kind    EventKind
	At      time.Time
	Added   int
	Removed int
	Expired int
}

// Service owns staging-space persistence, expiry and change notifications.
type Service struct {
	st          *store.Store
	artifactDir string
	retention   time.Duration
	mu          sync.Mutex
	nowFn       func() time.Time

	subMu sync.RWMutex
	subs  map[uint64]func(Event)
	next  uint64

	stopOnce sync.Once
	stopCh   chan struct{}
}

// New creates the staging-space service. artifactDir stores real files created in
// the staging space (archives).
func New(st *store.Store, artifactDir string) *Service {
	return &Service{
		st:          st,
		artifactDir: artifactDir,
		retention:   DefaultRetention,
		nowFn:       time.Now,
		subs:        map[uint64]func(Event){},
		stopCh:      make(chan struct{}),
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

// ArtifactDir returns the directory holding files owned by the staging space.
func (s *Service) ArtifactDir() string {
	if s == nil {
		return ""
	}
	return s.artifactDir
}

func (s *Service) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// Start launches periodic expiry cleanup until Close.
func (s *Service) Start() {
	if s == nil {
		return
	}
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case <-t.C:
				_, _ = s.CleanupExpired(context.Background())
			}
		}
	}()
}

// Close stops background cleanup.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() { close(s.stopCh) })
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
		ID:        rec.ID,
		HostID:    provider.HostID(rec.HostID),
		Path:      rec.Path,
		Name:      rec.Name,
		IsDir:     rec.IsDir,
		Kind:      Kind(rec.Kind),
		AddedAt:   time.Unix(0, rec.AddedAt),
		ExpiresAt: time.Unix(0, rec.ExpiresAt),
	}
}

func removeManagedFile(it Item) {
	if it.Kind == KindManaged && it.Path != "" {
		_ = os.Remove(it.Path)
	}
}

// AddRefs stages source references. Existing host+path references are kept as-is:
// their added time and expiry are not refreshed and duplicates are not counted.
func (s *Service) AddRefs(ctx context.Context, refs []Ref) (AddResult, error) {
	if s == nil || s.st == nil {
		return AddResult{}, nil
	}
	s.mu.Lock()
	expired, err := s.expireLocked(ctx, s.now())
	if err != nil {
		s.mu.Unlock()
		return AddResult{}, err
	}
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
			ID:        newItemID(),
			HostID:    ref.HostID,
			Path:      cleanPath,
			Name:      name,
			IsDir:     ref.IsDir,
			Kind:      KindRef,
			AddedAt:   now,
			ExpiresAt: now.Add(s.retention),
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
	if len(expired) > 0 {
		s.notify(Event{Kind: EventExpired, At: now, Expired: len(expired)})
	}
	if len(newly) > 0 {
		s.notify(Event{Kind: EventAdded, At: now, Added: len(newly)})
	}
	return res, nil
}

// AddManaged registers a staging-owned file (for example an archive).
func (s *Service) AddManaged(ctx context.Context, path, name string, isDir bool) (Item, bool, error) {
	if s == nil || s.st == nil {
		return Item{}, false, errors.New("space unavailable")
	}
	s.mu.Lock()
	now := s.now()
	it := Item{
		ID:        newItemID(),
		HostID:    provider.LocalHostID,
		Path:      path,
		Name:      name,
		IsDir:     isDir,
		Kind:      KindManaged,
		AddedAt:   now,
		ExpiresAt: now.Add(s.retention),
	}
	inserted, err := s.st.InsertSpaceItem(ctx, itemToRecord(it))
	s.mu.Unlock()
	if err != nil {
		return Item{}, false, err
	}
	if inserted {
		s.notify(Event{Kind: EventAdded, At: now, Added: 1})
	}
	return it, inserted, nil
}

func itemToRecord(it Item) store.SpaceRecord {
	return store.SpaceRecord{
		ID:        it.ID,
		HostID:    string(it.HostID),
		Path:      it.Path,
		Name:      it.Name,
		IsDir:     it.IsDir,
		Kind:      string(it.Kind),
		AddedAt:   it.AddedAt.UnixNano(),
		ExpiresAt: it.ExpiresAt.UnixNano(),
	}
}

// List expires overdue items and returns everything still staged, newest first.
func (s *Service) List(ctx context.Context) ([]Item, error) {
	if s == nil || s.st == nil {
		return nil, nil
	}
	if _, err := s.expire(ctx); err != nil {
		return nil, err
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

// ActiveBurst returns the newest group when it still counts as pending, plus
// all items in that group that remain staged.
func (s *Service) ActiveBurst(ctx context.Context) (Group, []Item, bool, error) {
	items, err := s.List(ctx)
	if err != nil {
		return Group{}, nil, false, err
	}
	g, ok := ActiveBurst(items, s.now(), BurstGap, ActiveWindow)
	if !ok {
		return Group{}, items, false, nil
	}
	// Only items still present (List already expired removed) count.
	return g, items, true, nil
}

// Remove drops staging items by id. References never touch their source;
// managed files are deleted from disk.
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
		it := recordToItem(rec)
		removeManagedFile(it)
		out = append(out, it)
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
		if it.HostID != hostID || it.Kind != KindRef {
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

// RemoveRefsByHostPaths removes exact reference matches, ignoring managed files.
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

func (s *Service) expire(ctx context.Context) ([]Item, error) {
	s.mu.Lock()
	now := s.now()
	out, err := s.expireLocked(ctx, now)
	s.mu.Unlock()
	if err == nil && len(out) > 0 {
		s.notify(Event{Kind: EventExpired, At: now, Expired: len(out)})
	}
	return out, err
}

// expireLocked removes overdue rows. The caller must hold s.mu and notify after unlocking.
func (s *Service) expireLocked(ctx context.Context, now time.Time) ([]Item, error) {
	recs, err := s.st.DeleteExpiredSpaceItems(ctx, now.UnixNano())
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(recs))
	for _, rec := range recs {
		it := recordToItem(rec)
		removeManagedFile(it)
		out = append(out, it)
	}
	return out, nil
}

// CleanupExpired removes all overdue items and returns how many were removed.
func (s *Service) CleanupExpired(ctx context.Context) (int, error) {
	if s == nil || s.st == nil {
		return 0, nil
	}
	items, err := s.expire(ctx)
	return len(items), err
}

// CleanupOrphans removes managed artifact files not referenced by any space row.
func (s *Service) CleanupOrphans(ctx context.Context) error {
	if s == nil || s.st == nil || s.artifactDir == "" {
		return nil
	}
	items, err := s.List(ctx)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, it := range items {
		if it.Kind == KindManaged {
			keep[filepath.Clean(it.Path)] = true
		}
	}
	_ = filepath.WalkDir(s.artifactDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".part") || strings.HasSuffix(d.Name(), ".tmp") {
			_ = os.Remove(p)
			return nil
		}
		if !keep[filepath.Clean(p)] {
			_ = os.Remove(p)
		}
		return nil
	})
	return nil
}
