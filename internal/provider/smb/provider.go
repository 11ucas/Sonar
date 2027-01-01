package smb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const trashDirName = ".sonar-trash"

// Config holds connection settings for an SMB2/3 share.
type Config struct {
	HostID   string        `json:"hostId"`
	Name     string        `json:"name"`
	Addr     string        `json:"addr"` // host or host:port, default port 445
	Port     int           `json:"port,omitempty"`
	Share    string        `json:"share"`
	Root     string        `json:"root,omitempty"` // optional subdirectory inside the share
	Domain   string        `json:"domain,omitempty"`
	Username string        `json:"username,omitempty"`
	Password string        `json:"password,omitempty"`
	Timeout  time.Duration `json:"timeout,omitempty"`
}

// Provider implements provider.FileProvider over a pure-Go SMB2/3 client.
type Provider struct {
	cfg       Config
	rootParts []string
	rootErr   error

	mu     sync.Mutex
	client smbClient
	gen    uint64
	dial   dialFunc

	online atomic.Bool
}

var (
	_ provider.FileProvider = (*Provider)(nil)
	_ provider.Connector    = (*Provider)(nil)
)

// New creates an SMB provider. Connections are established lazily on first use
// or through Connect.
func New(cfg Config) *Provider {
	cfg.Addr = strings.TrimSpace(cfg.Addr)
	cfg.Share = strings.TrimSpace(cfg.Share)
	if cfg.HostID == "" {
		cfg.HostID = "smb-" + sanitizeID(firstNonEmpty(cfg.Name, cfg.Share, cfg.Addr))
	}
	p := &Provider{cfg: cfg, dial: dialSMB}
	parts, err := splitPath(cfg.Root)
	if err != nil {
		p.rootErr = fmt.Errorf("invalid SMB root: %w", err)
	} else {
		p.rootParts = parts
	}
	return p
}

// ValidateConfig checks the static parts of an SMB configuration.
func ValidateConfig(cfg Config) error {
	if strings.TrimSpace(cfg.Addr) == "" {
		return errors.New("SMB address is required")
	}
	if _, err := cfg.address(); err != nil {
		return err
	}
	share := strings.TrimSpace(cfg.Share)
	if share == "" {
		return errors.New("SMB share name is required")
	}
	if strings.ContainsAny(share, `/\\`+"\x00") {
		return errors.New("SMB share name must not contain path separators")
	}
	if _, err := splitPath(cfg.Root); err != nil {
		return fmt.Errorf("invalid SMB root: %w", err)
	}
	return nil
}

func (cfg Config) address() (string, error) {
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		return "", errors.New("SMB address is required")
	}
	if strings.Contains(addr, "://") {
		return "", errors.New("SMB address must be host or host:port")
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr, nil
	}
	host := strings.Trim(addr, "[]")
	if host == "" {
		return "", errors.New("SMB host is required")
	}
	port := cfg.Port
	if port == 0 {
		port = 445
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid SMB port %d", port)
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

func (p *Provider) HostID() provider.HostID { return provider.HostID(p.cfg.HostID) }
func (p *Provider) DisplayName() string {
	if p.cfg.Name != "" {
		return p.cfg.Name
	}
	if p.cfg.Share != "" {
		return p.cfg.Share
	}
	return "SMB"
}
func (p *Provider) Kind() string    { return "smb" }
func (p *Provider) Badge() string   { return "SMB" }
func (p *Provider) HomeDir() string { return "/" }
func (p *Provider) Online() bool    { return p.online.Load() }

func (p *Provider) Config() Config {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:        true,
		Writable:        true,
		Indexed:         false,
		SystemSearch:    false,
		Watchable:       false,
		NativeTags:      false,
		SafeMutations:   false,
		AndroidShare:    false,
		ResumableUpload: false,
		ArchiveTransfer: false,
	}
}

// Connect dials, authenticates and mounts the configured share.
func (p *Provider) Connect(ctx context.Context) error {
	_, _, err := p.clientFor(ctx)
	return err
}

