package mountfs

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/11ucas/sonar/internal/provider"
)

// File is an open read-only file handle backed by cached provider ranges.
type File struct {
	fs    *FS
	path  string
	size  int64
	entry provider.Entry

	mu      sync.Mutex
	closed  bool
	hasLast bool
	lastEnd int64
}

// Path returns the virtual path of the open file.
func (f *File) Path() string { return f.path }

// Size returns the cached file size captured when the handle was opened.
func (f *File) Size() int64 { return f.size }

// Entry returns a copy of the file metadata captured when opened.
func (f *File) Entry() provider.Entry { return cloneEntry(f.entry) }

// Close marks the handle closed. The shared FS cache remains available to
// other handles until FS.Close.
func (f *File) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

// Read returns up to size bytes at off. Reaching EOF returns an empty slice
// and no error so callers can map it to a zero-byte FUSE read response.
func (f *File) Read(ctx context.Context, off int64, size int) ([]byte, error) {
	if size <= 0 {
		return []byte{}, nil
	}
	buf := make([]byte, size)
	n, err := f.ReadAt(ctx, buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:n], nil
}

// ReadAt implements io.ReaderAt semantics while honoring ctx cancellation and
// provider retry limits.
func (f *File) ReadAt(ctx context.Context, dst []byte, off int64) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, ErrInvalidPath
	}
	f.mu.Lock()
	closed := f.closed
	f.mu.Unlock()
	if closed {
		return 0, os.ErrClosed
	}
	if len(dst) == 0 {
		if off >= f.size {
			return 0, io.EOF
		}
		return 0, nil
	}
	if off >= f.size {
		return 0, io.EOF
	}
	start := off
	want := int64(len(dst))
	if remaining := f.size - off; want > remaining {
		want = remaining
	}
	chunkSize := f.fs.cfg.ChunkSize
	total := 0
	for want > 0 {
		index := off / chunkSize
		chunkStart := index * chunkSize
		chunkLen := chunkSize
		if remaining := f.size - chunkStart; remaining < chunkLen {
			chunkLen = remaining
		}
		data, err := f.fs.readChunk(ctx, f.path, index, chunkStart, chunkLen)
		if err != nil {
			if total > 0 {
				return total, err
			}
			return 0, err
		}
		chunkOff := off - chunkStart
		if chunkOff >= int64(len(data)) {
			return total, io.ErrUnexpectedEOF
		}
		n := copy(dst[total:total+int(want)], data[chunkOff:])
		if n == 0 {
			return total, io.ErrUnexpectedEOF
		}
		total += n
		off += int64(n)
		want -= int64(n)
	}
	f.recordSequentialRead(start, total)
	if total < len(dst) {
		return total, io.EOF
	}
	return total, nil
}

func (f *File) recordSequentialRead(start int64, n int) {
	if n <= 0 {
		return
	}
	end := start + int64(n)
	f.mu.Lock()
	sequential := !f.hasLast || start == f.lastEnd
	f.lastEnd = end
	f.hasLast = true
	f.mu.Unlock()
	count := f.fs.cfg.ReadAheadChunks
	if !sequential || count <= 0 {
		return
	}
	next := (end-1)/f.fs.cfg.ChunkSize + 1
	f.fs.startReadAhead(f.path, f.size, next, count)
}

func (fs *FS) readChunk(ctx context.Context, virtualPath string, index, start, length int64) ([]byte, error) {
	key := chunkKey{path: virtualPath, index: index}
	if data, ok := fs.chunks.get(key); ok {
		return data, nil
	}
	epoch := fs.cacheEpoch.Load()
	val, err := fs.flight.Do(chunkFlightKey(virtualPath, index), func() (any, error) {
		if data, ok := fs.chunks.get(key); ok {
			return data, nil
		}
		data, err := fs.fetchChunk(ctx, virtualPath, start, length)
		if err != nil {
			return nil, err
		}
		fs.cacheMu.Lock()
		if fs.cacheEpoch.Load() == epoch {
			fs.chunks.set(key, data)
		}
		fs.cacheMu.Unlock()
		return data, nil
	})
	if err != nil {
		return nil, err
	}
	return val.([]byte), nil
}

func (fs *FS) fetchChunk(ctx context.Context, virtualPath string, start, length int64) ([]byte, error) {
	if length <= 0 {
		return []byte{}, nil
	}
	providerPath, err := fs.mapper.providerPath(virtualPath, false)
	if err != nil {
		return nil, err
	}
	var data []byte
	err = fs.doProvider(ctx, func(actx context.Context) error {
		if err := provider.EnsureOnline(actx, fs.p); err != nil {
			return err
		}
		rc, _, err := fs.p.OpenRead(actx, providerPath, provider.ReadRange{Offset: start, Length: length})
		if err != nil {
			return err
		}
		defer rc.Close()
		buf := make([]byte, length)
		n, rerr := io.ReadFull(rc, buf)
		if rerr != nil {
			if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
				return io.ErrUnexpectedEOF
			}
			return rerr
		}
		if int64(n) != length {
			return io.ErrUnexpectedEOF
		}
		data = buf
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (fs *FS) startReadAhead(virtualPath string, size, startIndex int64, count int) {
	chunkSize := fs.cfg.ChunkSize
	for i := 0; i < count; i++ {
		index := startIndex + int64(i)
		start := index * chunkSize
		if start >= size {
			break
		}
		key := chunkKey{path: virtualPath, index: index}
		if fs.chunks.has(key) {
			continue
		}
		length := chunkSize
		if remaining := size - start; remaining < length {
			length = remaining
		}
		fs.wg.Add(1)
		fs.readAhead.Add(1)
		go func(index, start, length int64) {
			defer fs.wg.Done()
			ctx := fs.ctx
			cancel := func() {}
			if fs.cfg.OpTimeout > 0 {
				ctx, cancel = context.WithTimeout(fs.ctx, fs.cfg.OpTimeout)
			}
			defer cancel()
			_, _ = fs.readChunk(ctx, virtualPath, index, start, length)
		}(index, start, length)
	}
}
