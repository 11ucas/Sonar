package fileops

import (
	"context"
	"errors"
	"io"

	"github.com/11ucas/sonar/internal/provider"
)

// TransferSharedFile copies a single file without replacing the destination.
func (m *Manager) TransferSharedFile(
	ctx context.Context, srcHost provider.HostID, src string, dstHost provider.HostID, dst string,
	progress func(done, size int64),
) error {
	source, ok := m.reg.Get(srcHost)
	if !ok {
		return errors.New("source device unavailable")
	}
	destination, _ := m.reg.Get(dstHost)
	writer, ok := destination.(provider.SafeFileProvider)
	if !ok {
		return provider.ErrUnsupported
	}
	entry, err := source.Stat(ctx, src)
	if err != nil {
		return err
	}
	if entry.IsDir {
		return errors.New("Android sharing supports single-file transfers")
	}
	var body io.ReadCloser
	var size int64
	if streaming, ok := source.(interface {
		StreamRead(context.Context, string) (io.ReadCloser, int64, error)
	}); ok {
		body, size, err = streaming.StreamRead(ctx, src)
	} else {
		body, size, err = source.OpenRead(ctx, src, provider.ReadRange{})
	}
	if err != nil {
		return err
	}
	defer body.Close()
	return writer.CreateFile(ctx, dst, &checkedTransfer{ctx: ctx, source: body, size: size, progress: progress})
}

type checkedTransfer struct {
	ctx          context.Context
	source       io.Reader
	size, copied int64
	progress     func(int64, int64)
}

func (r *checkedTransfer) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.source.Read(p)
	r.copied += int64(n)
	if r.progress != nil && n > 0 {
		r.progress(r.copied, r.size)
	}
	if err == io.EOF && r.size >= 0 && r.copied != r.size {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}
