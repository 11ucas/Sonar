package smb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/hirochachacha/go-smb2"
)

// smbFile is the subset of *smb2.File used by the provider.
type smbFile interface {
	io.Reader
	io.Writer
	io.Seeker
	io.Closer
	Stat() (os.FileInfo, error)
}

// smbClient abstracts the SMB session/share so provider logic can be tested
// with an in-memory fake and replaced by a real SMB2/3 client in production.
type smbClient interface {
	Lstat(ctx context.Context, name string) (os.FileInfo, error)
	ReadDir(ctx context.Context, name string) ([]os.FileInfo, error)
	OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (smbFile, error)
	Mkdir(ctx context.Context, name string, perm os.FileMode) error
	Remove(ctx context.Context, name string) error
	Rename(ctx context.Context, oldPath, newPath string) error
	Chtimes(ctx context.Context, name string, atime, mtime time.Time) error
	Close() error
}

type dialFunc func(ctx context.Context, cfg Config) (smbClient, error)

type smb2Client struct {
	share     *smb2.Share
	session   *smb2.Session
	conn      net.Conn
	closeOnce sync.Once
	closeErr  error
}

func (c *smb2Client) Lstat(ctx context.Context, name string) (os.FileInfo, error) {
	return c.share.WithContext(ctx).Lstat(name)
}

func (c *smb2Client) ReadDir(ctx context.Context, name string) ([]os.FileInfo, error) {
	return c.share.WithContext(ctx).ReadDir(name)
}

func (c *smb2Client) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (smbFile, error) {
	f, err := c.share.WithContext(ctx).OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return &smb2File{file: f}, nil
}

func (c *smb2Client) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	return c.share.WithContext(ctx).Mkdir(name, perm)
}

func (c *smb2Client) Remove(ctx context.Context, name string) error {
	return c.share.WithContext(ctx).Remove(name)
}

func (c *smb2Client) Rename(ctx context.Context, oldPath, newPath string) error {
	return c.share.WithContext(ctx).Rename(oldPath, newPath)
}

func (c *smb2Client) Chtimes(ctx context.Context, name string, atime, mtime time.Time) error {
	return c.share.WithContext(ctx).Chtimes(name, atime, mtime)
}

func (c *smb2Client) Close() error {
	c.closeOnce.Do(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = c.share.WithContext(closeCtx).Umount()
		_ = c.session.WithContext(closeCtx).Logoff()
		c.closeErr = c.conn.Close()
	})
	return c.closeErr
}

type smb2File struct {
	file *smb2.File
}

func (f *smb2File) Read(p []byte) (int, error)  { return f.file.Read(p) }
func (f *smb2File) Write(p []byte) (int, error) { return f.file.Write(p) }
func (f *smb2File) Seek(offset int64, whence int) (int64, error) {
	return f.file.Seek(offset, whence)
}
func (f *smb2File) Close() error               { return f.file.Close() }
func (f *smb2File) Stat() (os.FileInfo, error) { return f.file.Stat() }

// dialSMB establishes a TCP connection, negotiates SMB2/3, authenticates with
// NTLMv2 and mounts the configured share.
func dialSMB(ctx context.Context, cfg Config) (smbClient, error) {
	addr, err := cfg.address()
	if err != nil {
		return nil, err
	}
	shareName := cfg.Share
	if shareName == "" {
		return nil, fmt.Errorf("SMB share name is required")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(dialCtx, "tcp", addr)
	if err != nil {
		if ctx.Err() == nil && errors.Is(dialCtx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %v", provider.ErrHostOffline, err)
		}
		return nil, mapConnectError(err)
	}
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	smbDialer := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     cfg.Username,
			Password: cfg.Password,
			Domain:   cfg.Domain,
		},
	}
	session, err := smbDialer.DialContext(dialCtx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, mapConnectError(err)
	}
	share, err := session.Mount(shareName)
	if err != nil {
		_ = session.WithContext(dialCtx).Logoff()
		_ = conn.Close()
		return nil, mapConnectError(err)
	}
	return &smb2Client{share: share, session: session, conn: conn}, nil
}
