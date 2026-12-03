package sshprov

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Config holds persisted connection settings for a zero-install SSH/SFTP host.
type Config struct {
	HostID   string `json:"hostId"`
	Name     string `json:"name"`
	Addr     string `json:"addr"`     // host:port, default :22
	User     string `json:"user"`
	KeyPath  string `json:"keyPath,omitempty"`
	Password string `json:"password,omitempty"`
	RootDir  string `json:"rootDir,omitempty"`
}

// Provider implements provider.FileProvider over standard SSH/SFTP with zero remote installation.
type Provider struct {
	cfg     Config
	mu      sync.Mutex
	sshConn *ssh.Client
	sftpCli *sftp.Client
	homeDir string
	online  atomic.Bool
}

func New(cfg Config) *Provider {
	if !strings.Contains(cfg.Addr, ":") {
		cfg.Addr = cfg.Addr + ":22"
	}
	if cfg.HostID == "" {
		cfg.HostID = "ssh-" + sanitizeID(cfg.Name)
	}
	p := &Provider{
		cfg:     cfg,
		homeDir: cfg.RootDir,
	}
	return p
}

func (p *Provider) HostID() provider.HostID { return provider.HostID(p.cfg.HostID) }
func (p *Provider) DisplayName() string     { return p.cfg.Name }
func (p *Provider) Kind() string            { return "ssh" }
func (p *Provider) Online() bool            { return p.online.Load() }
func (p *Provider) Config() Config          { return p.cfg }

func (p *Provider) HomeDir() string {
	p.mu.Lock()
	h := p.homeDir
	p.mu.Unlock()
	if h != "" {
		return h
	}
	return "/"
}

func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:  true,
		Writable:  true,
		Indexed:   false,
		AISearch:  false,
		Watchable: false,
	}
}

// Connect establishes (or verifies) the SSH + SFTP session.
func (p *Provider) Connect(ctx context.Context) error {
	_, err := p.ensureClient(ctx)
	return err
}

func (p *Provider) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.online.Store(false)
	if p.sftpCli != nil {
		_ = p.sftpCli.Close()
		p.sftpCli = nil
	}
	if p.sshConn != nil {
		err := p.sshConn.Close()
		p.sshConn = nil
		return err
	}
	return nil
}

func (p *Provider) ensureClient(ctx context.Context) (*sftp.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sftpCli != nil {
		return p.sftpCli, nil
	}
	auths, err := buildAuthMethods(p.cfg)
	if err != nil {
		return nil, err
	}
	sshCfg := &ssh.ClientConfig{
		User:            p.cfg.User,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // v0.3 MVP; production known_hosts verification can be layered on top
		Timeout:         10 * time.Second,
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", p.cfg.Addr)
	if err != nil {
		p.online.Store(false)
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, p.cfg.Addr, sshCfg)
	if err != nil {
		rawConn.Close()
		p.online.Store(false)
		return nil, err
	}
	sshCli := ssh.NewClient(c, chans, reqs)
	sftpCli, err := sftp.NewClient(sshCli)
	if err != nil {
		sshCli.Close()
		p.online.Store(false)
		return nil, err
	}

	if p.homeDir == "" {
		if wd, err := sftpCli.Getwd(); err == nil && wd != "" {
			p.homeDir = wd
		} else {
			p.homeDir = "/"
		}
	}
	p.sshConn = sshCli
	p.sftpCli = sftpCli
	p.online.Store(true)
	return sftpCli, nil
}

func buildAuthMethods(cfg Config) ([]ssh.AuthMethod, error) {
	var auths []ssh.AuthMethod
	if cfg.KeyPath != "" {
		kp := cfg.KeyPath
		if strings.HasPrefix(kp, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				kp = filepath.Join(home, kp[2:])
			}
		}
		if keyBytes, err := os.ReadFile(kp); err == nil {
			if signer, err := ssh.ParsePrivateKey(keyBytes); err == nil {
				auths = append(auths, ssh.PublicKeys(signer))
			}
		}
	}
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		if conn, err := net.Dial("unix", sock); err == nil {
			auths = append(auths, ssh.PublicKeysCallback(agent.NewClient(conn).Signers))
		}
	}
	if cfg.Password != "" {
		auths = append(auths, ssh.Password(cfg.Password))
	}
	if len(auths) == 0 {
		return nil, errors.New("no SSH auth method configured (provide private key, password, or SSH_AUTH_SOCK)")
	}
	return auths, nil
}

