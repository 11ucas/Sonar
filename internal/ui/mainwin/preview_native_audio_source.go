package mainwin

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	nativeAudioBlockSize      int64 = 512 * 1024
	nativeAudioBlockMaxCached       = 16
)

// nativeAudioSource is the random-access byte source the Go audio decoders
// read. Local files read directly; remote files cache ranged blocks fetched
// from the provider on demand and prefetch sequentially while playing.
type nativeAudioSource interface {
	io.ReadSeeker
	io.Closer
	// BufferedFraction approximates how much of the file is already local,
	// for the preview's buffered progress segment (0..1).
	BufferedFraction() float32
}

type localAudioSource struct {
	f *os.File
}

func (s *localAudioSource) Read(p []byte) (int, error) { return s.f.Read(p) }
func (s *localAudioSource) Seek(offset int64, whence int) (int64, error) {
	return s.f.Seek(offset, whence)
}
func (s *localAudioSource) Close() error              { return s.f.Close() }
func (s *localAudioSource) BufferedFraction() float32 { return 1 }

type remoteAudioBlock struct {
	data    []byte
	err     error
	loading bool
	done    chan struct{}
}

// remoteAudioSource is an io.ReadSeeker over a remote provider file. It
// fetches fixed-size byte blocks through provider.OpenRead/ReadRange, keeps a
// small LRU cache, deduplicates concurrent block reads and prefetches the next
// block sequentially so audio decoders can stream without downloading the
// whole file first.
type remoteAudioSource struct {
	ctx    context.Context
	cancel context.CancelFunc
	fetch  func(ctx context.Context, offset, length int64) (data []byte, total int64, err error)

	blockSize int64
	maxBlocks int

	mu     sync.Mutex
	size   int64
	pos    int64
	closed bool
	blocks map[int64]*remoteAudioBlock // cached and in-flight blocks
	order  []int64                     // cached block indexes, oldest first
	loaded map[int64]int64             // block index -> bytes loaded (monotonic for buffered progress)
}

func providerAudioBlockFetcher(p provider.FileProvider, path string) func(context.Context, int64, int64) ([]byte, int64, error) {
	return func(ctx context.Context, offset, length int64) ([]byte, int64, error) {
		rc, total, err := p.OpenRead(ctx, path, provider.ReadRange{Offset: offset, Length: length})
		if err != nil {
			return nil, total, err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, length))
		if err != nil {
			return nil, total, err
		}
		return data, total, nil
	}
}

func newRemoteAudioSource(parent context.Context, p provider.FileProvider, path string, size int64) *remoteAudioSource {
	return newRemoteAudioSourceWithFetch(parent, size, nativeAudioBlockSize, nativeAudioBlockMaxCached, providerAudioBlockFetcher(p, path))
}

func newRemoteAudioSourceWithFetch(parent context.Context, size, blockSize int64, maxBlocks int, fetch func(context.Context, int64, int64) ([]byte, int64, error)) *remoteAudioSource {
	if parent == nil {
		parent = context.Background()
	}
	if blockSize <= 0 {
		blockSize = nativeAudioBlockSize
	}
	if maxBlocks <= 0 {
		maxBlocks = nativeAudioBlockMaxCached
	}
	ctx, cancel := context.WithCancel(parent)
	return &remoteAudioSource{
		ctx:       ctx,
		cancel:    cancel,
		fetch:     fetch,
		blockSize: blockSize,
		maxBlocks: maxBlocks,
		size:      size,
		blocks:    make(map[int64]*remoteAudioBlock),
		loaded:    make(map[int64]int64),
	}
}

