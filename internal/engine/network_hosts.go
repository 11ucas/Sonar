package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	smbprov "github.com/11ucas/sonar/internal/provider/smb"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	webdavprov "github.com/11ucas/sonar/internal/provider/webdav"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

// NetworkCredentialService is the OS keychain service used for SMB/WebDAV
// credentials (password, SMB domain, and WebDAV bearer token). SSH keeps its
// existing legacy keychain service for backward compatibility.
const NetworkCredentialService = "Sonar Network Host Credentials"

// NetworkCredentialUpdate describes how UpdateNetworkHost applies optional
// credentials while preserving existing keychain values unless requested.
type NetworkCredentialUpdate struct {
	Mode        SecretUpdate
	Credentials config.NetworkCredentials
}

func protocolLabel(protocol string) string {
	switch config.NormalizeNetworkProtocol(protocol) {
	case config.NetworkProtocolSSH:
		return "SSH"
	case config.NetworkProtocolSMB:
		return "SMB"
	case config.NetworkProtocolWebDAV:
		return "WebDAV"
	default:
		return strings.ToUpper(strings.TrimSpace(protocol))
	}
}

func networkCredentialRef(host config.NetworkHost) string {
	if ref := strings.TrimSpace(host.CredentialRef); ref != "" {
		return ref
	}
	return strings.TrimSpace(host.HostID)
}

func normalizeCredentialsForHost(host config.NetworkHost, creds config.NetworkCredentials) config.NetworkCredentials {
	host = host.Normalize()
	switch host.Protocol {
	case config.NetworkProtocolSMB:
		creds.Domain = strings.TrimSpace(creds.Domain)
		creds.KeyPassphrase = ""
		creds.BearerToken = ""
	case config.NetworkProtocolWebDAV:
		creds.Domain = ""
		creds.KeyPassphrase = ""
		if host.AuthMethod == config.NetworkAuthToken {
			creds.Password = ""
		} else {
			creds.BearerToken = ""
		}
	case config.NetworkProtocolSSH:
		creds.Domain = ""
		creds.BearerToken = ""
	}
	return creds
}

func (e *Engine) setSessionNetworkCredentials(host config.NetworkHost, creds config.NetworkCredentials) {
	host = host.Normalize()
	ref := networkCredentialRef(host)
	hostID := strings.TrimSpace(host.HostID)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ref != "" {
		if e.sessionNetworkCreds == nil {
			e.sessionNetworkCreds = make(map[string]config.NetworkCredentials)
		}
		e.sessionNetworkCreds[ref] = creds
	}
	if hostID != "" {
		if e.sessionNetworkHosts == nil {
			e.sessionNetworkHosts = make(map[string]bool)
		}
		e.sessionNetworkHosts[hostID] = true
	}
}

func (e *Engine) clearSessionNetworkCredentials(host config.NetworkHost) {
	host = host.Normalize()
	ref := networkCredentialRef(host)
	hostID := strings.TrimSpace(host.HostID)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ref != "" {
		delete(e.sessionNetworkCreds, ref)
	}
	if hostID != "" {
		delete(e.sessionNetworkHosts, hostID)
	}
}