func (p *Provider) ListDir(ctx context.Context, dirPath string) ([]provider.Entry, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return nil, err
	}
	clean := path.Clean(dirPath)
	infos, err := cli.ReadDir(clean)
	if err != nil {
		return nil, err
	}
	out := make([]provider.Entry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		full := path.Join(clean, name)
		ext := ""
		mt := "inode/directory"
		if !info.IsDir() {
			ext = strings.ToLower(path.Ext(name))
			mt = mimeForExt(ext)
		}
		out = append(out, provider.Entry{
			HostID:   p.HostID(),
			Path:     full,
			Name:     name,
			Ext:      ext,
			IsDir:    info.IsDir(),
			Size:     info.Size(),
			ModTime:  info.ModTime(),
			MimeType: mt,
			IsHidden: strings.HasPrefix(name, "."),
		})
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
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return provider.Entry{}, err
	}
	clean := path.Clean(filePath)
	info, err := cli.Stat(clean)
	if err != nil {
		return provider.Entry{}, err
	}
	name := path.Base(clean)
	ext := ""
	mt := "inode/directory"
	if !info.IsDir() {
		ext = strings.ToLower(path.Ext(name))
		mt = mimeForExt(ext)
	}
	return provider.Entry{
		HostID:   p.HostID(),
		Path:     clean,
		Name:     name,
		Ext:      ext,
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		ModTime:  info.ModTime(),
		MimeType: mt,
		IsHidden: strings.HasPrefix(name, "."),
	}, nil
}

type sftpRangeReader struct {
	io.Reader
	closer io.Closer
}

func (s *sftpRangeReader) Close() error { return s.closer.Close() }

func (p *Provider) OpenRead(ctx context.Context, filePath string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return nil, 0, err
	}
	f, err := cli.Open(path.Clean(filePath))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	if r.Offset > 0 {
		if _, err := f.Seek(r.Offset, io.SeekStart); err != nil {
			f.Close()
			return nil, 0, err
		}
	}
	if r.Length > 0 {
		return &sftpRangeReader{Reader: io.LimitReader(f, r.Length), closer: f}, info.Size(), nil
	}
	return f, info.Size(), nil
}

func (p *Provider) WriteFile(ctx context.Context, filePath string, r io.Reader, expectedModTime time.Time) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	clean := path.Clean(filePath)
	if !expectedModTime.IsZero() {
		if st, err := cli.Stat(clean); err == nil && !st.ModTime().Truncate(time.Second).Equal(expectedModTime.Truncate(time.Second)) {
			return provider.ErrConflict
		}
	}
	_ = cli.MkdirAll(path.Dir(clean))
	f, err := cli.Create(clean)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (p *Provider) Mkdir(ctx context.Context, dirPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.MkdirAll(path.Clean(dirPath))
}

func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.Rename(path.Clean(oldPath), path.Clean(newPath))
}

func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	rc, _, err := p.OpenRead(ctx, srcPath, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer rc.Close()
	return p.WriteFile(ctx, dstPath, rc, time.Time{})
}

func (p *Provider) MoveToTrash(ctx context.Context, filePath string) (string, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return "", err
	}
	trashDir := path.Join(p.HomeDir(), ".sonar-trash")
	_ = cli.MkdirAll(trashDir)
	dst := path.Join(trashDir, fmt.Sprintf("%s_%d", path.Base(filePath), time.Now().UnixNano()))
	if err := cli.Rename(path.Clean(filePath), dst); err != nil {
		return "", err
	}
	return dst, nil
}

func (p *Provider) DeletePermanent(ctx context.Context, filePath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.RemoveAll(path.Clean(filePath))
}

func mimeForExt(ext string) string {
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

func sanitizeID(name string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			sb.WriteRune(r)
		} else if r == ' ' || r == '_' || r == '.' {
			sb.WriteByte('-')
		}
	}
	if sb.Len() == 0 {
		return "remote"
	}
	return sb.String()
}
