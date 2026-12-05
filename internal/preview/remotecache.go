package preview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/11ucas/sonar/internal/provider"
)

// RemoteAutoCacheLimit is the max size (50 MB) automatically downloaded to local temp cache
// for random-access preview formats (Archive, Excel) on remote hosts without prompting.
const RemoteAutoCacheLimit int64 = 50 * 1024 * 1024

// RemoteHardCacheLimit caps single-file remote caching at 512 MB even after user confirmation.
const RemoteHardCacheLimit int64 = 512 * 1024 * 1024

const maxTotalCacheBytes int64 = 512 * 1024 * 1024

// ErrRemoteConfirmRequired signals that a remote file exceeds RemoteAutoCacheLimit and needs explicit user confirmation.
var ErrRemoteConfirmRequired = errors.New("remote file exceeds auto-cache limit")

// CacheProgress reports live download progress for a remote file being cached for preview.
type CacheProgress struct {
	State      string `json:"state"` // "idle" | "downloading" | "ready" | "error"
	BytesDone  int64  `json:"bytesDone"`
	BytesTotal int64  `json:"bytesTotal"`
	Error      string `json:"error,omitempty"`
}

type cachedFileEntry struct {
	key        string
	hostID     provider.HostID
	localPath  string
	size       int64
	bytesDone  int64
	bytesTotal int64
	state      string
	errMsg     string
	doneCh     chan struct{}
	lastAccess uint64
	dropped    bool
}

// RemoteCache downloads and caches remote files locally for random-access preview parsers
// (Excel, Archives) with progress tracking, deduplication, and LRU cleanup.
type RemoteCache struct {
	dir     string
	mu      sync.Mutex
	entries map[string]*cachedFileEntry
	clock   uint64
}

func NewRemoteCache(sessionTag string) (*RemoteCache, error) {
	if len(sessionTag) > 12 {
		sessionTag = sessionTag[:12]
	}
	dir := filepath.Join(os.TempDir(), "sonar-preview-cache-"+sessionTag)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &RemoteCache{
		dir:     dir,
		entries: make(map[string]*cachedFileEntry),
	}, nil
}

func (rc *RemoteCache) Close() error {
	if rc == nil || rc.dir == "" {
		return nil
	}
	return os.RemoveAll(rc.dir)
}

func cacheKey(hostID provider.HostID, remotePath string, modUnix int64, size int64) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d", hostID, remotePath, modUnix, size)))
	return hex.EncodeToString(h[:16])
}

// Progress returns current caching progress for a given target file.
func (rc *RemoteCache) Progress(at ActiveTarget) CacheProgress {
	if rc == nil || at.HostID == provider.LocalHostID {
		return CacheProgress{State: "ready", BytesDone: at.Entry.Size, BytesTotal: at.Entry.Size}
	}
	key := cacheKey(at.HostID, at.Path, at.Entry.ModTime.UnixNano(), at.Entry.Size)
	rc.mu.Lock()
	defer rc.mu.Unlock()
	ent, ok := rc.entries[key]
	if !ok {
		return CacheProgress{State: "idle", BytesTotal: at.Entry.Size}
	}
	return CacheProgress{
		State:      ent.state,
		BytesDone:  ent.bytesDone,
		BytesTotal: ent.bytesTotal,
		Error:      ent.errMsg,
	}
}

