package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	smbprov "github.com/11ucas/sonar/internal/provider/smb"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	webdavprov "github.com/11ucas/sonar/internal/provider/webdav"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

const (
	HostChangeAdded   = "added"
	HostChangeUpdated = "updated"
	HostChangeRemoved = "removed"
	HostChangePath    = "path"
)

// HostDevice is the persisted or in-memory device view shown by Settings.
type HostDevice struct {
	ID               provider.HostID
	Name             string
	Kind             string
	Badge            string
	Location         string
	HomeDir          string
	Online           bool
	Persisted        bool
	SessionOnly      bool
	NeedsCredentials bool
	Editable         bool
	Path             provider.ConnectionPath
}

// HostEditState contains non-secret fields needed to populate the shared host editor.
type HostEditState struct {
	Device                HostDevice
	Daemon                *remote.DaemonConfig
	SSH                   *sshprov.Config
	S3                    *s3prov.Config
	Network               *config.NetworkHost
	NetworkDomain         string
	HasSSHPassword        bool
	HasS3Credentials      bool
	HasNetworkPassword    bool
	HasNetworkBearerToken bool
}

// HostChange is emitted after a successful host add, update, or removal.
type HostChange struct {
	Kind   string
	HostID provider.HostID
}

// SecretUpdate describes how an edit should apply an optional saved password.
type SecretUpdate int

const (
	SecretKeep SecretUpdate = iota
	SecretReplace
	SecretClear
)