// Close disconnects the active SMB session. A later operation reconnects lazily.
func (p *Provider) Close() error {
	p.mu.Lock()
	c := p.client
	p.client = nil
	p.gen++
	p.online.Store(false)
	p.mu.Unlock()
	if c != nil {
		return c.Close()
	}
	return nil
}

func (p *Provider) clientFor(ctx context.Context) (smbClient, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, p.gen, nil
	}
	if p.rootErr != nil {
		return nil, 0, p.rootErr
	}
	if err := ValidateConfig(p.cfg); err != nil {
		return nil, 0, err
	}
	dial := p.dial
	if dial == nil {
		dial = dialSMB
	}
	c, err := dial(ctx, p.cfg)
	if err != nil {
		p.online.Store(false)
		return nil, 0, mapConnectError(err)
	}
	p.client = c
	p.gen++
	p.online.Store(true)
	return c, p.gen, nil
}

func (p *Provider) invalidate(gen uint64) {
	p.mu.Lock()
	if p.gen != gen || p.client == nil {
		p.mu.Unlock()
		return
	}
	c := p.client
	p.client = nil
	p.online.Store(false)
	p.mu.Unlock()
	_ = c.Close()
}

func (p *Provider) fail(gen uint64, op, displayPath string, err error) error {
	if err == nil {
		return nil
	}
	mapped := mapClientError(op, displayPath, err)
	if isOfflineClientError(err) || isAuthClientError(err) {
		p.invalidate(gen)
	}
	return mapped
}

func (p *Provider) fileErr(gen uint64, op, displayPath string, err error) error {
	return p.fail(gen, op, displayPath, err)
}

// trackedFile maps stream errors from SMB files and drops a dead connection.
type trackedFile struct {
	p       *Provider
	gen     uint64
	op      string
	display string
	file    smbFile
}

func (f *trackedFile) Read(p []byte) (int, error) {
	n, err := f.file.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = f.p.fileErr(f.gen, f.op, f.display, err)
	}
	return n, err
}

func (f *trackedFile) Write(p []byte) (int, error) {
	n, err := f.file.Write(p)
	if err != nil {
		err = f.p.fileErr(f.gen, f.op, f.display, err)
	}
	return n, err
}

func (f *trackedFile) Seek(offset int64, whence int) (int64, error) {
	pos, err := f.file.Seek(offset, whence)
	if err != nil {
		err = f.p.fileErr(f.gen, f.op, f.display, err)
	}
	return pos, err
}

func (f *trackedFile) Close() error {
	if err := f.file.Close(); err != nil {
		return f.p.fileErr(f.gen, f.op, f.display, err)
	}
	return nil
}

func (f *trackedFile) Stat() (os.FileInfo, error) {
	info, err := f.file.Stat()
	if err != nil {
		err = f.p.fileErr(f.gen, f.op, f.display, err)
	}
	return info, err
}

type limitedReadCloser struct {
	io.Reader
	closer io.Closer
}

func (r *limitedReadCloser) Close() error { return r.closer.Close() }

// checkPathSafe rejects reparse points/symlinks in any path component up to the
// requested target (or only in its ancestors when includeFinal is false).
func (p *Provider) checkPathSafe(ctx context.Context, c smbClient, gen uint64, op string, rp resolvedPath, includeFinal bool) error {
	parts := rp.allParts
	if !includeFinal && len(parts) > 0 {
		parts = parts[:len(parts)-1]
	}
	remote := ""
	for _, part := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}
		remote = remoteJoin(remote, part)
		info, err := c.Lstat(ctx, remote)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return p.fail(gen, op, rp.display, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return &os.PathError{
				Op:   op,
				Path: rp.display,
				Err:  fmt.Errorf("%w: %s", ErrSymlinkTraversal, rp.display),
			}
		}
	}
	return nil
}

