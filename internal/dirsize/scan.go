package dirsize

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/icloud"
)

const (
	DefaultMaxEntries   = 50_000
	DefaultMaxDuration  = 500 * time.Millisecond
	DefaultWorkers      = 2
	DefaultCacheTTL     = 60 * time.Second
	DefaultRetryBackoff = 2 * time.Minute
)

var (
	ErrUnsafePath  = errors.New("dirsize: unsafe path")
	ErrOverBudget  = errors.New("dirsize: size budget exceeded")
	ErrIncomplete  = errors.New("dirsize: incomplete directory scan")
	ErrScanStopped = errors.New("dirsize: scan stopped")
)

// Budget limits the work performed for a single directory request.
type Budget struct {
	MaxEntries  int
	MaxDuration time.Duration
}

func (b Budget) normalized() Budget {
	if b.MaxEntries <= 0 {
		b.MaxEntries = DefaultMaxEntries
	}
	if b.MaxDuration <= 0 {
		b.MaxDuration = DefaultMaxDuration
	}
	return b
}

// Result is a recursive directory size calculation. Sizes contains only
// complete subtree totals and is used by the manager's shared cache.
type Result struct {
	Bytes    int64
	Complete bool
	Sizes    map[string]int64
	Err      error
}

// Scan computes the recursive size of a local directory without following
// symlinks or crossing filesystem device boundaries. Any unreadable subtree,
// budget breach, unsafe path, or cancellation makes the result incomplete.
func Scan(ctx context.Context, root string, budget Budget) Result {
	root = filepath.Clean(root)
	budget = budget.normalized()
	if !filepath.IsAbs(root) || !safeLocalRoot(root) {
		return Result{Err: ErrUnsafePath}
	}

	deadline := time.Now().Add(budget.MaxDuration)
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		if err == nil {
			err = ErrUnsafePath
		}
		return Result{Err: err}
	}

	state := &scanState{
		ctx:        ctx,
		deadline:   deadline,
		maxEntries: budget.MaxEntries,
		root:       root,
		seenLinks:  make(map[fileID]struct{}),
		sizes:      make(map[string]int64),
	}
	if id, ok := deviceOf(info); ok {
		state.rootDevice = id
		state.hasRootDevice = true
	}

	bytes, complete := state.walkDir(root)
	if !complete {
		state.sizes = nil
	}
	if state.hardlinksSeen && state.sizes != nil {
		for path := range state.sizes {
			if path != root {
				delete(state.sizes, path)
			}
		}
	}
	result := Result{Bytes: bytes, Complete: complete, Sizes: state.sizes}
	if !complete {
		switch {
		case state.err != nil:
			result.Err = state.err
		case errors.Is(ctx.Err(), context.Canceled), errors.Is(ctx.Err(), context.DeadlineExceeded):
			result.Err = ctx.Err()
		default:
			result.Err = ErrIncomplete
		}
	}
	return result
}

type scanState struct {
	ctx           context.Context
	deadline      time.Time
	maxEntries    int
	root          string
	rootDevice    uint64
	hasRootDevice bool
	entries       int
	seenLinks     map[fileID]struct{}
	hardlinksSeen bool
	sizes         map[string]int64
	err           error
}

func (s *scanState) stopped() bool {
	if s.ctx.Err() != nil || time.Now().After(s.deadline) {
		if s.err == nil {
			if err := s.ctx.Err(); err != nil {
				s.err = err
			} else {
				s.err = ErrOverBudget
			}
		}
		return true
	}
	return false
}

func (s *scanState) walkDir(dir string) (int64, bool) {
	if s.stopped() {
		return 0, false
	}
	f, err := os.Open(dir)
	if err != nil {
		if s.err == nil {
			s.err = err
		}
		return 0, false
	}
	defer f.Close()

	var total int64
	complete := true
	regularNames := make(map[string]struct{})
	var icloudStubs []icloudStub

	for {
		if s.stopped() {
			return total, false
		}
		entries, readErr := f.ReadDir(512)
		for _, de := range entries {
			if s.stopped() {
				return total, false
			}
			s.entries++
			if s.entries > s.maxEntries {
				s.err = ErrOverBudget
				return total, false
			}
			name := de.Name()
			full := filepath.Join(dir, name)
			if icloud.IsPlaceholderName(name) {
				if info, infoErr := de.Info(); infoErr == nil {
					icloudStubs = append(icloudStubs, icloudStub{path: full, name: name, size: info.Size()})
				} else {
					complete = false
					if s.err == nil {
						s.err = infoErr
					}
				}
				continue
			}
			regularNames[name] = struct{}{}

			info, infoErr := de.Info()
			if infoErr != nil {
				complete = false
				if s.err == nil {
					s.err = infoErr
				}
				continue
			}
			mode := info.Mode()
			if mode&os.ModeSymlink != 0 {
				total += info.Size()
				continue
			}
			if info.IsDir() {
				if id, ok := deviceOf(info); ok && s.hasRootDevice && id != s.rootDevice {
					complete = false
					if s.err == nil {
						s.err = ErrIncomplete
					}
					continue
				}
				if !safeWalkPath(full) {
					complete = false
					continue
				}
				childBytes, childComplete := s.walkDir(full)
				total += childBytes
				if !childComplete {
					complete = false
				}
				continue
			}
			if nlinkOf(info) > 1 {
				s.hardlinksSeen = true
				if id, ok := fileIDOf(info); ok {
					if _, seen := s.seenLinks[id]; seen {
						continue
					}
					s.seenLinks[id] = struct{}{}
				}
			}
			total += info.Size()
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			complete = false
			if s.err == nil {
				s.err = readErr
			}
			break
		}
	}

	for _, stub := range icloudStubs {
		logicalName := icloud.FallbackLogicalName(stub.name)
		size := stub.size
		if parsed, ok := icloud.ParsePlaceholderPath(stub.path); ok {
			if parsed.LogicalName != "" {
				logicalName = parsed.LogicalName
			}
			if parsed.ParsedPlist {
				size = parsed.LogicalSize
			}
		}
		if _, exists := regularNames[logicalName]; exists {
			continue
		}
		total += size
	}

	if complete && !s.stopped() {
		s.sizes[dir] = total
	}
	return total, complete
}

type icloudStub struct {
	path string
	name string
	size int64
}

func safeLocalRoot(path string) bool {
	if !safeWalkPath(path) {
		return false
	}
	return !isRemoteFilesystem(filepath.Clean(path))
}

func safeWalkPath(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return false
	}
	if filepath.Dir(clean) == clean {
		return false
	}
	if runtime.GOOS == "windows" {
		if strings.HasPrefix(clean, `\\`) || strings.HasPrefix(clean, `//`) {
			return false
		}
	} else {
		for _, virtual := range []string{"/proc", "/sys", "/dev"} {
			if clean == virtual || strings.HasPrefix(clean, virtual+string(os.PathSeparator)) {
				return false
			}
		}
	}
	return true
}