// ListHostDevices merges persisted hosts with active providers. Persisted hosts remain visible
// when they could not be restored, and session-only S3 providers remain editable.
func (e *Engine) ListHostDevices(ctx context.Context) ([]HostDevice, error) {
	records := make(map[string]store.HostRecord)
	if e.Store != nil {
		hosts, err := e.Store.ListHosts(ctx)
		if err != nil {
			return nil, err
		}
		for _, host := range hosts {
			records[host.ID] = host
		}
	}

	active := make(map[provider.HostID]provider.FileProvider)
	if e.Registry != nil {
		for _, host := range e.Registry.Hosts() {
			if p, ok := e.Registry.Get(host.ID); ok {
				active[host.ID] = p
			}
		}
	}

	out := make([]HostDevice, 0, len(records)+len(active))
	seen := make(map[string]bool, len(records)+len(active))
	for id, p := range active {
		record, persisted := records[string(id)]
		seen[string(id)] = true
		device := HostDevice{
			ID:        id,
			Name:      p.DisplayName(),
			Kind:      p.Kind(),
			HomeDir:   p.HomeDir(),
			Online:    p.Online(),
			Persisted: persisted,
			Editable:  id != provider.LocalHostID,
		}
		if bp, ok := p.(provider.BadgeProvider); ok {
			device.Badge = bp.Badge()
		}
		if pp, ok := p.(provider.ConnectionPathProvider); ok {
			device.Path = pp.ConnectionPath()
		}
		if persisted {
			device.Location = hostRecordLocation(record)
		} else {
			device.Location = providerLocation(p)
		}
		if s3p, ok := p.(*s3prov.Provider); ok {
			device.SessionOnly = s3p.SessionOnly
		}
		out = append(out, device)
	}
	for id, record := range records {
		if seen[id] {
			continue
		}
		device := HostDevice{
			ID:        provider.HostID(id),
			Name:      record.Name,
			Kind:      record.Kind,
			Location:  hostRecordLocation(record),
			Persisted: true,
			Editable:  true,
		}
		if record.Kind == "s3" {
			var cfg s3prov.Config
			if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil {
				device.Badge = s3prov.BadgeLabel(cfg.Provider, cfg.Endpoint)
				if cfg.Manual {
					creds, err := e.loadS3Credentials(id)
					device.NeedsCredentials = err != nil || creds == nil ||
						strings.TrimSpace(creds.AccessKey) == "" || strings.TrimSpace(creds.SecretKey) == ""
				}
			} else {
				device.Badge = s3prov.BadgeLabel("", record.Endpoint)
			}
		}
		if record.Kind == "smb" || record.Kind == "webdav" {
			if host, embedded, parseErr := parseNetworkHostRecord(record); parseErr == nil {
				host.HostID = id
				host = host.Normalize()
				device.Location = networkHostLocation(host)
				device.Badge = protocolLabel(host.Protocol)
				creds, err := e.loadNetworkCredentials(host)
				if err == nil && creds.Empty() && !embedded.Empty() {
					creds = embedded
				}
				if err != nil || networkHostNeedsCredentials(host, creds) {
					device.NeedsCredentials = true
				}
			}
		}
		out = append(out, device)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ID == provider.LocalHostID {
			return out[j].ID != provider.LocalHostID
		}
		if out[j].ID == provider.LocalHostID {
			return false
		}
		left := strings.ToLower(hostDeviceSortName(out[i]))
		right := strings.ToLower(hostDeviceSortName(out[j]))
		if left != right {
			return left < right
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func hostDeviceSortName(device HostDevice) string {
	if strings.TrimSpace(device.Name) != "" {
		return device.Name
	}
	return string(device.ID)
}

func providerLocation(p provider.FileProvider) string {
	switch value := p.(type) {
	case *remote.DaemonProvider:
		return value.Config().Endpoint
	case *sshprov.Provider:
		cfg := value.Config()
		return sshLocation(cfg)
	case *smbprov.Provider:
		cfg := value.Config()
		return networkHostLocation(networkHostFromSMBConfig(cfg, cfg.HostID, cfg.Name))
	case *webdavprov.Provider:
		cfg := value.Config()
		return networkHostLocation(networkHostFromWebDAVConfig(cfg, cfg.HostID, cfg.Name))
	case *s3prov.Provider:
		return s3Location(value.Config())
	default:
		return p.HomeDir()
	}
}

func hostRecordLocation(record store.HostRecord) string {
	switch record.Kind {
	case "daemon":
		var cfg remote.DaemonConfig
		if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil && strings.TrimSpace(cfg.Endpoint) != "" {
			return cfg.Endpoint
		}
		return record.Endpoint
	case "ssh":
		var cfg sshprov.Config
		if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil && strings.TrimSpace(cfg.Addr) != "" {
			return sshLocation(cfg)
		}
		return record.Endpoint
	case "s3":
		var cfg s3prov.Config
		if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil && strings.TrimSpace(cfg.Bucket) != "" {
			return s3Location(cfg)
		}
		return record.Endpoint
	case "smb", "webdav":
		if host, _, err := parseNetworkHostRecord(record); err == nil {
			return networkHostLocation(host)
		}
		return record.Endpoint
	default:
		return record.Endpoint
	}
}

func sshLocation(cfg sshprov.Config) string {
	address := strings.TrimSpace(cfg.Addr)
	if address == "" {
		return ""
	}
	if strings.TrimSpace(cfg.User) != "" {
		return strings.TrimSpace(cfg.User) + "@" + address
	}
	return address
}

func s3Location(cfg s3prov.Config) string {
	bucket := strings.TrimSpace(cfg.Bucket)
	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if bucket == "" {
		return s3prov.EffectiveEndpoint(cfg)
	}
	if prefix == "" {
		return bucket
	}
	return bucket + "/" + prefix
}

// GetHostEditState returns typed, non-secret configuration for one remote host.
func (e *Engine) GetHostEditState(ctx context.Context, hostID provider.HostID) (HostEditState, error) {
	devices, err := e.ListHostDevices(ctx)
	if err != nil {
		return HostEditState{}, err
	}
	var device HostDevice
	found := false
	for _, candidate := range devices {
		if candidate.ID == hostID {
			device = candidate
			found = true
			break
		}
	}
	if !found {
		return HostEditState{}, fmt.Errorf("unknown host %s", hostID)
	}
	if !device.Editable {
		return HostEditState{}, fmt.Errorf("local host cannot be edited")
	}

	var active provider.FileProvider
	if e.Registry != nil {
		active, _ = e.Registry.Get(hostID)
	}
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return HostEditState{}, err
	}

	state := HostEditState{Device: device}
	switch device.Kind {
	case "daemon":
		var cfg remote.DaemonConfig
		if dp, ok := active.(*remote.DaemonProvider); ok {
			cfg = dp.Config()
		} else if hasRecord {
			_ = json.Unmarshal([]byte(record.ConfigJSON), &cfg)
			cfg.HostID = record.ID
			cfg.Name = record.Name
			if cfg.Endpoint == "" {
				cfg.Endpoint = record.Endpoint
			}
			if cfg.Fingerprint == "" {
				cfg.Fingerprint = record.Fingerprint
			}
		}
		cfg.HostID = string(hostID)
		if cfg.Name == "" {
			cfg.Name = device.Name
		}
		state.Daemon = &cfg
	case "ssh":
		var cfg sshprov.Config
		if sp, ok := active.(*sshprov.Provider); ok {
			cfg = sp.Config()
		} else if hasRecord {
			_ = json.Unmarshal([]byte(record.ConfigJSON), &cfg)
			cfg.HostID = record.ID
			cfg.Name = record.Name
			if cfg.Addr == "" {
				cfg.Addr = record.Endpoint
			}
		}
		cfg.HostID = string(hostID)
		if cfg.Name == "" {
			cfg.Name = device.Name
		}
		if strings.TrimSpace(cfg.Password) != "" || e.loadSSHPassword(string(hostID)) != "" {
			state.HasSSHPassword = true
		}
		cfg.Password = ""
		state.SSH = &cfg
	case "s3":
		var cfg s3prov.Config
		if sp, ok := active.(*s3prov.Provider); ok {
			cfg = sp.Config()
		} else if hasRecord {
			_ = json.Unmarshal([]byte(record.ConfigJSON), &cfg)
			cfg.ID = record.ID
			cfg.Name = record.Name
		}
		cfg.ID = string(hostID)
		if cfg.Name == "" {
			cfg.Name = device.Name
		}
		if cfg.Manual {
			if creds, _ := e.loadS3Credentials(string(hostID)); creds != nil {
				state.HasS3Credentials = true
			}
		}
		state.S3 = &cfg
	case "smb", "webdav":
		var host config.NetworkHost
		var embedded config.NetworkCredentials
		parsed := false
		if hasRecord {
			parsedHost, parsedCreds, err := parseNetworkHostRecord(record)
			if err == nil && (parsedHost.Protocol == config.NetworkProtocolSMB || parsedHost.Protocol == config.NetworkProtocolWebDAV) {
				host = parsedHost
				embedded = parsedCreds
				parsed = true
			}
		}
		if !parsed && active != nil {
			if activeHost, ok := networkHostFromActiveProvider(active); ok &&
				(activeHost.Protocol == config.NetworkProtocolSMB || activeHost.Protocol == config.NetworkProtocolWebDAV) {
				host = activeHost
				parsed = true
			}
		}
		if !parsed {
			return HostEditState{}, fmt.Errorf("decode %s host config", device.Kind)
		}
		host.HostID = string(hostID)
		if strings.TrimSpace(host.Name) == "" {
			host.Name = device.Name
		}
		host = host.Normalize()
		creds, err := e.loadNetworkCredentials(host)
		if err != nil {
			return HostEditState{}, err
		}
		if creds.Empty() && !embedded.Empty() {
			creds = embedded
		}
		creds = normalizeCredentialsForHost(host, creds)
		state.Network = &host
		state.NetworkDomain = creds.Domain
		state.HasNetworkPassword = creds.Password != ""
		state.HasNetworkBearerToken = creds.BearerToken != ""
	default:
		return HostEditState{}, fmt.Errorf("unsupported host kind %q", device.Kind)
	}
	return state, nil
}

func (e *Engine) findHostRecord(ctx context.Context, hostID provider.HostID) (store.HostRecord, bool, error) {
	if e.Store == nil {
		return store.HostRecord{}, false, nil
	}
	hosts, err := e.Store.ListHosts(ctx)
	if err != nil {
		return store.HostRecord{}, false, err
	}
	for _, host := range hosts {
		if host.ID == string(hostID) {
			return host, true, nil
		}
	}
	return store.HostRecord{}, false, nil
}

// UpdateDaemonHost renames a daemon or verifies a new endpoint against the original pinned identity.
func (e *Engine) UpdateDaemonHost(ctx context.Context, hostID provider.HostID, name, endpoint string) (*remote.DaemonProvider, error) {
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var current remote.DaemonConfig
	if dp, ok := e.activeProvider(hostID).(*remote.DaemonProvider); ok {
		current = dp.Config()
	} else if hasRecord {
		_ = json.Unmarshal([]byte(record.ConfigJSON), &current)
		current.HostID = record.ID
		current.Name = record.Name
		if current.Endpoint == "" {
			current.Endpoint = record.Endpoint
		}
		if current.Fingerprint == "" {
			current.Fingerprint = record.Fingerprint
		}
	} else {
		return nil, fmt.Errorf("unknown daemon host %s", hostID)
	}

	name = strings.TrimSpace(name)
	endpoint = strings.TrimSpace(endpoint)
	if name == "" {
		name = strings.TrimSpace(current.Name)
		if name == "" {
			name = current.Endpoint
		}
	}
	if e.Identity == nil {
		return nil, fmt.Errorf("daemon identity is unavailable")
	}

	next := current
	next.HostID = string(hostID)
	next.Name = name
	if current.IsRelay() {
		if endpoint != "" && normalizeDaemonEndpoint(endpoint) != normalizeDaemonEndpoint(current.Endpoint) {
			return nil, fmt.Errorf("Sonar Connect URLs are fixed; remove and re-pair to use a different URL")
		}
		token, err := connectivity.LoadClientToken(e.identityDir, string(hostID))
		if err != nil {
			return nil, fmt.Errorf("load Sonar Connect credentials: %w", err)
		}
		next.IdentityDir = e.identityDir
		candidate, err := remote.NewDaemonProviderWithToken(next, e.Identity, token.Token)
		if err != nil {
			return nil, err
		}
		e.registerDaemonPathHook(candidate)
		if existing, ok := e.activeProvider(hostID).(*remote.DaemonProvider); ok {
			candidate.SetOnline(existing.Online())
		}
		configJSON, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		if err := e.Store.UpsertHost(ctx, store.HostRecord{
			ID:          string(hostID),
			Name:        name,
			Kind:        "daemon",
			Endpoint:    next.Endpoint,
			Fingerprint: next.Fingerprint,
			LastSeenAt:  record.LastSeenAt,
			ConfigJSON:  string(configJSON),
		}); err != nil {
			return nil, err
		}
		e.Registry.Register(candidate)
		e.notifyHostChange(HostChangeUpdated, hostID)
		return candidate, nil
	}
	if endpoint == "" {
		return nil, fmt.Errorf("daemon endpoint is required")
	}
	next.Endpoint = endpoint
	connectionChanged := normalizeDaemonEndpoint(current.Endpoint) != normalizeDaemonEndpoint(endpoint)
	existing, _ := e.activeProvider(hostID).(*remote.DaemonProvider)
	candidate := remote.NewDaemonProvider(next, e.Identity)
	if existing != nil {
		candidate.SetOnline(existing.Online())
	}
	if connectionChanged {
		if _, err := candidate.Ping(ctx); err != nil {
			return nil, err
		}
		next = candidate.Config()
	}
	next.HostID = string(hostID)
	next.Name = name

	configJSON, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	lastSeen := record.LastSeenAt
	if connectionChanged || lastSeen == 0 {
		lastSeen = time.Now().Unix()
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:          string(hostID),
		Name:        name,
		Kind:        "daemon",
		Endpoint:    next.Endpoint,
		Fingerprint: next.Fingerprint,
		LastSeenAt:  lastSeen,
		ConfigJSON:  string(configJSON),
	}); err != nil {
		return nil, err
	}
	if connectionChanged || existing != nil {
		e.Registry.Register(candidate)
	}
	e.notifyHostChange(HostChangeUpdated, hostID)
	return candidate, nil
}

func normalizeDaemonEndpoint(endpoint string) string {
	return strings.TrimRight(strings.TrimSpace(endpoint), "/")
}

// UpdateSSHHost applies an SSH edit while retaining an omitted saved password when requested.
func (e *Engine) UpdateSSHHost(ctx context.Context, hostID provider.HostID, cfg sshprov.Config, password SecretUpdate) (*sshprov.Provider, error) {
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var current sshprov.Config
	if sp, ok := e.activeProvider(hostID).(*sshprov.Provider); ok {
		current = sp.Config()
	} else if hasRecord {
		_ = json.Unmarshal([]byte(record.ConfigJSON), &current)
		current.HostID = record.ID
		current.Name = record.Name
		if current.Addr == "" {
			current.Addr = record.Endpoint
		}
	} else {
		return nil, fmt.Errorf("unknown SSH host %s", hostID)
	}

	cfg.HostID = string(hostID)
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Addr = strings.TrimSpace(cfg.Addr)
	cfg.User = strings.TrimSpace(cfg.User)
	cfg.KeyPath = strings.TrimSpace(cfg.KeyPath)
	cfg.ProxyJump = strings.TrimSpace(cfg.ProxyJump)
	cfg.RootDir = strings.TrimSpace(cfg.RootDir)
	if strings.TrimSpace(cfg.HostOS) == "" {
		cfg.HostOS = current.HostOS
	}
	if cfg.Addr == "" {
		return nil, fmt.Errorf("SSH address is required")
	}
	if cfg.User == "" {
		return nil, fmt.Errorf("SSH username is required")
	}
	if cfg.Name == "" {
		cfg.Name = cfg.Addr
	}
	var passwordUpdate *string
	switch password {
	case SecretKeep:
		cfg.Password = ""
	case SecretClear:
		cfg.Password = ""
		empty := ""
		passwordUpdate = &empty
	case SecretReplace:
		value := cfg.Password
		passwordUpdate = &value
	default:
		return nil, fmt.Errorf("invalid SSH password update")
	}
	if password != SecretReplace {
		cfg.Password = e.loadSSHPassword(string(hostID))
	}
	oldRoot := strings.TrimSpace(current.RootDir)
	oldProvider, _ := e.activeProvider(hostID).(*sshprov.Provider)
	if oldRoot == "" && oldProvider != nil {
		oldRoot = strings.TrimSpace(oldProvider.HomeDir())
	}
	cfg.SecretStore = e.sshSecrets()
	if strings.TrimSpace(cfg.KeyPassphrase) == "" && oldProvider != nil {
		cfg.KeyPassphrase = oldProvider.SessionPassphrase()
	}
	oldNormalized := sshprov.NormalizedConfig(current)
	candidate := sshprov.New(cfg)
	newNormalized := sshprov.NormalizedConfig(cfg)
	connectionChanged := oldNormalized.Addr != newNormalized.Addr ||
		oldNormalized.User != newNormalized.User ||
		oldNormalized.KeyPath != newNormalized.KeyPath ||
		oldNormalized.ProxyJump != newNormalized.ProxyJump ||
		oldNormalized.RootDir != newNormalized.RootDir ||
		password != SecretKeep
	if connectionChanged {
		if err := candidate.Connect(ctx); err != nil {
			return nil, err
		}
	} else if oldProvider != nil && oldProvider.Online() {
		_ = candidate.Connect(ctx)
	}
	saved := candidate.Config()
	if saved.RootDir == "" && candidate.Online() && candidate.HomeDir() != "/" {
		saved.RootDir = candidate.HomeDir()
	}
	newRoot := strings.TrimSpace(saved.RootDir)
	rootChanged := oldRoot != "" && newRoot != "" && path.Clean(oldRoot) != path.Clean(newRoot)

	lastSeen := record.LastSeenAt
	if candidate.Online() || lastSeen == 0 {
		lastSeen = time.Now().Unix()
	}
	record.LastSeenAt = lastSeen
	if err := e.persistSSHConfig(ctx, record, saved, passwordUpdate); err != nil {
		_ = candidate.Close()
		return nil, err
	}
	if rootChanged {
		e.ClearHostFavorites(hostID)
	}
	if oldProvider != nil {
		_ = oldProvider.Close()
	}
	e.Registry.Register(candidate)
	e.notifyHostChange(HostChangeUpdated, hostID)
	return candidate, nil
}

// TrustSSHHostKey persists a first-seen SSH host key. Callers retry the
// original connection afterwards; that retry keeps structured host-key errors
// intact if another key changed in the meantime.
func (e *Engine) TrustSSHHostKey(knownHostsPath, addr, authorizedKeyLine string) error {
	key, err := sshprov.ParseAuthorizedKeyLine(authorizedKeyLine)
	if err != nil {
		return fmt.Errorf("parse SSH host key: %w", err)
	}
	if err := sshprov.TrustHostKey(knownHostsPath, addr, key); err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	return nil
}

// ReplaceSSHHostKey replaces a conflicting host key after explicit user
// confirmation. It removes every old entry for the address atomically.
func (e *Engine) ReplaceSSHHostKey(knownHostsPath, addr, authorizedKeyLine string) error {
	key, err := sshprov.ParseAuthorizedKeyLine(authorizedKeyLine)
	if err != nil {
		return fmt.Errorf("parse SSH host key: %w", err)
	}
	if err := sshprov.ReplaceHostKey(knownHostsPath, addr, key); err != nil {
		return fmt.Errorf("replace known_hosts entry: %w", err)
	}
	return nil
}

// UpdateS3Host applies an S3 edit atomically. Nil credentials preserve the saved set; an omitted
// session token on a replacement means the replacement has no session token.
func (e *Engine) UpdateS3Host(ctx context.Context, hostID provider.HostID, cfg s3prov.Config, creds *s3prov.Credentials) (*s3prov.Provider, error) {
	record, hasRecord, err := e.findHostRecord(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var current s3prov.Config
	var oldProvider *s3prov.Provider
	if active, ok := e.activeProvider(hostID).(*s3prov.Provider); ok {
		oldProvider = active
		current = oldProvider.Config()
	} else if hasRecord {
		_ = json.Unmarshal([]byte(record.ConfigJSON), &current)
		current.ID = record.ID
		current.Name = record.Name
	} else {
		return nil, fmt.Errorf("unknown S3 host %s", hostID)
	}

	cfg.ID = string(hostID)
	cfg.Provider = strings.TrimSpace(cfg.Provider)
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Prefix = strings.TrimSpace(cfg.Prefix)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Profile = strings.TrimSpace(cfg.Profile)
	if cfg.Name == "" {
		cfg.Name = cfg.Bucket
	}

	oldCreds, _ := e.loadS3Credentials(string(hostID))
	credentialsChanged := false
	selectedCreds := oldCreds
	if cfg.Manual {
		if creds != nil {
			copyCreds := *creds
			selectedCreds = &copyCreds
			credentialsChanged = true
		}
		if selectedCreds == nil {
			return nil, fmt.Errorf("S3 access key and secret key are required")
		}
	} else {
		selectedCreds = nil
	}

	candidate, err := s3prov.New(ctx, cfg, selectedCreds)
	if err != nil {
		return nil, err
	}
	saved := candidate.Config()
	rootChanged := strings.TrimSpace(current.Bucket) != strings.TrimSpace(saved.Bucket) ||
		strings.Trim(current.Prefix, "/") != strings.Trim(saved.Prefix, "/")
	connectionChanged := !sameS3ConnectionConfig(current, saved) || credentialsChanged
	oldOnline := oldProvider != nil && oldProvider.Online()
	if connectionChanged {
		if err := candidate.Connect(ctx); err != nil {
			return nil, err
		}
	} else if oldOnline {
		_ = candidate.Connect(ctx)
	}

	oldSessionOnly := oldProvider != nil && oldProvider.SessionOnly
	credentialMutated := false
	if saved.Manual && (credentialsChanged || oldSessionOnly) {
		value, err := json.Marshal(selectedCreds)
		if err != nil {
			return nil, err
		}
		if err := keyring.Set(s3CredentialService, string(hostID), string(value)); err != nil {
			return nil, fmt.Errorf("store S3 credentials: %w", err)
		}
		credentialMutated = true
	} else if !saved.Manual {
		if err := deleteS3Credential(string(hostID)); err != nil {
			return nil, err
		}
		credentialMutated = !oldSessionOnly
	}

	configJSON, err := json.Marshal(saved)
	if err != nil {
		e.rollbackS3Credentials(string(hostID), oldCreds, credentialMutated, oldSessionOnly)
		return nil, err
	}
	lastSeen := record.LastSeenAt
	if candidate.Online() || lastSeen == 0 {
		lastSeen = time.Now().Unix()
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:         string(hostID),
		Name:       saved.Name,
		Kind:       "s3",
		Endpoint:   candidate.EffectiveEndpoint(),
		LastSeenAt: lastSeen,
		ConfigJSON: string(configJSON),
	}); err != nil {
		e.rollbackS3Credentials(string(hostID), oldCreds, credentialMutated, oldSessionOnly)
		return nil, err
	}

	e.clearSessionS3Credentials(string(hostID))
	if rootChanged {
		e.ClearHostFavorites(hostID)
	}
	candidate.SessionOnly = false
	e.Registry.Register(candidate)
	e.notifyHostChange(HostChangeUpdated, hostID)
	return candidate, nil
}

func sameS3ConnectionConfig(left, right s3prov.Config) bool {
	return s3prov.ResolveProvider(left.Provider, left.Endpoint) == s3prov.ResolveProvider(right.Provider, right.Endpoint) &&
		left.Bucket == right.Bucket &&
		strings.Trim(left.Prefix, "/") == strings.Trim(right.Prefix, "/") &&
		left.Region == right.Region &&
		s3prov.EffectiveEndpoint(left) == s3prov.EffectiveEndpoint(right) &&
		left.Profile == right.Profile &&
		left.Manual == right.Manual &&
		left.PathStyle == right.PathStyle
}

func (e *Engine) rollbackS3Credentials(id string, old *s3prov.Credentials, mutated, oldSessionOnly bool) {
	if !mutated {
		return
	}
	if oldSessionOnly {
		_ = keyring.Delete(s3CredentialService, id)
		return
	}
	if old == nil {
		_ = keyring.Delete(s3CredentialService, id)
		return
	}
	value, err := json.Marshal(old)
	if err == nil {
		_ = keyring.Set(s3CredentialService, id, string(value))
	}
}

func (e *Engine) activeProvider(hostID provider.HostID) provider.FileProvider {
	if e.Registry == nil {
		return nil
	}
	p, _ := e.Registry.Get(hostID)
	return p
}

func (e *Engine) loadS3Credentials(hostID string) (*s3prov.Credentials, error) {
	e.mu.RLock()
	session, ok := e.sessionS3Creds[hostID]
	e.mu.RUnlock()
	if ok {
		copyCreds := session
		return &copyCreds, nil
	}
	value, err := keyring.Get(s3CredentialService, hostID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var creds s3prov.Credentials
	if err := json.Unmarshal([]byte(value), &creds); err != nil {
		return nil, err
	}
	return &creds, nil
}

func (e *Engine) setSessionS3Credentials(hostID string, creds s3prov.Credentials) {
	e.mu.Lock()
	if e.sessionS3Creds == nil {
		e.sessionS3Creds = make(map[string]s3prov.Credentials)
	}
	e.sessionS3Creds[hostID] = creds
	e.mu.Unlock()
}

func (e *Engine) clearSessionS3Credentials(hostID string) {
	e.mu.Lock()
	delete(e.sessionS3Creds, hostID)
	e.mu.Unlock()
}

// AddOnHostChange registers a host lifecycle listener and returns an unsubscribe function.
func (e *Engine) AddOnHostChange(fn func(HostChange)) func() {
	if fn == nil {
		return func() {}
	}
	e.mu.Lock()
	if e.hostChangeHooks == nil {
		e.hostChangeHooks = make(map[uint64]func(HostChange))
	}
	e.nextListenerID++
	id := e.nextListenerID
	e.hostChangeHooks[id] = fn
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.hostChangeHooks, id)
		e.mu.Unlock()
	}
}

func (e *Engine) notifyHostChange(kind string, hostID provider.HostID) {
	e.mu.RLock()
	callbacks := make([]func(HostChange), 0, len(e.hostChangeHooks))
	for _, callback := range e.hostChangeHooks {
		if callback != nil {
			callbacks = append(callbacks, callback)
		}
	}
	e.mu.RUnlock()
	change := HostChange{Kind: kind, HostID: hostID}
	for _, callback := range callbacks {
		callback(change)
	}
}
