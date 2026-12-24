package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Network host protocol identifiers. SSH and SFTP share the same provider and
// persisted kind so existing SSH hosts remain fully compatible.
const (
	NetworkProtocolSSH    = "ssh"
	NetworkProtocolSFTP   = "sftp"
	NetworkProtocolSMB    = "smb"
	NetworkProtocolWebDAV = "webdav"
)

// Network authentication method identifiers used by the host editor.
const (
	NetworkAuthPassword = "password"
	NetworkAuthKey      = "key"
	NetworkAuthToken    = "token"
)

// NetworkHost is the protocol-agnostic persisted model for a remote network
// host (SSH/SFTP, SMB, or WebDAV). It only contains non-secret connection
// fields; passwords, key passphrases, SMB domains, and bearer tokens live in
// the system keychain and are referenced through CredentialRef.
type NetworkHost struct {
	HostID        string `json:"hostId"`
	Protocol      string `json:"protocol"` // canonical: ssh (SSH/SFTP), smb, webdav
	Name          string `json:"name"`
	Address       string `json:"address"` // host[:port] for SSH/SMB, URL for WebDAV
	Port          int    `json:"port,omitempty"`
	RootDir       string `json:"rootDir,omitempty"`
	Share         string `json:"share,omitempty"`
	Username      string `json:"username,omitempty"`
	KeyPath       string `json:"keyPath,omitempty"`
	ProxyJump     string `json:"proxyJump,omitempty"`
	HostOS        string `json:"hostOS,omitempty"`
	AuthMethod    string `json:"authMethod,omitempty"`
	CredentialRef string `json:"credentialRef,omitempty"`
}

// NetworkCredentials holds the secret (and keychain-stored) fields for a
// network host. The value is serialized as a single keychain entry per host.
type NetworkCredentials struct {
	Password      string `json:"password,omitempty"`
	KeyPassphrase string `json:"keyPassphrase,omitempty"`
	Domain        string `json:"domain,omitempty"`
	BearerToken   string `json:"bearerToken,omitempty"`
}

// Empty reports whether no credential material is present.
func (c NetworkCredentials) Empty() bool {
	return c.Password == "" && c.KeyPassphrase == "" && c.Domain == "" && c.BearerToken == ""
}

// HasSecret reports whether the credentials contain at least one secret value.
func (c NetworkCredentials) HasSecret() bool {
	return c.Password != "" || c.KeyPassphrase != "" || c.BearerToken != ""
}

// NormalizeNetworkProtocol canonicalizes protocol aliases. SFTP is accepted as
// an alias for the shared SSH/SFTP provider kind.
func NormalizeNetworkProtocol(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case NetworkProtocolSFTP:
		return NetworkProtocolSSH
	default:
		return strings.ToLower(strings.TrimSpace(protocol))
	}
}

// Normalize trims user input and fills protocol defaults without touching any
// secret values. CredentialRef defaults to HostID when available.
func (h NetworkHost) Normalize() NetworkHost {
	h.HostID = strings.TrimSpace(h.HostID)
	h.Protocol = NormalizeNetworkProtocol(h.Protocol)
	h.Name = strings.TrimSpace(h.Name)
	h.Address = strings.TrimSpace(h.Address)
	h.RootDir = strings.TrimSpace(h.RootDir)
	h.Share = strings.TrimSpace(h.Share)
	h.Username = strings.TrimSpace(h.Username)
	h.KeyPath = strings.TrimSpace(h.KeyPath)
	h.ProxyJump = strings.TrimSpace(h.ProxyJump)
	h.HostOS = strings.TrimSpace(h.HostOS)
	h.AuthMethod = strings.ToLower(strings.TrimSpace(h.AuthMethod))
	if h.Name == "" {
		switch h.Protocol {
		case NetworkProtocolSMB:
			if h.Share != "" {
				h.Name = h.Share
			} else {
				h.Name = h.Address
			}
		default:
			h.Name = h.Address
		}
	}
	if h.AuthMethod == "" {
		switch h.Protocol {
		case NetworkProtocolSSH:
			if h.KeyPath != "" {
				h.AuthMethod = NetworkAuthKey
			} else {
				h.AuthMethod = NetworkAuthPassword
			}
		case NetworkProtocolWebDAV:
			h.AuthMethod = NetworkAuthPassword
		case NetworkProtocolSMB:
			h.AuthMethod = NetworkAuthPassword
		}
	}
	if h.CredentialRef == "" && h.HostID != "" {
		h.CredentialRef = h.HostID
	}
	return h
}