// NetworkCredentialsSessionOnly reports whether a network host's credentials
// are currently held only in session memory because the OS keychain was
// unavailable when they were saved.
func (e *Engine) NetworkCredentialsSessionOnly(hostID provider.HostID) bool {
	key := strings.TrimSpace(string(hostID))
	if key == "" {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.sessionNetworkHosts[key] {
		return true
	}
	_, ok := e.sessionNetworkCreds[key]
	return ok
}

// SetNetworkSecretStore overrides platform keychain access for network host
// credentials. Tests use this to keep the real host keychain untouched.
func (e *Engine) SetNetworkSecretStore(secretStore sshprov.SecretStore) {
	e.mu.Lock()
	e.sshSecretStore = secretStore
	e.mu.Unlock()
}

func (e *Engine) loadNetworkCredentials(host config.NetworkHost) (config.NetworkCredentials, error) {
	host = host.Normalize()
	ref := networkCredentialRef(host)
	if ref == "" {
		return config.NetworkCredentials{}, nil
	}
	e.mu.RLock()
	session, ok := e.sessionNetworkCreds[ref]
	e.mu.RUnlock()
	if ok {
		return session, nil
	}
	value, err := e.sshSecrets().Get(NetworkCredentialService, ref)
	if err != nil {
		if errors.Is(err, sshprov.ErrSecretNotFound) || errors.Is(err, keyring.ErrNotFound) {
			return config.NetworkCredentials{}, nil
		}
		return config.NetworkCredentials{}, fmt.Errorf("read %s credentials from system keychain: %w", protocolLabel(host.Protocol), err)
	}
	var creds config.NetworkCredentials
	if err := json.Unmarshal([]byte(value), &creds); err != nil {
		return config.NetworkCredentials{}, fmt.Errorf("decode %s credentials from system keychain: %w", protocolLabel(host.Protocol), err)
	}
	return normalizeCredentialsForHost(host, creds), nil
}

// saveNetworkCredentials persists credentials in the system keychain. When
// the keychain is unavailable it stores them in session memory instead and
// reports sessionOnly=true so the UI can explain the downgrade.
func (e *Engine) saveNetworkCredentials(host config.NetworkHost, creds config.NetworkCredentials) (sessionOnly bool, err error) {
	host = host.Normalize()
	ref := networkCredentialRef(host)
	if ref == "" {
		return false, fmt.Errorf("%s host ID is required", protocolLabel(host.Protocol))
	}
	if creds.Empty() {
		e.clearSessionNetworkCredentials(host)
		delErr := e.sshSecrets().Delete(NetworkCredentialService, ref)
		if delErr != nil && !errors.Is(delErr, sshprov.ErrSecretNotFound) && !errors.Is(delErr, keyring.ErrNotFound) {
			return false, fmt.Errorf("remove %s credentials from system keychain: %w", protocolLabel(host.Protocol), delErr)
		}
		return false, nil
	}
	data, err := json.Marshal(creds)
	if err != nil {
		return false, fmt.Errorf("encode %s credentials: %w", protocolLabel(host.Protocol), err)
	}
	if err := e.sshSecrets().Set(NetworkCredentialService, ref, string(data)); err != nil {
		e.setSessionNetworkCredentials(host, creds)
		return true, nil
	}
	e.mu.Lock()
	delete(e.sessionNetworkCreds, ref)
	delete(e.sessionNetworkHosts, strings.TrimSpace(host.HostID))
	e.mu.Unlock()
	return false, nil
}

func (e *Engine) deleteNetworkCredentials(host config.NetworkHost) error {
	host = host.Normalize()
	ref := networkCredentialRef(host)
	e.clearSessionNetworkCredentials(host)
	if ref == "" {
		return nil
	}
	err := e.sshSecrets().Delete(NetworkCredentialService, ref)
	if err != nil && !errors.Is(err, sshprov.ErrSecretNotFound) && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("remove %s credentials from system keychain: %w", protocolLabel(host.Protocol), err)
	}
	return nil
}

func (e *Engine) restoreNetworkCredentials(host config.NetworkHost, old config.NetworkCredentials, oldSessionOnly bool) {
	if oldSessionOnly {
		if old.Empty() {
			e.clearSessionNetworkCredentials(host)
		} else {
			e.setSessionNetworkCredentials(host, old)
		}
		return
	}
	if old.Empty() {
		_ = e.deleteNetworkCredentials(host)
		return
	}
	_, _ = e.saveNetworkCredentials(host, old)
}