// EnsureLocal returns a local filesystem path for at.
// For local files it returns at.Path immediately.
// For remote files it downloads to the session temp cache if size <= RemoteAutoCacheLimit or confirm is true.
func (rc *RemoteCache) EnsureLocal(ctx context.Context, reg *provider.Registry, at ActiveTarget, confirm bool) (string, error) {
	if at.HostID == provider.LocalHostID {
		return at.Path, nil
	}
	if rc == nil {
		return "", errors.New("remote cache unavailable")
	}

	size := at.Entry.Size
	if size > RemoteHardCacheLimit {
		return "", fmt.Errorf("remote file too large for preview (%d MB > %d MB limit)", size/(1024*1024), RemoteHardCacheLimit/(1024*1024))
	}
	if size > RemoteAutoCacheLimit && !confirm {
		return "", ErrRemoteConfirmRequired
	}

	key := cacheKey(at.HostID, at.Path, at.Entry.ModTime.UnixNano(), size)
	rc.mu.Lock()
	rc.clock++
	if ent, ok := rc.entries[key]; ok {
		ent.lastAccess = rc.clock
		if ent.state == "ready" {
			if _, statErr := os.Stat(ent.localPath); statErr == nil {
				lp := ent.localPath
				rc.mu.Unlock()
				return lp, nil
			}
		} else if ent.state == "downloading" {
			ch := ent.doneCh
			rc.mu.Unlock()
			select {
			case <-ch:
				rc.mu.Lock()
				defer rc.mu.Unlock()
				if ent.state == "ready" {
					return ent.localPath, nil
				}
				return "", errors.New(ent.errMsg)
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
	}

	ext := sanitizeCacheExt(at.Entry.Name)
	localPath := filepath.Join(rc.dir, key+ext)
	ent := &cachedFileEntry{
		key:        key,
		hostID:     at.HostID,
		localPath:  localPath,
		bytesTotal: size,
		state:      "downloading",
		doneCh:     make(chan struct{}),
		lastAccess: rc.clock,
	}
	rc.entries[key] = ent
	rc.mu.Unlock()

	err := rc.downloadRemote(ctx, reg, at, ent)
	rc.mu.Lock()
	if ent.dropped {
		rc.mu.Unlock()
		_ = os.Remove(localPath)
		_ = os.Remove(localPath + ".part")
		close(ent.doneCh)
		if err != nil {
			return "", err
		}
		return "", errors.New("preview cache cleared")
	}
	if err != nil {
		ent.state = "error"
		ent.errMsg = err.Error()
		_ = os.Remove(localPath)
		delete(rc.entries, key)
	} else {
		ent.state = "ready"
		ent.size = ent.bytesDone
		rc.evictLocked(key)
	}
	close(ent.doneCh)
	rc.mu.Unlock()
	if err != nil {
		return "", err
	}
	return localPath, nil
}

func (rc *RemoteCache) downloadRemote(ctx context.Context, reg *provider.Registry, at ActiveTarget, ent *cachedFileEntry) error {
	p, ok := reg.Get(at.HostID)
	if !ok {
		return errors.New("provider unavailable")
	}
	reader, totalSize, err := p.OpenRead(ctx, at.Path, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer reader.Close()

	if totalSize > 0 {
		rc.mu.Lock()
		ent.bytesTotal = totalSize
		rc.mu.Unlock()
	}

	tmpPath := ent.localPath + ".part"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}

	buf := make([]byte, 64*1024)
	var written int64
	for {
		if ctx.Err() != nil {
			f.Close()
			_ = os.Remove(tmpPath)
			return ctx.Err()
		}
		n, rerr := reader.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > RemoteHardCacheLimit {
				f.Close()
				_ = os.Remove(tmpPath)
				return fmt.Errorf("remote file exceeded %d MB safety limit", RemoteHardCacheLimit/(1024*1024))
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				_ = os.Remove(tmpPath)
				return werr
			}
			rc.mu.Lock()
			ent.bytesDone = written
			rc.mu.Unlock()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(tmpPath)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, ent.localPath)
}

func (rc *RemoteCache) evictLocked(keepKey string) {
	var total int64
	for _, e := range rc.entries {
		if e.state == "ready" {
			total += e.size
		}
	}
	for total > maxTotalCacheBytes {
		var victim *cachedFileEntry
		for k, e := range rc.entries {
			if k == keepKey || e.state != "ready" {
				continue
			}
			if victim == nil || e.lastAccess < victim.lastAccess {
				victim = e
			}
		}
		if victim == nil {
			break
		}
		total -= victim.size
		_ = os.Remove(victim.localPath)
		delete(rc.entries, victim.key)
	}
}

func sanitizeCacheExt(name string) string {
	lower := strings.ToLower(name)
	for _, multi := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"} {
		if strings.HasSuffix(lower, multi) {
			return multi
		}
	}
	ext := filepath.Ext(lower)
	if len(ext) > 10 {
		return ""
	}
	for _, c := range ext {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.') {
			return ""
		}
	}
	return ext
}

// DropHosts removes cached downloads for the given hosts. An in-flight download
// for one of those hosts discards the file when it finishes.
func (rc *RemoteCache) DropHosts(hosts map[provider.HostID]struct{}) {
	if rc == nil || len(hosts) == 0 {
		return
	}
	rc.mu.Lock()
	defer rc.mu.Unlock()
	for key, ent := range rc.entries {
		if _, ok := hosts[ent.hostID]; !ok {
			continue
		}
		ent.dropped = true
		if ent.localPath != "" {
			_ = os.Remove(ent.localPath)
			_ = os.Remove(ent.localPath + ".part")
		}
		delete(rc.entries, key)
	}
}