// Validate checks static protocol fields and returns actionable errors.
func (h NetworkHost) Validate() error {
	h = h.Normalize()
	if h.Port < 0 || h.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	switch h.Protocol {
	case "":
		return errors.New("host protocol is required")
	case NetworkProtocolSSH:
		if h.Address == "" {
			return errors.New("SSH address is required")
		}
		if h.Username == "" {
			return errors.New("SSH username is required")
		}
		if strings.ContainsAny(h.Address, "/\\\x00") {
			return errors.New("SSH address must be host or host:port")
		}
	case NetworkProtocolSMB:
		if h.Address == "" {
			return errors.New("SMB address is required")
		}
		if strings.Contains(h.Address, "://") {
			return errors.New("SMB address must be host or host:port")
		}
		if h.Share == "" {
			return errors.New("SMB share name is required")
		}
		if strings.ContainsAny(h.Share, "/\\\x00") {
			return errors.New("SMB share name must not contain path separators")
		}
		if containsParentTraversal(h.RootDir) {
			return errors.New("SMB root path must not contain '..'")
		}
	case NetworkProtocolWebDAV:
		if h.Address == "" {
			return errors.New("WebDAV URL is required")
		}
		u, err := url.Parse(h.Address)
		if err != nil || u.Host == "" || u.Hostname() == "" {
			return errors.New("WebDAV URL is invalid")
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return errors.New("WebDAV URL must start with http:// or https://")
		}
		if u.User != nil {
			return errors.New("WebDAV URL must not contain a username or password")
		}
		if containsParentTraversal(h.RootDir) {
			return errors.New("WebDAV root path must not contain '..'")
		}
	default:
		return fmt.Errorf("unsupported network host protocol %q", h.Protocol)
	}
	return nil
}

// ValidateNetworkCredentials checks credential fields required by the chosen
// protocol/auth method.
func ValidateNetworkCredentials(host NetworkHost, creds NetworkCredentials) error {
	host = host.Normalize()
	switch host.Protocol {
	case NetworkProtocolWebDAV:
		if host.AuthMethod == NetworkAuthToken && strings.TrimSpace(creds.BearerToken) == "" {
			return errors.New("WebDAV bearer token is required")
		}
	}
	return nil
}

func containsParentTraversal(root string) bool {
	if strings.ContainsRune(root, '\x00') {
		return true
	}
	slash := strings.ReplaceAll(strings.TrimSpace(root), "\\", "/")
	for _, segment := range strings.Split(slash, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

// SplitNetworkAddress splits host:port into host and port, applying
// defaultPort when the address does not include an explicit port.
func SplitNetworkAddress(addr string, defaultPort int) (string, int) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return "", defaultPort
	}
	if host, portText, err := net.SplitHostPort(trimmed); err == nil {
		if port, err := strconv.Atoi(portText); err == nil && port > 0 && port <= 65535 {
			return strings.Trim(host, "[]"), port
		}
		return strings.Trim(host, "[]"), defaultPort
	}
	return strings.Trim(trimmed, "[]"), defaultPort
}

// JoinNetworkAddress joins a host and optional port using host:port syntax.
func JoinNetworkAddress(addr string, port, defaultPort int) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(trimmed); err == nil {
		return trimmed
	}
	if port <= 0 {
		port = defaultPort
	}
	if port <= 0 {
		return trimmed
	}
	return net.JoinHostPort(strings.Trim(trimmed, "[]"), strconv.Itoa(port))
}

type legacySSHConfig struct {
	HostID    string `json:"hostId"`
	Name      string `json:"name"`
	Addr      string `json:"addr"`
	User      string `json:"user"`
	KeyPath   string `json:"keyPath,omitempty"`
	Password  string `json:"password,omitempty"`
	ProxyJump string `json:"proxyJump,omitempty"`
	RootDir   string `json:"rootDir,omitempty"`
	HostOS    string `json:"hostOS,omitempty"`
}

// MigrateLegacySSHConfig losslessly parses a persisted legacy sshprov.Config
// JSON blob into the unified network host model plus extracted credentials.
// Existing records do not need to be rewritten to keep working.
func MigrateLegacySSHConfig(data []byte) (NetworkHost, NetworkCredentials, error) {
	var legacy legacySSHConfig
	if err := json.Unmarshal(data, &legacy); err != nil {
		return NetworkHost{}, NetworkCredentials{}, fmt.Errorf("decode legacy SSH host config: %w", err)
	}
	if strings.TrimSpace(legacy.Addr) == "" {
		return NetworkHost{}, NetworkCredentials{}, errors.New("legacy SSH host config has no address")
	}
	address, port := SplitNetworkAddress(legacy.Addr, 22)
	host := NetworkHost{
		HostID:        legacy.HostID,
		Protocol:      NetworkProtocolSSH,
		Name:          legacy.Name,
		Address:       address,
		Port:          port,
		RootDir:       legacy.RootDir,
		Username:      legacy.User,
		KeyPath:       legacy.KeyPath,
		ProxyJump:     legacy.ProxyJump,
		HostOS:        legacy.HostOS,
		CredentialRef: legacy.HostID,
	}
	if host.KeyPath != "" {
		host.AuthMethod = NetworkAuthKey
	} else {
		host.AuthMethod = NetworkAuthPassword
	}
	host = host.Normalize()
	return host, NetworkCredentials{Password: legacy.Password}, nil
}