func (e *Engine) restoreNetworkHost(_ context.Context, record store.HostRecord) {
	host, embedded, err := parseNetworkHostRecord(record)
	if err != nil {
		return
	}
	host.HostID = record.ID
	if strings.TrimSpace(host.Name) == "" {
		host.Name = record.Name
	}
	host = host.Normalize()
	if host.Protocol != config.NetworkProtocolSMB && host.Protocol != config.NetworkProtocolWebDAV {
		return
	}
	creds, err := e.loadNetworkCredentials(host)
	if err != nil {
		return
	}
	if creds.Empty() && !embedded.Empty() {
		creds = embedded
	}
	creds = normalizeCredentialsForHost(host, creds)
	var p provider.FileProvider
	switch host.Protocol {
	case config.NetworkProtocolSMB:
		cfg := networkHostToSMBConfig(host, creds)
		if err := smbprov.ValidateConfig(cfg); err != nil {
			return
		}
		p = smbprov.New(cfg)
	case config.NetworkProtocolWebDAV:
		cfg := networkHostToWebDAVConfig(host, creds)
		p = webdavprov.New(cfg)
	default:
		return
	}
	e.Registry.Register(p)
}

func mapNetworkHostConnectError(protocol string, err error) error {
	if err == nil {
		return nil
	}
	label := protocolLabel(protocol)
	switch {
	case errors.Is(err, webdavprov.ErrTLSCertificate):
		return fmt.Errorf("%s TLS certificate is not trusted: %w", label, err)
	case errors.Is(err, webdavprov.ErrInvalidURL):
		return fmt.Errorf("%s URL is invalid: %w", label, err)
	case errors.Is(err, webdavprov.ErrPathEscape):
		return fmt.Errorf("%s root path is invalid: %w", label, err)
	case errors.Is(err, provider.ErrHostAccessDenied):
		return fmt.Errorf("%s authentication failed, check the username, password, domain, or token: %w", label, err)
	case errors.Is(err, provider.ErrHostOffline):
		return fmt.Errorf("%s host is unreachable: %w", label, err)
	default:
		return err
	}
}

func networkHostFromSMBConfig(cfg smbprov.Config, hostID, name string) config.NetworkHost {
	if hostID == "" {
		hostID = cfg.HostID
	}
	if name == "" {
		name = cfg.Name
	}
	host := config.NetworkHost{
		HostID:     hostID,
		Protocol:   config.NetworkProtocolSMB,
		Name:       name,
		Address:    cfg.Addr,
		Port:       cfg.Port,
		RootDir:    cfg.Root,
		Share:      cfg.Share,
		Username:   cfg.Username,
		AuthMethod: config.NetworkAuthPassword,
	}
	if hostID != "" {
		host.CredentialRef = hostID
	}
	return host.Normalize()
}

func networkHostFromWebDAVConfig(cfg webdavprov.Config, hostID, name string) config.NetworkHost {
	if hostID == "" {
		hostID = cfg.HostID
	}
	if name == "" {
		name = cfg.Name
	}
	authMethod := config.NetworkAuthPassword
	if strings.TrimSpace(cfg.BearerToken) != "" {
		authMethod = config.NetworkAuthToken
	}
	host := config.NetworkHost{
		HostID:     hostID,
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       name,
		Address:    cfg.URL,
		RootDir:    cfg.Root,
		Username:   cfg.Username,
		AuthMethod: authMethod,
	}
	if hostID != "" {
		host.CredentialRef = hostID
	}
	return host.Normalize()
}

func networkHostFromSSHConfig(cfg sshprov.Config) config.NetworkHost {
	address, port := config.SplitNetworkAddress(cfg.Addr, 22)
	host := config.NetworkHost{
		HostID:    cfg.HostID,
		Protocol:  config.NetworkProtocolSSH,
		Name:      cfg.Name,
		Address:   address,
		Port:      port,
		RootDir:   cfg.RootDir,
		Username:  cfg.User,
		KeyPath:   cfg.KeyPath,
		ProxyJump: cfg.ProxyJump,
		HostOS:    cfg.HostOS,
	}
	if host.KeyPath != "" {
		host.AuthMethod = config.NetworkAuthKey
	} else {
		host.AuthMethod = config.NetworkAuthPassword
	}
	if host.HostID != "" {
		host.CredentialRef = host.HostID
	}
	return host.Normalize()
}

