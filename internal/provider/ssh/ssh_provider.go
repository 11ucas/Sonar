package sshprov

import (
	"context"
	"encoding/hex"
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

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const finderTagsXAttr = "com.apple.metadata:_kMDItemUserTags"

// Config holds persisted connection settings for a zero-install SSH/SFTP host.
type Config struct {
	HostID   string `json:"hostId"`
	Name     string `json:"name"`
	Addr     string `json:"addr"` // host:port, default :22
	User     string `json:"user"`
	KeyPath  string `json:"keyPath,omitempty"`
	Password string `json:"password,omitempty"`
	// ProxyJump optionally routes the connection through one or more jump
	// hosts (OpenSSH syntax: jump, user@jump:port, or a ~/.ssh/config alias).
	ProxyJump string `json:"proxyJump,omitempty"`
	RootDir   string `json:"rootDir,omitempty"`
	HostOS    string `json:"hostOS,omitempty"`

	// KnownHostsPath and HostKeyCallback are runtime overrides for tests and
	// embedding. They are intentionally never persisted.
	KnownHostsPath  string              `json:"-"`
	HostKeyCallback ssh.HostKeyCallback `json:"-"`

	// KeyPassphrase is the private-key passphrase for this connection only.
	// Persisted passphrases live in the OS keychain, never in config_json.
	KeyPassphrase string `json:"-"`
	// SecretStore overrides keychain storage for passphrases. A nil value uses
	// the platform keychain.
	SecretStore SecretStore `json:"-"`
}

// Provider implements provider.FileProvider over standard SSH/SFTP with zero remote installation.
type Provider struct {
	cfg       Config
	mu        sync.Mutex
	sshConn   *ssh.Client
	sftpCli   *sftp.Client
	jumpConns []*ssh.Client
	homeDir   string
	hostOS    string
	connEpoch atomic.Uint64
	online    atomic.Bool
	native    atomic.Bool
	hasTar    atomic.Bool

	// execSessionFactory is an optional test/embedding hook. Nil uses real
	// SSH sessions created from the provider's connection.
	execSessionFactory func(context.Context) (sshExecSession, error)
}

func New(cfg Config) *Provider {
	if cfg.HostID == "" {
		cfg.HostID = "ssh-" + sanitizeID(cfg.Name)
	}
	cfg.Addr = normalizeSSHAddr(cfg.Addr, "22")
	p := &Provider{
		cfg:     cfg,
		homeDir: cfg.RootDir,
		hostOS:  strings.ToLower(strings.TrimSpace(cfg.HostOS)),
	}
	return p
}

// NormalizedConfig returns the persisted connection fields with the same
// address normalization New applies. Runtime-only overrides are left intact so
// callers can compare or reuse a config without accidentally dropping them.
func NormalizedConfig(cfg Config) Config {
	cfg.Addr = normalizeSSHAddr(cfg.Addr, "22")
	return cfg
}

func (p *Provider) HostID() provider.HostID { return provider.HostID(p.cfg.HostID) }
func (p *Provider) DisplayName() string     { return p.cfg.Name }
func (p *Provider) Kind() string            { return "ssh" }
func (p *Provider) Online() bool            { return p.online.Load() }
func (p *Provider) HostOS() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hostOS
}

// ConnectionGeneration increments whenever a new SSH/SFTP connection is established.
func (p *Provider) ConnectionGeneration() uint64 { return p.connEpoch.Load() }

func (p *Provider) Config() Config {
	p.mu.Lock()
	defer p.mu.Unlock()
	cfg := p.cfg
	cfg.Password = ""
	cfg.KeyPassphrase = ""
	cfg.SecretStore = nil
	cfg.HostOS = p.hostOS
	return cfg
}

// SetSessionPassphrase applies a passphrase for subsequent connection attempts
// without persisting it. It is used by the reconnect prompt after a saved host
// was restored without decrypting its private key.
func (p *Provider) SetSessionPassphrase(passphrase string) {
	p.mu.Lock()
	p.cfg.KeyPassphrase = passphrase
	p.mu.Unlock()
}

// SessionPassphrase returns the in-memory passphrase, if one is set. It lets
// callers rebuild a provider config for edits without persisting the value.
func (p *Provider) SessionPassphrase() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg.KeyPassphrase
}