func (s *remoteAudioSource) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, os.ErrClosed
	}
	pos := s.pos
	size := s.size
	blockSize := s.blockSize
	s.mu.Unlock()
	if size > 0 && pos >= size {
		return 0, io.EOF
	}
	idx := pos / blockSize
	off := int(pos % blockSize)
	b, err := s.block(idx)
	if err != nil {
		return 0, err
	}
	if b == nil || off >= len(b.data) {
		s.mu.Lock()
		if s.size <= 0 || s.size > pos {
			s.size = pos
		}
		s.mu.Unlock()
		return 0, io.EOF
	}
	n := copy(p, b.data[off:])
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, os.ErrClosed
	}
	s.pos = pos + int64(n)
	sizeNow := s.size
	s.mu.Unlock()
	if n > 0 && int64(off)+int64(n) >= blockSize/2 {
		next := idx + 1
		if sizeNow <= 0 || next*blockSize < sizeNow {
			s.prefetch(next)
		}
	}
	return n, nil
}

func (s *remoteAudioSource) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, os.ErrClosed
	}
	var base int64
	switch whence {
	case io.SeekStart:
		base = 0
	case io.SeekCurrent:
		base = s.pos
	case io.SeekEnd:
		if s.size <= 0 {
			return 0, errors.New("audio: seek end on unknown size")
		}
		base = s.size
	default:
		return 0, errors.New("audio: invalid seek whence")
	}
	next := base + offset
	if next < 0 {
		return 0, errors.New("audio: negative seek position")
	}
	s.pos = next
	return next, nil
}

func (s *remoteAudioSource) block(idx int64) (*remoteAudioBlock, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, os.ErrClosed
	}
	if b, ok := s.blocks[idx]; ok {
		if !b.loading {
			s.touchLocked(idx)
			s.mu.Unlock()
			return b, nil
		}
		s.mu.Unlock()
		select {
		case <-b.done:
			if b.err != nil {
				return nil, b.err
			}
			return b, nil
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		}
	}
	b := &remoteAudioBlock{loading: true, done: make(chan struct{})}
	s.blocks[idx] = b
	s.mu.Unlock()
	if err := s.load(idx, b); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *remoteAudioSource) prefetch(idx int64) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.size > 0 && idx*s.blockSize >= s.size {
		s.mu.Unlock()
		return
	}
	if _, ok := s.blocks[idx]; ok {
		s.mu.Unlock()
		return
	}
	b := &remoteAudioBlock{loading: true, done: make(chan struct{})}
	s.blocks[idx] = b
	s.mu.Unlock()
	go func() { _ = s.load(idx, b) }()
}

func (s *remoteAudioSource) load(idx int64, b *remoteAudioBlock) error {
	offset := idx * s.blockSize
	data, total, err := s.fetch(s.ctx, offset, s.blockSize)
	s.mu.Lock()
	if total > 0 && s.size <= 0 {
		s.size = total
	}
	if err == nil {
		if s.size <= 0 && int64(len(data)) < s.blockSize {
			s.size = offset + int64(len(data))
		}
		if s.size > 0 && offset+int64(len(data)) >= s.size && int64(len(data)) < s.blockSize {
			s.size = offset + int64(len(data))
		}
		b.data = data
		b.err = nil
		s.loaded[idx] = int64(len(data))
		b.loading = false
		s.touchLocked(idx)
		s.evictLocked()
	} else {
		b.err = err
		b.loading = false
		delete(s.blocks, idx)
	}
	close(b.done)
	s.mu.Unlock()
	return err
}

func (s *remoteAudioSource) touchLocked(idx int64) {
	for i, k := range s.order {
		if k == idx {
			copy(s.order[i:], s.order[i+1:])
			s.order = s.order[:len(s.order)-1]
			break
		}
	}
	s.order = append(s.order, idx)
}

func (s *remoteAudioSource) evictLocked() {
	for len(s.order) > s.maxBlocks {
		victim := s.order[0]
		s.order = s.order[1:]
		b, ok := s.blocks[victim]
		if !ok || b.loading {
			continue
		}
		delete(s.blocks, victim)
	}
}

func (s *remoteAudioSource) BufferedFraction() float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.size <= 0 {
		return 0
	}
	var loaded int64
	for _, n := range s.loaded {
		loaded += n
	}
	if loaded >= s.size {
		return 1
	}
	if loaded <= 0 {
		return 0
	}
	return float32(loaded) / float32(s.size)
}

func (s *remoteAudioSource) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	return nil
}