func (p *Provider) entryFromInfo(fullPath, name string, info os.FileInfo) provider.Entry {
	isLink := info.Mode()&os.ModeSymlink != 0
	isDir := info.IsDir() && !isLink
	ext := ""
	mimeType := "inode/directory"
	if !isDir {
		ext = strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
		mimeType = mimeForName(name)
	}
	var symlink string
	if isLink {
		symlink = name
	}
	return provider.Entry{
		HostID:   p.HostID(),
		Path:     fullPath,
		Name:     name,
		Ext:      ext,
		IsDir:    isDir,
		Size:     info.Size(),
		Mode:     uint32(info.Mode().Perm()),
		ModTime:  info.ModTime(),
		MimeType: mimeType,
		IsHidden: strings.HasPrefix(name, "."),
		Symlink:  symlink,
	}
}

func mimeForName(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".go", ".rs", ".py", ".ts", ".js", ".sh", ".yaml", ".yml", ".toml", ".txt", ".log", ".conf":
		return "text/plain"
	case ".json":
		return "application/json"
	case ".pdf":
		return "application/pdf"
	}
	if m := mime.TypeByExtension(ext); m != "" {
		if semi := strings.IndexByte(m, ';'); semi >= 0 {
			return strings.TrimSpace(m[:semi])
		}
		return m
	}
	return "application/octet-stream"
}

func (p *Provider) ListDir(ctx context.Context, dirPath string) ([]provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rp, err := p.resolve(dirPath)
	if err != nil {
		return nil, err
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	if err := p.checkPathSafe(ctx, c, gen, "listdir", rp, true); err != nil {
		return nil, err
	}
	infos, err := c.ReadDir(ctx, rp.remote)
	if err != nil {
		return nil, p.fail(gen, "listdir", rp.display, err)
	}
	out := make([]provider.Entry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		if !validServerName(name) {
			continue
		}
		out = append(out, p.entryFromInfo(displayJoin(rp.display, name), name, info))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (p *Provider) Stat(ctx context.Context, filePath string) (provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return provider.Entry{}, err
	}
	rp, err := p.resolve(filePath)
	if err != nil {
		return provider.Entry{}, err
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return provider.Entry{}, err
	}
	if err := p.checkPathSafe(ctx, c, gen, "stat", rp, false); err != nil {
		return provider.Entry{}, err
	}
	info, err := c.Lstat(ctx, rp.remote)
	if err != nil {
		return provider.Entry{}, p.fail(gen, "stat", rp.display, err)
	}
	name := info.Name()
	if !validServerName(name) {
		if len(rp.relParts) > 0 {
			name = rp.relParts[len(rp.relParts)-1]
		} else {
			name = "/"
		}
	}
	return p.entryFromInfo(rp.display, name, info), nil
}

func (p *Provider) OpenRead(ctx context.Context, filePath string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if r.Offset < 0 {
		return nil, 0, fmt.Errorf("%w: negative read offset", ErrInvalidPath)
	}
	rp, err := p.resolve(filePath)
	if err != nil {
		return nil, 0, err
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return nil, 0, err
	}
	if err := p.checkPathSafe(ctx, c, gen, "open", rp, true); err != nil {
		return nil, 0, err
	}
	f, err := c.OpenFile(ctx, rp.remote, os.O_RDONLY, 0)
	if err != nil {
		return nil, 0, p.fail(gen, "open", rp.display, err)
	}
	tf := &trackedFile{p: p, gen: gen, op: "open", display: rp.display, file: f}
	info, err := tf.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, 0, &os.PathError{Op: "open", Path: rp.display, Err: syscall.EISDIR}
	}
	total := info.Size()
	if r.Offset > 0 {
		if _, err := tf.Seek(r.Offset, io.SeekStart); err != nil {
			_ = f.Close()
			return nil, 0, err
		}
	}
	if r.Length > 0 {
		return &limitedReadCloser{Reader: io.LimitReader(tf, r.Length), closer: tf}, total, nil
	}
	return tf, total, nil
}

func (p *Provider) WriteFile(ctx context.Context, filePath string, r io.Reader, expectedModTime time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rp, err := p.resolve(filePath)
	if err != nil {
		return err
	}
	if rp.display == "/" {
		return &os.PathError{Op: "write", Path: rp.display, Err: syscall.EISDIR}
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "write", rp, true); err != nil {
		return err
	}
	if !expectedModTime.IsZero() {
		info, statErr := c.Lstat(ctx, rp.remote)
		if statErr == nil {
			if info.IsDir() {
				return &os.PathError{Op: "write", Path: rp.display, Err: syscall.EISDIR}
			}
			if !info.ModTime().Truncate(time.Millisecond).Equal(expectedModTime.Truncate(time.Millisecond)) {
				return provider.ErrConflict
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return p.fail(gen, "write", rp.display, statErr)
		}
	}
	if err := p.mkdirParts(ctx, c, gen, rp.allParts[:len(rp.allParts)-1], "write"); err != nil {
		return err
	}
	f, err := c.OpenFile(ctx, rp.remote, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return p.fail(gen, "write", rp.display, err)
	}
	tf := &trackedFile{p: p, gen: gen, op: "write", display: rp.display, file: f}
	_, copyErr := io.Copy(tf, r)
	closeErr := tf.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (p *Provider) mkdirParts(ctx context.Context, c smbClient, gen uint64, parts []string, displayPath string) error {
	remote := ""
	for _, part := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}
		remote = remoteJoin(remote, part)
		info, err := c.Lstat(ctx, remote)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return &os.PathError{Op: "mkdir", Path: displayPath, Err: fmt.Errorf("%w: %s", ErrSymlinkTraversal, displayPath)}
			}
			if !info.IsDir() {
				return &os.PathError{Op: "mkdir", Path: displayPath, Err: errors.Join(provider.ErrConflict, os.ErrExist)}
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return p.fail(gen, "mkdir", displayPath, err)
		}
		if err := c.Mkdir(ctx, remote, 0o755); err != nil {
			if errors.Is(err, os.ErrExist) {
				if info2, lerr := c.Lstat(ctx, remote); lerr == nil && info2.IsDir() && info2.Mode()&os.ModeSymlink == 0 {
					continue
				}
			}
			return p.fail(gen, "mkdir", displayPath, err)
		}
	}
	return nil
}