func networkHostFromActiveProvider(p provider.FileProvider) (config.NetworkHost, bool) {
	switch value := p.(type) {
	case *smbprov.Provider:
		cfg := value.Config()
		return networkHostFromSMBConfig(cfg, cfg.HostID, cfg.Name), true
	case *webdavprov.Provider:
		cfg := value.Config()
		return networkHostFromWebDAVConfig(cfg, cfg.HostID, cfg.Name), true
	case *sshprov.Provider:
		cfg := value.Config()
		return networkHostFromSSHConfig(cfg), true
	default:
		return config.NetworkHost{}, false
	}
}

func parseNetworkHostRecord(record store.HostRecord) (config.NetworkHost, config.NetworkCredentials, error) {
	var host config.NetworkHost
	if err := json.Unmarshal([]byte(record.ConfigJSON), &host); err == nil && strings.TrimSpace(host.Protocol) != "" {
		host.HostID = record.ID
		if strings.TrimSpace(host.Name) == "" {
			host.Name = record.Name
		}
		return host.Normalize(), config.NetworkCredentials{}, nil
	}
	switch record.Kind {
	case "smb":
		var cfg smbprov.Config
		if err := json.Unmarshal([]byte(record.ConfigJSON), &cfg); err != nil {
			return config.NetworkHost{}, config.NetworkCredentials{}, fmt.Errorf("decode SMB host config: %w", err)
		}
		host = networkHostFromSMBConfig(cfg, record.ID, record.Name)
		return host, config.NetworkCredentials{Password: cfg.Password, Domain: cfg.Domain}, nil
	case "webdav":
		var cfg webdavprov.Config
		if err := json.Unmarshal([]byte(record.ConfigJSON), &cfg); err != nil {
			return config.NetworkHost{}, config.NetworkCredentials{}, fmt.Errorf("decode WebDAV host config: %w", err)
		}
		host = networkHostFromWebDAVConfig(cfg, record.ID, record.Name)
		return host, config.NetworkCredentials{Password: cfg.Password, BearerToken: cfg.BearerToken}, nil
	case "ssh":
		host, creds, err := config.MigrateLegacySSHConfig([]byte(record.ConfigJSON))
		if err != nil {
			return config.NetworkHost{}, config.NetworkCredentials{}, err
		}
		host.HostID = record.ID
		if strings.TrimSpace(host.Name) == "" {
			host.Name = record.Name
		}
		host = host.Normalize()
		return host, creds, nil
	default:
		return config.NetworkHost{}, config.NetworkCredentials{}, fmt.Errorf("host %s is not a network host", record.ID)
	}
}

func networkHostToSSHConfig(host config.NetworkHost, creds config.NetworkCredentials) sshprov.Config {
	return sshprov.Config{
		HostID:    host.HostID,
		Name:      host.Name,
		Addr:      config.JoinNetworkAddress(host.Address, host.Port, 22),
		User:      host.Username,
		KeyPath:   host.KeyPath,
		Password:  creds.Password,
		ProxyJump: host.ProxyJump,
		RootDir:   host.RootDir,
		HostOS:    host.HostOS,
	}
}

func networkHostToSMBConfig(host config.NetworkHost, creds config.NetworkCredentials) smbprov.Config {
	return smbprov.Config{
		HostID:   host.HostID,
		Name:     host.Name,
		Addr:     strings.TrimSpace(host.Address),
		Port:     host.Port,
		Share:    host.Share,
		Root:     host.RootDir,
		Domain:   creds.Domain,
		Username: host.Username,
		Password: creds.Password,
	}
}

func networkHostToWebDAVConfig(host config.NetworkHost, creds config.NetworkCredentials) webdavprov.Config {
	cfg := webdavprov.Config{
		HostID:   host.HostID,
		Name:     host.Name,
		URL:      strings.TrimSpace(host.Address),
		Username: host.Username,
		Root:     host.RootDir,
	}
	if host.AuthMethod == config.NetworkAuthToken {
		cfg.BearerToken = creds.BearerToken
	} else {
		cfg.Password = creds.Password
	}
	return cfg
}

