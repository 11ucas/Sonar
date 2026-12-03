package provider

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// HostID uniquely identifies a local or remote host.
type HostID string

const LocalHostID HostID = "local"

// ErrConflict is returned when writing a file whose modification time has changed externally.
var ErrConflict = errors.New("provider: file modified externally")

// Capabilities describes which operations a provider supports.
type Capabilities struct {
	Readable  bool
	Writable  bool
	Indexed   bool
	AISearch  bool
	Watchable bool
}

// Entry represents a file or directory on any host.
type Entry struct {
	HostID   HostID    `json:"hostId"`
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Ext      string    `json:"ext"`
	IsDir    bool      `json:"isDir"`
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"modTime"`
	MimeType string    `json:"mimeType"`
	IsHidden bool      `json:"isHidden"`
	Symlink  string    `json:"symlink,omitempty"`
	Category string    `json:"category,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
}

// ReadRange specifies a byte range for streaming file reads.
type ReadRange struct {
	Offset int64
	Length int64 // <= 0 reads to EOF
}

// FileProvider abstracts file operations across local, daemon, and SSH hosts.
type FileProvider interface {
	HostID() HostID
	DisplayName() string
	Capabilities() Capabilities

	ListDir(ctx context.Context, path string) ([]Entry, error)
	Stat(ctx context.Context, path string) (Entry, error)
	OpenRead(ctx context.Context, path string, r ReadRange) (io.ReadCloser, int64, error)
	WriteFile(ctx context.Context, path string, r io.Reader, expectedModTime time.Time) error

	Mkdir(ctx context.Context, path string) error
	Rename(ctx context.Context, oldPath, newPath string) error
	Copy(ctx context.Context, srcPath, dstPath string) error
	MoveToTrash(ctx context.Context, path string) (string, error)
	DeletePermanent(ctx context.Context, path string) error
}

// HostInfo describes a registered host for UI display.
type HostInfo struct {
	ID           HostID
	Name         string
	Kind         string // "local" | "daemon" | "ssh"
	Online       bool
	Capabilities Capabilities
}

// Registry manages all active FileProviders (local + future remote hosts).
type Registry struct {
	mu        sync.RWMutex
	providers map[HostID]FileProvider
	order     []HostID
}

func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[HostID]FileProvider),
	}
}

func (r *Registry) Register(p FileProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := p.HostID()
	if _, exists := r.providers[id]; !exists {
		r.order = append(r.order, id)
	}
	r.providers[id] = p
}

func (r *Registry) Get(id HostID) (FileProvider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

func (r *Registry) Local() FileProvider {
	p, _ := r.Get(LocalHostID)
	return p
}

func (r *Registry) Hosts() []HostInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]HostInfo, 0, len(r.order))
	for _, id := range r.order {
		p := r.providers[id]
		kind := "remote"
		if id == LocalHostID {
			kind = "local"
		}
		out = append(out, HostInfo{
			ID:           id,
			Name:         p.DisplayName(),
			Kind:         kind,
			Online:       true,
			Capabilities: p.Capabilities(),
		})
	}
	return out
}