func (p *Provider) Mkdir(ctx context.Context, dirPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rp, err := p.resolve(dirPath)
	if err != nil {
		return err
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return err
	}
	if len(rp.allParts) == 0 {
		return nil
	}
	return p.mkdirParts(ctx, c, gen, rp.allParts, rp.display)
}

func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	oldRP, err := p.resolve(oldPath)
	if err != nil {
		return err
	}
	newRP, err := p.resolve(newPath)
	if err != nil {
		return err
	}
	if oldRP.display == "/" || newRP.display == "/" {
		return fmt.Errorf("%w: cannot rename share root", ErrInvalidPath)
	}
	if isPathInside(newRP.allParts, oldRP.allParts) {
		return fmt.Errorf("cannot move %q into itself", oldRP.display)
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "rename", oldRP, false); err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "rename", newRP, false); err != nil {
		return err
	}
	if oldRP.display == newRP.display {
		if _, err := c.Lstat(ctx, oldRP.remote); err != nil {
			return p.fail(gen, "rename", oldRP.display, err)
		}
		return nil
	}
	if !samePath(oldRP.allParts, newRP.allParts) {
		if _, err := c.Lstat(ctx, newRP.remote); err == nil {
			return &os.PathError{Op: "rename", Path: newRP.display, Err: errors.Join(provider.ErrConflict, os.ErrExist)}
		} else if !errors.Is(err, os.ErrNotExist) {
			return p.fail(gen, "rename", newRP.display, err)
		}
	}
	if err := c.Rename(ctx, oldRP.remote, newRP.remote); err != nil {
		return p.fail(gen, "rename", oldRP.display, err)
	}
	return nil
}

