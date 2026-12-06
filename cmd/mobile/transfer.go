package mobile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// Transfer is one cancellable upload or download. Progress is safe to poll.
type Transfer struct {
	ctx    context.Context
	cancel context.CancelFunc
	active atomic.Bool
	done   atomic.Int64
	total  atomic.Int64
}

func NewTransfer() *Transfer {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	t := &Transfer{ctx: ctx, cancel: cancel}
	t.total.Store(-1)
	return t
}

func (t *Transfer) Cancel()           { t.cancel() }
func (t *Transfer) Cancelled() bool   { return t.ctx.Err() != nil }
func (t *Transfer) BytesDone() int64  { return t.done.Load() }
func (t *Transfer) BytesTotal() int64 { return t.total.Load() }

func (c *Client) UploadFile(t *Transfer, hostID, remotePath, sourcePath string) error {
	if t == nil || !t.active.CompareAndSwap(false, true) {
		return errors.New("a new transfer is required")
	}
	p, err := c.remoteHost(hostID)
	if err != nil {
		return err
	}
	if err := requireMutations(t.ctx, p); err != nil {
		return err
	}
	f, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	t.total.Store(info.Size())
	err = p.CreateFile(t.ctx, remotePath, &transferReader{reader: f, transfer: t})
	if errors.Is(err, provider.ErrConflict) {
		return fmt.Errorf("destination already exists. Choose a different name (%w)", err)
	}
	return err
}

// DownloadFile stages a complete remote file in a caller-owned private file.
func (c *Client) DownloadFile(t *Transfer, hostID, remotePath, destination string) error {
	if t == nil || !t.active.CompareAndSwap(false, true) {
		return errors.New("a new transfer is required")
	}
	p, err := c.remoteHost(hostID)
	if err != nil {
		return err
	}
	src, total, err := p.StreamRead(t.ctx, remotePath)
	if err != nil {
		return err
	}
	defer src.Close()

	t.total.Store(total)
	out, err := os.OpenFile(destination, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	size, copyErr := io.Copy(out, &transferReader{reader: src, transfer: t})
	if err := errors.Join(copyErr, out.Close(), t.ctx.Err()); err != nil {
		return err
	}
	if total >= 0 && size != total {
		return io.ErrUnexpectedEOF
	}
	return nil
}

type transferReader struct {
	reader   io.Reader
	transfer *Transfer
}

func (r *transferReader) Read(p []byte) (int, error) {
	if err := r.transfer.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(p)
	r.transfer.done.Add(int64(n))
	return n, err
}