// ResetConnection closes the current SSH/SFTP session so the next operation
// reconnects. Closing the target first lets the deferred jump connections
// unwind from the inside out.
func (p *Provider) ResetConnection() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.online.Store(false)
	var closeErr error
	if p.sftpCli != nil {
		_ = p.sftpCli.Close()
		p.sftpCli = nil
	}
	if p.sshConn != nil {
		closeErr = p.sshConn.Close()
		p.sshConn = nil
	}
	p.closeJumpsLocked()
	return closeErr
}

func (p *Provider) HomeDir() string {
	p.mu.Lock()
	h := p.homeDir
	p.mu.Unlock()
	if h != "" {
		return sftpTransportPath(cleanRemotePath(h))
	}
	return "/"
}

func hasWindowsVolume(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// cleanRemotePath normalizes both POSIX SFTP paths and Windows drive/UNC paths
// exposed by Windows OpenSSH without turning POSIX "/" into "\".
func cleanRemotePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if !strings.ContainsRune(p, '\\') && !hasWindowsVolume(p) && !isSlashWindowsVolume(p) {
		return path.Clean(p)
	}
	if isSlashWindowsVolume(p) {
		return "/" + p[1:2] + ":" + path.Clean(p[3:])
	}
	slash := strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(slash, "//") {
		cleaned := path.Clean("/" + strings.TrimLeft(slash, "/"))
		if cleaned == "/" {
			return `\\`
		}
		return `\` + strings.ReplaceAll(cleaned, "/", `\`)
	}
	if hasWindowsVolume(slash) {
		vol := slash[:2]
		rest := slash[2:]
		if rest == "" || rest == "/" {
			return vol + `\`
		}
		cleaned := path.Clean("/" + strings.TrimLeft(rest, "/"))
		if cleaned == "/" {
			return vol + `\`
		}
		return vol + strings.ReplaceAll(cleaned, "/", `\`)
	}
	return strings.ReplaceAll(path.Clean(slash), "/", `\`)
}

func isSlashWindowsVolume(p string) bool {
	if len(p) < 4 || p[0] != '/' || p[2] != ':' || p[3] != '/' {
		return false
	}
	c := p[1]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// sftpTransportPath converts a host-native Windows path to the POSIX form that
// Windows OpenSSH's SFTP server expects ("C:\Users" -> "/C:/Users").
func sftpTransportPath(p string) string {
	if hasWindowsVolume(p) {
		return "/" + p[:1] + ":" + strings.ReplaceAll(p[2:], `\`, "/")
	}
	if strings.ContainsRune(p, '\\') {
		return strings.ReplaceAll(p, `\`, "/")
	}
	return p
}

func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:        true,
		Writable:        true,
		Indexed:         false,
		Watchable:       false,
		NativeTags:      p.native.Load(),
		ResumableUpload: true,
		ArchiveTransfer: p.hasTar.Load(),
		Exec:            true,
	}
}

// Connect establishes (or verifies) the SSH + SFTP session.
func (p *Provider) Connect(ctx context.Context) error {
	_, err := p.ensureClient(ctx)
	return err
}

func (p *Provider) Close() error {
	return p.ResetConnection()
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
		User:    p.cfg.User,
		Auth:    auths,
		Timeout: 10 * time.Second,
	}
	if p.cfg.HostKeyCallback != nil {
		sshCfg.HostKeyCallback = p.cfg.HostKeyCallback
	} else {
		sshCfg.HostKeyCallback, _, err = NewHostKeyCallback(p.cfg.KnownHostsPath, p.cfg.Addr)
		if err != nil {
			return nil, err
		}
	}

	sshCli, jumps, err := p.dialClient(ctx, sshCfg)
	if err != nil {
		p.online.Store(false)
		return nil, err
	}
	remoteOS, hasTar := detectHostCaps(ctx, sshCli)
	sftpCli, err := sftp.NewClient(sshCli)
	if err != nil {
		sshCli.Close()
		closeSSHClients(jumps)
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
	p.homeDir = normalizeRemoteHome(p.homeDir)
	p.sshConn = sshCli
	p.jumpConns = jumps
	p.sftpCli = sftpCli
	if remoteOS != "" {
		p.hostOS = strings.ToLower(strings.TrimSpace(remoteOS))
	}
	p.online.Store(true)
	p.native.Store(p.hostOS == "darwin")
	p.hasTar.Store(hasTar)
	p.connEpoch.Add(1)
	return sftpCli, nil
}

// normalizeRemoteHome keeps host-native Windows paths for display while making
// the value usable by the SFTP transport. Windows OpenSSH reports either a
// drive path or the POSIX transport form, and neither may retain "\" here.
func normalizeRemoteHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return sftpTransportPath(cleanRemotePath(p))
}

func (p *Provider) closeJumpsLocked() {
	closeSSHClients(p.jumpConns)
	p.jumpConns = nil
}

// JumpConnectionCount reports how many jump connections are currently held
// open. It exists so tests can verify rollback and Close do not leak hops.
func (p *Provider) JumpConnectionCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.jumpConns)
}

func closeSSHClients(clients []*ssh.Client) {
	for i := len(clients) - 1; i >= 0; i-- {
		if clients[i] != nil {
			_ = clients[i].Close()
		}
	}
}

// dialClient opens the target connection directly or through ProxyJump. Jump
// connections are returned in outer-to-inner order so Close can unwind them.
func (p *Provider) dialClient(ctx context.Context, targetCfg *ssh.ClientConfig) (*ssh.Client, []*ssh.Client, error) {
	jumps, err := p.parseJumpHosts()
	if err != nil {
		return nil, nil, err
	}
	if len(jumps) == 0 {
		dialer := net.Dialer{Timeout: 10 * time.Second}
		rawConn, err := dialer.DialContext(ctx, "tcp", p.cfg.Addr)
		if err != nil {
			return nil, nil, err
		}
		cli, err := newSSHClient(rawConn, p.cfg.Addr, targetCfg)
		if err != nil {
			return nil, nil, err
		}
		return cli, nil, nil
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", jumps[0].Addr)
	if err != nil {
		return nil, nil, err
	}
	firstCfg, err := p.jumpClientConfig(jumps[0])
	if err != nil {
		rawConn.Close()
		return nil, nil, err
	}
	current, err := newSSHClient(rawConn, jumps[0].Addr, firstCfg)
	if err != nil {
		return nil, nil, err
	}
	opened := []*ssh.Client{current}
	fail := func(cause error) (*ssh.Client, []*ssh.Client, error) {
		closeSSHClients(opened)
		return nil, nil, cause
	}

	for i := 1; i < len(jumps); i++ {
		next := jumps[i]
		conn, err := current.Dial("tcp", next.Addr)
		if err != nil {
			return fail(err)
		}
		cfg, err := p.jumpClientConfig(next)
		if err != nil {
			_ = conn.Close()
			return fail(err)
		}
		client, err := newSSHClient(conn, next.Addr, cfg)
		if err != nil {
			_ = conn.Close()
			return fail(err)
		}
		opened = append(opened, client)
		current = client
	}

	conn, err := current.Dial("tcp", p.cfg.Addr)
	if err != nil {
		return fail(err)
	}
	target, err := newSSHClient(conn, p.cfg.Addr, targetCfg)
	if err != nil {
		_ = conn.Close()
		return fail(err)
	}
	return target, opened, nil
}

func newSSHClient(raw net.Conn, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	c, chans, reqs, err := ssh.NewClientConn(raw, addr, cfg)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

type jumpHost struct {
	Addr    string
	User    string
	KeyPath string
}

func (p *Provider) parseJumpHosts() ([]jumpHost, error) {
	spec := strings.TrimSpace(p.cfg.ProxyJump)
	if spec == "" || strings.EqualFold(spec, "none") {
		return nil, nil
	}
	var configHosts []SSHConfigHost
	parts := strings.Split(spec, ",")
	out := make([]jumpHost, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		user, addr := "", part
		keyPath := ""
		if at := strings.LastIndex(part, "@"); at >= 0 {
			user = strings.TrimSpace(part[:at])
			addr = strings.TrimSpace(part[at+1:])
		}
		alias := addr
		explicitPort := ""
		if host, port, ok := splitJumpAddress(addr); ok {
			alias = host
			explicitPort = port
			addr = net.JoinHostPort(strings.Trim(host, "[]"), port)
		}
		if !looksLikeNetworkAddress(alias) {
			if configHosts == nil {
				configHosts, _ = LoadDefaultSSHConfig()
			}
			if host, ok := FindSSHConfigHost(configHosts, alias); ok {
				hostName, hostPort := host.HostName, host.Port
				if explicitPort != "" {
					hostPort = explicitPort
					if h, _, err := net.SplitHostPort(hostName); err == nil {
						hostName = h
					}
				}
				hostAddr := HostAddress(hostName, hostPort)
				if hostAddr != "" {
					addr = hostAddr
				}
				if user == "" {
					user = host.User
				}
				keyPath = host.IdentityFile
			}
		}
		addr = normalizeSSHAddr(addr, "22")
		if user == "" {
			user = p.cfg.User
		}
		out = append(out, jumpHost{Addr: addr, User: user, KeyPath: keyPath})
	}
	return out, nil
}

func splitJumpAddress(addr string) (string, string, bool) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, "", false
	}
	return host, port, true
}

func looksLikeNetworkAddress(host string) bool {
	host = strings.Trim(host, "[]")
	if net.ParseIP(host) != nil {
		return true
	}
	return strings.Contains(host, ".")
}

// normalizeSSHAddr applies the OpenSSH default port without mistaking a bare
// IPv6 literal or a comma-separated value for host:port syntax.
func normalizeSSHAddr(addr, defaultPort string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return addr
	}
	// A comma-separated ProxyJump chain is expanded hop by hop; it is not a
	// host:port pair and must never receive a trailing default port here.
	if strings.Contains(addr, ",") {
		return addr
	}
	if strings.HasPrefix(addr, "[") {
		if host, port, err := net.SplitHostPort(addr); err == nil {
			return net.JoinHostPort(strings.Trim(host, "[]"), port)
		}
		if strings.HasSuffix(addr, "]") {
			return net.JoinHostPort(strings.Trim(addr, "[]"), defaultPort)
		}
		return addr
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	if net.ParseIP(addr) != nil {
		return net.JoinHostPort(addr, defaultPort)
	}
	return net.JoinHostPort(addr, defaultPort)
}

func (p *Provider) jumpClientConfig(jump jumpHost) (*ssh.ClientConfig, error) {
	authCfg := p.cfg
	if jump.KeyPath != "" {
		authCfg.KeyPath = jump.KeyPath
		authCfg.KeyPassphrase = ""
	}
	auths, err := buildAuthMethods(authCfg)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:    jump.User,
		Auth:    auths,
		Timeout: 10 * time.Second,
	}
	if p.cfg.HostKeyCallback != nil {
		cfg.HostKeyCallback = p.cfg.HostKeyCallback
	} else {
		cfg.HostKeyCallback, _, err = NewHostKeyCallback(p.cfg.KnownHostsPath, jump.Addr)
		if err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func detectDarwin(ctx context.Context, cli *ssh.Client) bool {
	if cli == nil || ctx.Err() != nil {
		return false
	}
	detectCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	type result struct {
		session *ssh.Session
		err     error
	}
	ch := make(chan result, 1)
	go func() {
		session, err := cli.NewSession()
		ch <- result{session: session, err: err}
	}()
	var session *ssh.Session
	select {
	case <-detectCtx.Done():
		// A server that never answers the session-channel open must not block
		// the provider connection; treat tag support as unavailable.
		go func() {
			if r := <-ch; r.session != nil {
				_ = r.session.Close()
			}
		}()
		return false
	case r := <-ch:
		if r.err != nil || r.session == nil {
			return false
		}
		session = r.session
	}
	defer session.Close()
	out, err := session.CombinedOutput("/usr/bin/uname -s")
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(string(out)), "darwin")
}

func buildAuthMethods(cfg Config) ([]ssh.AuthMethod, error) {
	var auths []ssh.AuthMethod
	var keyPassErr error
	if cfg.KeyPath != "" {
		kp := cfg.KeyPath
		if strings.HasPrefix(kp, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				kp = filepath.Join(home, kp[2:])
			}
		}
		if keyBytes, err := os.ReadFile(kp); err == nil {
			signer, err := parsePrivateKeySigner(cfg, kp, keyBytes)
			if err == nil && signer != nil {
				auths = append(auths, ssh.PublicKeys(signer))
			} else if err != nil {
				keyPassErr = err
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
	if len(auths) == 0 && keyPassErr != nil {
		return nil, keyPassErr
	}
	if len(auths) == 0 {
		return nil, errors.New("no SSH auth method configured (provide private key, password, or SSH_AUTH_SOCK)")
	}
	return auths, nil
}

func parsePrivateKeySigner(cfg Config, keyPath string, keyBytes []byte) (ssh.Signer, error) {
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err == nil {
		return signer, nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return nil, nil
	}
	if passphrase := strings.TrimSpace(cfg.KeyPassphrase); passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(cfg.KeyPassphrase))
		if err != nil {
			return nil, &KeyPassphraseInvalidError{KeyPath: keyPath, Host: cfg.Addr}
		}
		return signer, nil
	}
	if store := cfg.SecretStore; store != nil {
		if saved, err := secretLookup(store, KeyPassphraseService, SecretNameForKey(keyPath)); err == nil && saved != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(saved))
			if err == nil {
				return signer, nil
			}
			return nil, &KeyPassphraseInvalidError{KeyPath: keyPath, Host: cfg.Addr}
		}
	}
	return nil, &KeyPassphraseRequiredError{KeyPath: keyPath, Host: cfg.Addr}
}

// NeedsKeyPassphrase reports whether the configured private key is encrypted
// and no session passphrase is currently set. Saved keychain passphrases stay
// unread here so callers can decide whether to prompt.
func (p *Provider) NeedsKeyPassphrase() bool {
	p.mu.Lock()
	cfg := p.cfg
	p.mu.Unlock()
	if strings.TrimSpace(cfg.KeyPath) == "" || strings.TrimSpace(cfg.KeyPassphrase) != "" {
		return false
	}
	keyPath := cfg.KeyPath
	if strings.HasPrefix(keyPath, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			keyPath = filepath.Join(home, keyPath[2:])
		}
	}
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return false
	}
	if _, err := ssh.ParsePrivateKey(keyBytes); err == nil {
		return false
	} else {
		var missing *ssh.PassphraseMissingError
		return errors.As(err, &missing)
	}
}

func (p *Provider) ListDir(ctx context.Context, dirPath string) ([]provider.Entry, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return nil, err
	}
	clean := cleanRemotePath(dirPath)
	infos, err := cli.ReadDirContext(ctx, sftpTransportPath(clean))
	if err != nil {
		return nil, err
	}
	out := make([]provider.Entry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		full := path.Join(clean, name)
		if p.hostOS == "windows" {
			full = strings.ReplaceAll(full, "/", `\`)
		}
		ext := ""
		mt := "inode/directory"
		if !info.IsDir() {
			ext = strings.ToLower(path.Ext(name))
			mt = mimeForExt(ext)
		}
		var symlink string
		if info.Mode()&os.ModeSymlink != 0 {
			// The traversal only needs to know that the entry is a link.
			symlink = info.Name()
		}
		out = append(out, provider.Entry{
			HostID:   p.HostID(),
			Path:     full,
			Name:     name,
			Ext:      ext,
			IsDir:    info.IsDir(),
			Size:     info.Size(),
			Mode:     uint32(info.Mode().Perm()),
			ModTime:  info.ModTime(),
			MimeType: mt,
			IsHidden: strings.HasPrefix(name, "."),
			Symlink:  symlink,
		})
	}
	if p.native.Load() {
		paths := make([]string, len(out))
		for i := range out {
			paths[i] = out[i].Path
		}
		if tagsByPath, knownByPath, err := p.readDirectoryTags(paths); err == nil {
			for i := range out {
				out[i].NativeTags = tagsByPath[out[i].Path]
				out[i].NativeTagsKnown = knownByPath[out[i].Path]
			}
		}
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
	clean := cleanRemotePath(filePath)
	info, err := cli.Stat(sftpTransportPath(clean))
	if err != nil {
		return provider.Entry{}, err
	}
	name := strings.TrimRight(filepath.Base(strings.ReplaceAll(clean, `\`, "/")), "/")
	ext := ""
	mt := "inode/directory"
	if !info.IsDir() {
		ext = strings.ToLower(path.Ext(name))
		mt = mimeForExt(ext)
	}
	entry := provider.Entry{
		HostID:   p.HostID(),
		Path:     clean,
		Name:     name,
		Ext:      ext,
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		Mode:     uint32(info.Mode().Perm()),
		ModTime:  info.ModTime(),
		MimeType: mt,
		IsHidden: strings.HasPrefix(name, "."),
	}
	if p.native.Load() {
		if tags, tagErr := p.ReadNativeTags(ctx, clean); tagErr == nil {
			entry.NativeTags = tags
			entry.NativeTagsKnown = true
		}
	}
	return entry, nil
}

func (p *Provider) ReadNativeTags(ctx context.Context, filePath string) ([]provider.NativeTag, error) {
	if _, err := p.ensureClient(ctx); err != nil {
		return nil, err
	}
	if !p.native.Load() {
		return nil, errors.New("native tags are not supported on this SSH host")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	sshCli := p.sshConn
	p.mu.Unlock()
	if sshCli == nil {
		return nil, errors.New("SSH connection is not available")
	}
	command := fmt.Sprintf(
		`attrs=$(/usr/bin/xattr -- %s 2>&1) || { printf '%%s' "$attrs" >&2; exit 1; }; `+
			`printf '%%s\n' "$attrs" | /usr/bin/grep -Fqx %s || exit 0; `+
			`/usr/bin/xattr -px %s -- %s | /usr/bin/tr -d '\n'`,
		shellArg(filePath), shellArg(finderTagsXAttr), shellArg(finderTagsXAttr), shellArg(filePath),
	)
	session, err := sshCli.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	out, err := session.CombinedOutput(command)
	if err != nil {
		return nil, fmt.Errorf("read remote Finder tags: %s", strings.TrimSpace(string(out)))
	}
	return decodeRemoteTags(out)
}

func (p *Provider) WriteNativeTags(ctx context.Context, filePath string, tags []provider.NativeTag) error {
	if _, err := p.ensureClient(ctx); err != nil {
		return err
	}
	if !p.native.Load() {
		return errors.New("native tags are not supported on this SSH host")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	sshCli := p.sshConn
	p.mu.Unlock()
	if sshCli == nil {
		return errors.New("SSH connection is not available")
	}
	if err := nativetag.Validate(tags); err != nil {
		return err
	}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		return err
	}
	command := fmt.Sprintf(
		`/usr/bin/xattr -wx %s %s -- %s`,
		shellArg(finderTagsXAttr), shellArg(hex.EncodeToString(raw)), shellArg(filePath),
	)
	session, err := sshCli.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	if out, err := session.CombinedOutput(command); err != nil {
		return fmt.Errorf("write remote Finder tags: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func (p *Provider) readDirectoryTags(paths []string) (map[string][]provider.NativeTag, map[string]bool, error) {
	result := make(map[string][]provider.NativeTag, len(paths))
	known := make(map[string]bool, len(paths))
	if len(paths) == 0 {
		return result, known, nil
	}
	p.mu.Lock()
	cli := p.sshConn
	p.mu.Unlock()
	if cli == nil {
		return result, known, errors.New("SSH connection is not available")
	}
	for start := 0; start < len(paths); start += 64 {
		end := min(start+64, len(paths))
		var script strings.Builder
		script.WriteString(`i=0; `)
		for _, path := range paths[start:end] {
			fmt.Fprintf(&script,
				`if o=$(/usr/bin/xattr -px %s -- %s 2>/dev/null); then `+
					`printf '%%s\t1\t%%s\n' "$i" "$(printf '%%s' "$o" | /usr/bin/tr -d '\n')"; `+
					`elif listing=$(/usr/bin/xattr -l -- %s 2>/dev/null); then `+
					`if printf '%%s' "$listing" | /usr/bin/grep -Fq %s; then printf '%%s\t2\t\n' "$i"; else printf '%%s\t0\t\n' "$i"; fi; `+
					`else printf '%%s\t2\t\n' "$i"; fi; i=$((i+1)); `,
				shellArg(finderTagsXAttr), shellArg(path), shellArg(path), shellArg(finderTagsXAttr))
		}
		session, err := cli.NewSession()
		if err != nil {
			return result, known, err
		}
		out, runErr := session.Output(script.String())
		_ = session.Close()
		if runErr != nil {
			return result, known, runErr
		}
		for _, line := range strings.Split(string(out), "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) != 3 {
				continue
			}
			var idx int
			if _, err := fmt.Sscanf(parts[0], "%d", &idx); err != nil || idx < 0 || start+idx >= end {
				continue
			}
			path := paths[start+idx]
			switch parts[1] {
			case "0":
				known[path] = true
			case "1":
				tags, err := decodeRemoteTags([]byte(parts[2]))
				if err == nil {
					result[path] = tags
					known[path] = true
				}
			default:
				known[path] = false
			}
		}
	}
	return result, known, nil
}

func decodeRemoteTags(raw []byte) ([]provider.NativeTag, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil, nil
	}
	data, err := hex.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("decode remote Finder tag hex: %w", err)
	}
	return nativetag.Decode(data)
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
	f, err := cli.Open(sftpTransportPath(cleanRemotePath(filePath)))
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
	clean := cleanRemotePath(filePath)
	var previousTags []provider.NativeTag
	hadPreviousTags := false
	if !expectedModTime.IsZero() {
		if st, err := cli.Stat(sftpTransportPath(clean)); err == nil {
			if !st.ModTime().Truncate(time.Second).Equal(expectedModTime.Truncate(time.Second)) {
				return provider.ErrConflict
			}
			if p.native.Load() {
				tags, err := p.ReadNativeTags(ctx, clean)
				if err != nil {
					return fmt.Errorf("preserve remote Finder tags: %w", err)
				}
				previousTags = tags
				hadPreviousTags = true
			}
		}
	} else if p.native.Load() {
		if st, err := cli.Stat(sftpTransportPath(clean)); err == nil && !st.IsDir() {
			tags, err := p.ReadNativeTags(ctx, clean)
			if err != nil {
				return fmt.Errorf("preserve remote Finder tags: %w", err)
			}
			previousTags = tags
			hadPreviousTags = true
		}
	}
	transportPath := sftpTransportPath(clean)
	_ = cli.MkdirAll(path.Dir(transportPath))
	f, err := cli.Create(transportPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if hadPreviousTags {
		if err := p.WriteNativeTags(ctx, clean, previousTags); err != nil {
			return fmt.Errorf("restore remote Finder tags: %w", err)
		}
	}
	return nil
}

func (p *Provider) Mkdir(ctx context.Context, dirPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.MkdirAll(sftpTransportPath(cleanRemotePath(dirPath)))
}

func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.Rename(sftpTransportPath(cleanRemotePath(oldPath)), sftpTransportPath(cleanRemotePath(newPath)))
}

func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return copySSHPath(ctx, p, cli, sftpTransportPath(cleanRemotePath(srcPath)), sftpTransportPath(cleanRemotePath(dstPath)))
}

func copySSHPath(ctx context.Context, p *Provider, cli *sftp.Client, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := cli.Lstat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := cli.MkdirAll(dst); err != nil {
			return err
		}
		if p.native.Load() {
			tags, err := p.ReadNativeTags(ctx, src)
			if err != nil {
				return fmt.Errorf("read remote Finder tags: %w", err)
			}
			if err := p.WriteNativeTags(ctx, dst, tags); err != nil {
				return fmt.Errorf("copy remote Finder tags: %w", err)
			}
		}
		children, err := cli.ReadDir(src)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := copySSHPath(ctx, p, cli, path.Join(src, child.Name()), path.Join(dst, child.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	rc, _, err := p.OpenRead(ctx, src, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer rc.Close()
	if err := p.WriteFile(ctx, dst, rc, time.Time{}); err != nil {
		return err
	}
	if p.native.Load() {
		tags, err := p.ReadNativeTags(ctx, src)
		if err != nil {
			return fmt.Errorf("read remote Finder tags: %w", err)
		}
		if err := p.WriteNativeTags(ctx, dst, tags); err != nil {
			return fmt.Errorf("copy remote Finder tags: %w", err)
		}
	}
	return nil
}

func (p *Provider) MoveToTrash(ctx context.Context, filePath string) (string, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return "", err
	}
	trashDir := path.Join(p.HomeDir(), ".sonar-trash")
	_ = cli.MkdirAll(trashDir)
	dst := path.Join(trashDir, fmt.Sprintf("%s_%d", path.Base(filePath), time.Now().UnixNano()))
	if err := cli.Rename(sftpTransportPath(cleanRemotePath(filePath)), sftpTransportPath(dst)); err != nil {
		return "", err
	}
	return dst, nil
}

func (p *Provider) DeletePermanent(ctx context.Context, filePath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	return cli.RemoveAll(sftpTransportPath(cleanRemotePath(filePath)))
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

func shellArg(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