func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	srcRP, err := p.resolve(srcPath)
	if err != nil {
		return err
	}
	dstRP, err := p.resolve(dstPath)
	if err != nil {
		return err
	}
	if srcRP.display == "/" || dstRP.display == "/" {
		return fmt.Errorf("%w: cannot copy the share root", ErrInvalidPath)
	}
	if samePath(srcRP.allParts, dstRP.allParts) {
		return fmt.Errorf("source and destination are the same path: %s", srcRP.display)
	}
	if isPathInside(dstRP.allParts, srcRP.allParts) {
		return fmt.Errorf("cannot copy %q into itself", srcRP.display)
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "copy", srcRP, false); err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "copy", dstRP, false); err != nil {
		return err
	}
	return p.copyEntry(ctx, c, gen, srcRP.remote, dstRP.remote, srcRP.display, dstRP.display)
}

func (p *Provider) copyEntry(ctx context.Context, c smbClient, gen uint64, srcRemote, dstRemote, srcDisplay, dstDisplay string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := c.Lstat(ctx, srcRemote)
	if err != nil {
		return p.fail(gen, "copy", srcDisplay, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return &os.PathError{Op: "copy", Path: srcDisplay, Err: fmt.Errorf("%w: cannot copy symbolic link", ErrSymlinkTraversal)}
	}
	if info.IsDir() {
		existing, err := c.Lstat(ctx, dstRemote)
		if err == nil {
			if existing.Mode()&os.ModeSymlink != 0 || !existing.IsDir() {
				return &os.PathError{Op: "copy", Path: dstDisplay, Err: fmt.Errorf("%w: destination is not a directory", provider.ErrConflict)}
			}
		} else if errors.Is(err, os.ErrNotExist) {
			if err := c.Mkdir(ctx, dstRemote, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
				return p.fail(gen, "copy", dstDisplay, err)
			}
		} else {
			return p.fail(gen, "copy", dstDisplay, err)
		}
		children, err := c.ReadDir(ctx, srcRemote)
		if err != nil {
			return p.fail(gen, "copy", srcDisplay, err)
		}
		for _, child := range children {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := child.Name()
			if !validServerName(name) {
				continue
			}
			if err := p.copyEntry(ctx, c, gen,
				remoteJoin(srcRemote, name), remoteJoin(dstRemote, name),
				displayJoin(srcDisplay, name), displayJoin(dstDisplay, name)); err != nil {
				return err
			}
		}
		return nil
	}

	if _, err := c.Lstat(ctx, dstRemote); err == nil {
		return &os.PathError{Op: "copy", Path: dstDisplay, Err: errors.Join(provider.ErrConflict, os.ErrExist)}
	} else if !errors.Is(err, os.ErrNotExist) {
		return p.fail(gen, "copy", dstDisplay, err)
	}
	sf, err := c.OpenFile(ctx, srcRemote, os.O_RDONLY, 0)
	if err != nil {
		return p.fail(gen, "copy", srcDisplay, err)
	}
	src := &trackedFile{p: p, gen: gen, op: "copy", display: srcDisplay, file: sf}
	df, err := c.OpenFile(ctx, dstRemote, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		_ = src.Close()
		return p.fail(gen, "copy", dstDisplay, err)
	}
	dst := &trackedFile{p: p, gen: gen, op: "copy", display: dstDisplay, file: df}
	_, copyErr := io.Copy(dst, src)
	closeSrcErr := src.Close()
	closeDstErr := dst.Close()
	if err := firstNonNil(copyErr, closeDstErr, closeSrcErr); err != nil {
		_ = c.Remove(ctx, dstRemote)
		return err
	}
	if !info.ModTime().IsZero() {
		_ = c.Chtimes(ctx, dstRemote, info.ModTime(), info.ModTime())
	}
	return nil
}

func firstNonNil(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// MoveToTrash emulates a share-local trash directory under the configured root.
// SMB2 has no portable server-side recycle bin API, so items are renamed into
// <root>/.sonar-trash with a unique suffix. If that directory cannot be used,
// ErrTrashUnavailable is returned so callers can safely degrade.
func (p *Provider) MoveToTrash(ctx context.Context, filePath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	rp, err := p.resolve(filePath)
	if err != nil {
		return "", err
	}
	if rp.display == "/" {
		return "", fmt.Errorf("%w: cannot trash the share root", ErrInvalidPath)
	}
	if len(rp.relParts) > 0 && strings.EqualFold(rp.relParts[0], trashDirName) {
		return "", fmt.Errorf("%w: item is already in the trash", ErrInvalidPath)
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return "", err
	}
	if err := p.checkPathSafe(ctx, c, gen, "trash", rp, false); err != nil {
		return "", err
	}
	if _, err := c.Lstat(ctx, rp.remote); err != nil {
		return "", p.fail(gen, "trash", rp.display, err)
	}

	trashParts := append(append([]string{}, p.rootParts...), trashDirName)
	if err := p.mkdirParts(ctx, c, gen, trashParts, displayJoin("/", trashDirName)); err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, provider.ErrReadOnly) ||
			errors.Is(err, provider.ErrUnsupported) || errors.Is(err, provider.ErrConflict) ||
			errors.Is(err, ErrSymlinkTraversal) {
			return "", errors.Join(provider.ErrTrashUnavailable, err)
		}
		return "", err
	}
	trashRemote := remoteForParts(trashParts)
	trashDisplay := "/" + trashDirName
	base := rp.relParts[len(rp.relParts)-1]
	stamp := time.Now().UnixNano()
	for attempt := 0; attempt < 100; attempt++ {
		name := fmt.Sprintf("%s_%d", base, stamp+int64(attempt))
		dstRemote := remoteJoin(trashRemote, name)
		if _, err := c.Lstat(ctx, dstRemote); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", p.fail(gen, "trash", rp.display, err)
		}
		if err := c.Rename(ctx, rp.remote, dstRemote); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			mapped := p.fail(gen, "trash", rp.display, err)
			if errors.Is(mapped, provider.ErrReadOnly) || errors.Is(mapped, provider.ErrUnsupported) {
				return "", errors.Join(provider.ErrTrashUnavailable, mapped)
			}
			return "", mapped
		}
		return displayJoin(trashDisplay, name), nil
	}
	return "", fmt.Errorf("%w: could not allocate a unique trash name", provider.ErrTrashUnavailable)
}