func networkHostEndpoint(host config.NetworkHost) string {
	host = host.Normalize()
	if host.Protocol == config.NetworkProtocolSSH {
		return config.JoinNetworkAddress(host.Address, host.Port, 22)
	}
	return host.Address
}

func networkHostLocation(host config.NetworkHost) string {
	host = host.Normalize()
	switch host.Protocol {
	case config.NetworkProtocolSSH:
		addr := config.JoinNetworkAddress(host.Address, host.Port, 22)
		if host.Username != "" {
			return host.Username + "@" + addr
		}
		return addr
	case config.NetworkProtocolSMB:
		addr := strings.TrimSpace(host.Address)
		if host.Port > 0 && host.Port != 445 {
			addr = config.JoinNetworkAddress(addr, host.Port, 445)
		}
		if host.Share != "" {
			addr = strings.TrimRight(addr, "/") + "/" + host.Share
		}
		if host.RootDir != "" && host.RootDir != "/" {
			addr = strings.TrimRight(addr, "/") + "/" + strings.Trim(host.RootDir, "/")
		}
		return addr
	case config.NetworkProtocolWebDAV:
		return strings.TrimSpace(host.Address)
	default:
		return strings.TrimSpace(host.Address)
	}
}

func networkHostNeedsCredentials(host config.NetworkHost, creds config.NetworkCredentials) bool {
	host = host.Normalize()
	switch host.Protocol {
	case config.NetworkProtocolSMB:
		return strings.TrimSpace(host.Username) != "" && creds.Password == ""
	case config.NetworkProtocolWebDAV:
		if host.AuthMethod == config.NetworkAuthToken {
			return creds.BearerToken == ""
		}
		return strings.TrimSpace(host.Username) != "" && creds.Password == "" && creds.BearerToken == ""
	default:
		return false
	}
}

func sameNetworkHostConnection(left, right config.NetworkHost) bool {
	left = left.Normalize()
	right = right.Normalize()
	return left.Protocol == right.Protocol &&
		left.Address == right.Address &&
		left.Port == right.Port &&
		left.RootDir == right.RootDir &&
		left.Share == right.Share &&
		left.Username == right.Username &&
		left.KeyPath == right.KeyPath &&
		left.ProxyJump == right.ProxyJump &&
		left.AuthMethod == right.AuthMethod
}

func closeNetworkProvider(p provider.FileProvider) {
	switch value := p.(type) {
	case *smbprov.Provider:
		_ = value.Close()
	case *sshprov.Provider:
		_ = value.Close()
	}
}

// AddNetworkHost validates, connects, registers, and persists an SSH/SFTP,
// SMB, or WebDAV host using the unified network host model. Credentials are
// stored in the system keychain; when unavailable they fall back to session
// memory and NetworkCredentialsSessionOnly reports the downgrade.
func (e *Engine) AddNetworkHost(ctx context.Context, host config.NetworkHost, creds config.NetworkCredentials) (provider.FileProvider, error) {
	host = host.Normalize()
	if host.HostID == "" {
		host.HostID = host.Protocol + "-" + rand.Text()
		host = host.Normalize()
	}
	if err := host.Validate(); err != nil {
		return nil, err
	}
	if host.Protocol == config.NetworkProtocolSSH {
		sshCfg := networkHostToSSHConfig(host, creds)
		sshCfg.KeyPassphrase = creds.KeyPassphrase
		return e.AddSSHHost(ctx, sshCfg)
	}
	creds = normalizeCredentialsForHost(host, creds)
	if err := config.ValidateNetworkCredentials(host, creds); err != nil {
		return nil, err
	}

	var p provider.FileProvider
	switch host.Protocol {
	case config.NetworkProtocolSMB:
		cfg := networkHostToSMBConfig(host, creds)
		if err := smbprov.ValidateConfig(cfg); err != nil {
			return nil, err
		}
		sp := smbprov.New(cfg)
		if err := sp.Connect(ctx); err != nil {
			return nil, mapNetworkHostConnectError(host.Protocol, err)
		}
		p = sp
	case config.NetworkProtocolWebDAV:
		cfg := networkHostToWebDAVConfig(host, creds)
		sp := webdavprov.New(cfg)
		if err := sp.Connect(ctx); err != nil {
			return nil, mapNetworkHostConnectError(host.Protocol, err)
		}
		p = sp
	default:
		return nil, fmt.Errorf("unsupported network host protocol %q", host.Protocol)
	}

	sessionOnly := false
	if !creds.Empty() {
		var err error
		sessionOnly, err = e.saveNetworkCredentials(host, creds)
		if err != nil {
			closeNetworkProvider(p)
			return nil, err
		}
	}
	configJSON, err := json.Marshal(host)
	if err != nil {
		if !sessionOnly && !creds.Empty() {
			_ = e.deleteNetworkCredentials(host)
		} else {
			e.clearSessionNetworkCredentials(host)
		}
		closeNetworkProvider(p)
		return nil, err
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:         host.HostID,
		Name:       host.Name,
		Kind:       host.Protocol,
		Endpoint:   networkHostEndpoint(host),
		LastSeenAt: time.Now().Unix(),
		ConfigJSON: string(configJSON),
	}); err != nil {
		if !sessionOnly && !creds.Empty() {
			_ = e.deleteNetworkCredentials(host)
		} else {
			e.clearSessionNetworkCredentials(host)
		}
		closeNetworkProvider(p)
		return nil, err
	}
	e.Registry.Register(p)
	e.ClearHostFavorites(p.HostID())
	e.notifyHostChange(HostChangeAdded, p.HostID())
	return p, nil
}

// AddSMBHost adds an SMB host using the legacy provider Config shape.
func (e *Engine) AddSMBHost(ctx context.Context, cfg smbprov.Config) (*smbprov.Provider, error) {
	host := networkHostFromSMBConfig(cfg, "", "")
	p, err := e.AddNetworkHost(ctx, host, config.NetworkCredentials{Password: cfg.Password, Domain: cfg.Domain})
	if err != nil {
		return nil, err
	}
	sp, ok := p.(*smbprov.Provider)
	if !ok {
		return nil, fmt.Errorf("unexpected SMB provider type")
	}
	return sp, nil
}

// AddWebDAVHost adds a WebDAV host using the provider Config shape.
func (e *Engine) AddWebDAVHost(ctx context.Context, cfg webdavprov.Config) (*webdavprov.Provider, error) {
	host := networkHostFromWebDAVConfig(cfg, "", "")
	p, err := e.AddNetworkHost(ctx, host, config.NetworkCredentials{Password: cfg.Password, BearerToken: cfg.BearerToken})
	if err != nil {
		return nil, err
	}
	sp, ok := p.(*webdavprov.Provider)
	if !ok {
		return nil, fmt.Errorf("unexpected WebDAV provider type")
	}
	return sp, nil
}

// UpdateNetworkHost edits an existing network host. SecretKeep preserves saved
// secrets while updating non-secret fields such as SMB domain; SecretReplace
// replaces credentials atomically; SecretClear removes saved secrets.
func (e *Engine) UpdateNetworkHost(ctx context.Context, hostID provider.HostID, host config.NetworkHost, update NetworkCredentialUpdate) (provider.FileProvider, error) {
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return nil, err
	}
	active := e.activeProvider(hostID)
	var current config.NetworkHost
	var embedded config.NetworkCredentials
	if hasRecord {
		current, embedded, err = parseNetworkHostRecord(record)
		if err != nil {
			if active == nil {
				return nil, err
			}
			current = config.NetworkHost{}
			embedded = config.NetworkCredentials{}
		}
	}
	if active != nil && (current.Protocol == "" || !hasRecord) {
		if activeHost, ok := networkHostFromActiveProvider(active); ok {
			current = activeHost
		}
	}
	if current.Protocol == "" {
		return nil, fmt.Errorf("unknown network host %s", hostID)
	}
	current.HostID = string(hostID)
	if strings.TrimSpace(current.Name) == "" {
		current.Name = record.Name
	}
	current = current.Normalize()

	requestedProtocol := config.NormalizeNetworkProtocol(host.Protocol)
	if requestedProtocol == "" {
		requestedProtocol = current.Protocol
	}
	if requestedProtocol != current.Protocol {
		return nil, fmt.Errorf("cannot change host protocol from %s to %s", current.Protocol, requestedProtocol)
	}
	host.Protocol = requestedProtocol
	host.HostID = string(hostID)
	if strings.TrimSpace(host.CredentialRef) == "" {
		host.CredentialRef = current.CredentialRef
		if host.CredentialRef == "" {
			host.CredentialRef = string(hostID)
		}
	}
	next := host.Normalize()
	if strings.TrimSpace(next.Name) == "" {
		next.Name = current.Name
	}
	next = next.Normalize()

	currentCreds := embedded
	loadedCreds, loadErr := e.loadNetworkCredentials(current)
	if loadErr == nil {
		if !loadedCreds.Empty() {
			currentCreds = loadedCreds
		}
	} else if update.Mode == SecretKeep {
		return nil, loadErr
	}
	currentCreds = normalizeCredentialsForHost(current, currentCreds)

	if next.Protocol == config.NetworkProtocolSSH {
		if err := next.Validate(); err != nil {
			return nil, err
		}
		sshCfg := networkHostToSSHConfig(next, config.NetworkCredentials{})
		switch update.Mode {
		case SecretKeep:
		case SecretReplace:
			sshCfg.Password = update.Credentials.Password
		case SecretClear:
		default:
			return nil, fmt.Errorf("invalid SSH password update")
		}
		sshCfg.KeyPassphrase = update.Credentials.KeyPassphrase
		return e.UpdateSSHHost(ctx, hostID, sshCfg, update.Mode)
	}

	if err := next.Validate(); err != nil {
		return nil, err
	}
	var nextCreds config.NetworkCredentials
	switch update.Mode {
	case SecretKeep:
		nextCreds = currentCreds
		nextCreds.Domain = update.Credentials.Domain
	case SecretReplace:
		nextCreds = update.Credentials
	case SecretClear:
		nextCreds = config.NetworkCredentials{Domain: update.Credentials.Domain}
	default:
		return nil, fmt.Errorf("invalid network credential update")
	}
	nextCreds = normalizeCredentialsForHost(next, nextCreds)
	if err := config.ValidateNetworkCredentials(next, nextCreds); err != nil {
		return nil, err
	}
	oldSessionOnly := e.NetworkCredentialsSessionOnly(hostID)
	credsChanged := nextCreds != currentCreds

	var candidate provider.FileProvider
	connectionChanged := !sameNetworkHostConnection(current, next) || credsChanged || update.Mode != SecretKeep
	switch next.Protocol {
	case config.NetworkProtocolSMB:
		cfg := networkHostToSMBConfig(next, nextCreds)
		if err := smbprov.ValidateConfig(cfg); err != nil {
			return nil, err
		}
		sp := smbprov.New(cfg)
		if connectionChanged {
			if err := sp.Connect(ctx); err != nil {
				return nil, mapNetworkHostConnectError(next.Protocol, err)
			}
		} else if active != nil && active.Online() {
			_ = sp.Connect(ctx)
		}
		candidate = sp
	case config.NetworkProtocolWebDAV:
		cfg := networkHostToWebDAVConfig(next, nextCreds)
		sp := webdavprov.New(cfg)
		if connectionChanged {
			if err := sp.Connect(ctx); err != nil {
				return nil, mapNetworkHostConnectError(next.Protocol, err)
			}
		} else if active != nil && active.Online() {
			_ = sp.Connect(ctx)
		}
		candidate = sp
	default:
		return nil, fmt.Errorf("unsupported network host protocol %q", next.Protocol)
	}

	credentialsMutated := update.Mode != SecretKeep || credsChanged
	if credentialsMutated {
		if nextCreds.Empty() {
			if err := e.deleteNetworkCredentials(next); err != nil && !oldSessionOnly {
				closeNetworkProvider(candidate)
				return nil, err
			}
		} else {
			if _, err := e.saveNetworkCredentials(next, nextCreds); err != nil {
				closeNetworkProvider(candidate)
				return nil, err
			}
		}
	}

	configJSON, err := json.Marshal(next)
	if err != nil {
		if credentialsMutated {
			e.restoreNetworkCredentials(next, currentCreds, oldSessionOnly)
		}
		closeNetworkProvider(candidate)
		return nil, err
	}
	lastSeen := record.LastSeenAt
	if candidate.Online() || lastSeen == 0 {
		lastSeen = time.Now().Unix()
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:         string(hostID),
		Name:       next.Name,
		Kind:       next.Protocol,
		Endpoint:   networkHostEndpoint(next),
		LastSeenAt: lastSeen,
		ConfigJSON: string(configJSON),
	}); err != nil {
		if credentialsMutated {
			e.restoreNetworkCredentials(next, currentCreds, oldSessionOnly)
		}
		closeNetworkProvider(candidate)
		return nil, err
	}
	rootChanged := false
	switch next.Protocol {
	case config.NetworkProtocolSMB:
		rootChanged = strings.Trim(strings.TrimSpace(current.RootDir), "/") != strings.Trim(strings.TrimSpace(next.RootDir), "/") ||
			strings.TrimSpace(current.Share) != strings.TrimSpace(next.Share)
	case config.NetworkProtocolWebDAV:
		rootChanged = path.Clean(remoteOrDefault(current.RootDir, "/")) != path.Clean(remoteOrDefault(next.RootDir, "/"))
	}
	if rootChanged {
		e.ClearHostFavorites(hostID)
	}
	if active != nil {
		closeNetworkProvider(active)
	}
	e.Registry.Register(candidate)
	e.notifyHostChange(HostChangeUpdated, hostID)
	return candidate, nil
}