func (p *Provider) DeletePermanent(ctx context.Context, filePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rp, err := p.resolve(filePath)
	if err != nil {
		return err
	}
	if rp.display == "/" {
		return fmt.Errorf("%w: cannot delete the share root", ErrInvalidPath)
	}
	c, gen, err := p.clientFor(ctx)
	if err != nil {
		return err
	}
	if err := p.checkPathSafe(ctx, c, gen, "delete", rp, false); err != nil {
		return err
	}
	return p.deleteEntry(ctx, c, gen, rp.remote, rp.display)
}

func (p *Provider) deleteEntry(ctx context.Context, c smbClient, gen uint64, remote, display string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := c.Lstat(ctx, remote)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return p.fail(gen, "delete", display, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		if err := c.Remove(ctx, remote); err != nil && !errors.Is(err, os.ErrNotExist) {
			return p.fail(gen, "delete", display, err)
		}
		return nil
	}
	children, err := c.ReadDir(ctx, remote)
	if err != nil {
		return p.fail(gen, "delete", display, err)
	}
	for _, child := range children {
		name := child.Name()
		if !validServerName(name) {
			continue
		}
		if err := p.deleteEntry(ctx, c, gen, remoteJoin(remote, name), displayJoin(display, name)); err != nil {
			return err
		}
	}
	if err := c.Remove(ctx, remote); err != nil && !errors.Is(err, os.ErrNotExist) {
		return p.fail(gen, "delete", display, err)
	}
	return nil
}

func sanitizeID(name string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			sb.WriteRune(r)
		} else if r == ' ' || r == '_' || r == '.' || r == ':' {
			sb.WriteByte('-')
		}
	}
	if sb.Len() == 0 {
		return "share"
	}
	return sb.String()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