func remoteOrDefault(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

// GetNetworkHost returns the unified configuration and credentials for a
// network host (SSH/SFTP, SMB, or WebDAV). Callers must treat the returned
// credentials as secrets.
func (e *Engine) GetNetworkHost(ctx context.Context, hostID provider.HostID) (config.NetworkHost, config.NetworkCredentials, error) {
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return config.NetworkHost{}, config.NetworkCredentials{}, err
	}
	active := e.activeProvider(hostID)
	var host config.NetworkHost
	var embedded config.NetworkCredentials
	if hasRecord {
		host, embedded, err = parseNetworkHostRecord(record)
		if err != nil {
			if active == nil {
				return config.NetworkHost{}, config.NetworkCredentials{}, err
			}
			host = config.NetworkHost{}
			embedded = config.NetworkCredentials{}
		}
	}
	if active != nil && host.Protocol == "" {
		if activeHost, ok := networkHostFromActiveProvider(active); ok {
			host = activeHost
		}
	}
	if host.Protocol == "" {
		return config.NetworkHost{}, config.NetworkCredentials{}, fmt.Errorf("unknown network host %s", hostID)
	}
	host.HostID = string(hostID)
	if hasRecord && strings.TrimSpace(host.Name) == "" {
		host.Name = record.Name
	}
	host = host.Normalize()
	switch host.Protocol {
	case config.NetworkProtocolSSH:
		password := e.loadSSHPassword(string(hostID))
		if password == "" {
			password = embedded.Password
		}
		creds := config.NetworkCredentials{Password: password}
		if host.KeyPath != "" {
			if value, err := e.sshSecrets().Get(sshprov.KeyPassphraseService, sshprov.SecretNameForKey(host.KeyPath)); err == nil {
				creds.KeyPassphrase = value
			}
		}
		return host, creds, nil
	case config.NetworkProtocolSMB, config.NetworkProtocolWebDAV:
		creds, err := e.loadNetworkCredentials(host)
		if err != nil {
			return host, config.NetworkCredentials{}, err
		}
		if creds.Empty() && !embedded.Empty() {
			creds = embedded
		}
		return host, normalizeCredentialsForHost(host, creds), nil
	default:
		return host, config.NetworkCredentials{}, fmt.Errorf("unsupported network host protocol %q", host.Protocol)
	}
}
