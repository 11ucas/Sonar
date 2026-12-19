package locations

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// NetworkErrorKind classifies network location failures so the UI can show a
// clear, localized message without exposing raw command output.
type NetworkErrorKind string

const (
	NetworkErrEmptyAddress        NetworkErrorKind = "empty_address"
	NetworkErrUnsupportedProtocol NetworkErrorKind = "unsupported_protocol"
	NetworkErrMissingHost         NetworkErrorKind = "missing_host"
	NetworkErrMissingShare        NetworkErrorKind = "missing_share"
	NetworkErrEmbeddedPassword    NetworkErrorKind = "embedded_password"
	NetworkErrInvalidAddress      NetworkErrorKind = "invalid_address"
	NetworkErrInvalidDrive        NetworkErrorKind = "invalid_drive"
	NetworkErrInvalidUNC          NetworkErrorKind = "invalid_unc"
	NetworkErrAuthFailed          NetworkErrorKind = "auth_failed"
	NetworkErrUnreachable         NetworkErrorKind = "unreachable"
	NetworkErrNotFound            NetworkErrorKind = "not_found"
	NetworkErrPermission          NetworkErrorKind = "permission"
	NetworkErrTimeout             NetworkErrorKind = "timeout"
	NetworkErrCanceled            NetworkErrorKind = "canceled"
	NetworkErrCredentialConflict  NetworkErrorKind = "credential_conflict"
	NetworkErrDriveInUse          NetworkErrorKind = "drive_in_use"
	NetworkErrUnsupportedPlatform NetworkErrorKind = "unsupported_platform"
	NetworkErrUnknown             NetworkErrorKind = "unknown"
)

// NetworkError is a classified network location error.
type NetworkError struct {
	Kind   NetworkErrorKind
	Detail string
	Err    error
}

func (e *NetworkError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail != "" {
		return e.Detail
	}
	return string(e.Kind)
}

func (e *NetworkError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NetworkErrorKindOf returns the classified kind for err, or NetworkErrUnknown.
func NetworkErrorKindOf(err error) NetworkErrorKind {
	if err == nil {
		return ""
	}
	var ne *NetworkError
	if errors.As(err, &ne) && ne.Kind != "" {
		return ne.Kind
	}
	return NetworkErrUnknown
}

// MountProtocol identifies a macOS network filesystem protocol.
type MountProtocol string

const (
	ProtocolSMB    MountProtocol = "smb"
	ProtocolAFP    MountProtocol = "afp"
	ProtocolNFS    MountProtocol = "nfs"
	ProtocolWebDAV MountProtocol = "webdav"
)

// ServerTarget is a validated, normalized remote server location.
type ServerTarget struct {
	Protocol MountProtocol
	Host     string
	Port     string
	Share    string // path without a leading slash
	Scheme   string // WebDAV transport: "http" or "https"
	User     string // optional username parsed from the address
}

// HostPort formats the host with optional port and IPv6 brackets.
func (t ServerTarget) HostPort() string {
	host := t.Host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if t.Port != "" {
		host += ":" + t.Port
	}
	return host
}

// DisplayURL formats the target without credentials for UI and status messages.
func (t ServerTarget) DisplayURL() string {
	scheme := string(t.Protocol)
	if t.Protocol == ProtocolWebDAV {
		scheme = t.Scheme
		if scheme == "" {
			scheme = "https"
		}
	}
	p := strings.TrimPrefix(t.Share, "/")
	if p == "" {
		return scheme + "://" + t.HostPort()
	}
	return scheme + "://" + t.HostPort() + "/" + p
}

// DisplayName returns the share/volume/file share name used for mount points.
func (t ServerTarget) DisplayName() string {
	trimmed := strings.Trim(strings.TrimSpace(t.Share), "/")
	if trimmed != "" {
		parts := strings.Split(trimmed, "/")
		if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
			return last
		}
	}
	return t.Host
}

// ParseServerAddress parses a macOS Connect to Server address. Bare host/share
// input defaults to SMB; supported schemes are smb/cifs, afp, nfs, webdav,
// webdavs/davs, http and https.
func ParseServerAddress(raw string) (ServerTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrEmptyAddress}
	}
	if strings.ContainsAny(trimmed, "\x00\r\n\t") {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}

	normalized := trimmed
	if strings.HasPrefix(normalized, "\\\\") {
		// Accept Windows UNC-like input for SMB shares.
		normalized = "smb:" + strings.ReplaceAll(normalized, "\\", "/")
	}
	lower := strings.ToLower(normalized)
	if !strings.Contains(lower, "://") {
		if strings.HasPrefix(lower, "//") {
			normalized = "smb:" + normalized
		} else {
			normalized = "smb://" + strings.ReplaceAll(normalized, "\\", "/")
		}
	}

	u, err := url.Parse(normalized)
	if err != nil {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress, Detail: err.Error(), Err: err}
	}
	if u.Opaque != "" {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}

	protocol, scheme, ok := protocolFromScheme(strings.ToLower(u.Scheme))
	if !ok {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrUnsupportedProtocol, Detail: strings.ToLower(u.Scheme)}
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}

	host := u.Hostname()
	if host == "" {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrMissingHost}
	}
	if !validNetworkHost(host) {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
		}
	}

	var embeddedUser string
	if u.User != nil {
		embeddedUser = u.User.Username()
		if _, hasPass := u.User.Password(); hasPass {
			return ServerTarget{}, &NetworkError{Kind: NetworkErrEmbeddedPassword}
		}
	}

	share := strings.TrimPrefix(u.Path, "/")
	share = strings.TrimSuffix(share, "/")
	for _, seg := range strings.Split(share, "/") {
		if seg == "." || seg == ".." {
			return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
		}
	}
	if share == "" && protocol != ProtocolWebDAV {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrMissingShare}
	}
	if (protocol == ProtocolSMB || protocol == ProtocolAFP) && strings.Contains(share, "/") {
		return ServerTarget{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}

	return ServerTarget{
		Protocol: protocol,
		Host:     host,
		Port:     port,
		Share:    share,
		Scheme:   scheme,
		User:     embeddedUser,
	}, nil
}

func protocolFromScheme(scheme string) (MountProtocol, string, bool) {
	switch scheme {
	case "smb", "cifs":
		return ProtocolSMB, "smb", true
	case "afp":
		return ProtocolAFP, "afp", true
	case "nfs":
		return ProtocolNFS, "nfs", true
	case "webdav", "dav":
		return ProtocolWebDAV, "http", true
	case "webdavs", "davs":
		return ProtocolWebDAV, "https", true
	case "http":
		return ProtocolWebDAV, "http", true
	case "https":
		return ProtocolWebDAV, "https", true
	default:
		return "", "", false
	}
}

func validNetworkHost(host string) bool {
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_':
		default:
			return false
		}
	}
	if strings.HasPrefix(host, ".") || strings.HasPrefix(host, "-") {
		return false
	}
	return true
}

// NetworkCredentialAccount builds the Keychain account key for a server target.
// It never includes a password.
func NetworkCredentialAccount(target ServerTarget, username string) string {
	user := strings.TrimSpace(username)
	if user == "" {
		user = strings.TrimSpace(target.User)
	}
	host := strings.ToLower(strings.TrimSpace(target.Host))
	hostPort := host
	if target.Port != "" {
		hostPort += ":" + target.Port
	}
	share := strings.Trim(strings.TrimSpace(target.Share), "/")
	return "network|" + string(target.Protocol) + "://" + hostPort + "/" + share + "|" + user
}

// NormalizeWindowsDriveLetter validates and normalizes a Windows drive letter
// ("z", "Z:", "Z:\") to "Z:".
func NormalizeWindowsDriveLetter(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, "\\/")
	s = strings.ToUpper(s)
	if len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z' {
		s += ":"
	}
	if len(s) != 2 || s[1] != ':' || s[0] < 'A' || s[0] > 'Z' {
		return "", &NetworkError{Kind: NetworkErrInvalidDrive}
	}
	return s, nil
}

// NextAvailableWindowsDriveLetter picks an unused drive letter, preferring Z:
// down to D:.
func NextAvailableWindowsDriveLetter(used []string) string {
	taken := make(map[byte]bool, len(used))
	for _, raw := range used {
		norm, err := NormalizeWindowsDriveLetter(raw)
		if err == nil {
			taken[norm[0]] = true
		}
	}
	for c := byte('Z'); c >= byte('D'); c-- {
		if !taken[c] {
			return string(c) + ":"
		}
	}
	return ""
}

// NormalizeWindowsUNC validates a UNC path and normalizes separators to \\server\share.
func NormalizeWindowsUNC(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "\x00\r\n\t") || strings.Contains(s, "://") {
		return "", &NetworkError{Kind: NetworkErrInvalidUNC}
	}
	s = strings.ReplaceAll(s, "/", "\\")
	if strings.HasPrefix(s, "\\\\") {
		// already UNC
	} else if strings.HasPrefix(s, "\\") {
		s = "\\" + s
	} else {
		return "", &NetworkError{Kind: NetworkErrInvalidUNC}
	}
	s = strings.TrimRight(s, "\\")
	if !strings.HasPrefix(s, "\\\\") {
		return "", &NetworkError{Kind: NetworkErrInvalidUNC}
	}
	rest := strings.TrimPrefix(s, "\\\\")
	rawParts := strings.Split(rest, "\\")
	parts := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		if part == "" {
			continue
		}
		if part == "." || part == ".." || strings.ContainsAny(part, ":*?\"<>|") {
			return "", &NetworkError{Kind: NetworkErrInvalidUNC}
		}
		parts = append(parts, part)
	}
	if len(parts) < 2 {
		return "", &NetworkError{Kind: NetworkErrInvalidUNC}
	}
	if strings.ContainsAny(parts[0], " \t") {
		return "", &NetworkError{Kind: NetworkErrInvalidUNC}
	}
	return "\\\\" + strings.Join(parts, "\\"), nil
}

// WindowsShareLabel extracts the share name from a normalized UNC path.
func WindowsShareLabel(unc string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(unc), "\\\\")
	parts := strings.Split(trimmed, "\\")
	if len(parts) >= 2 && parts[1] != "" {
		return parts[1]
	}
	return ""
}

// WindowsCredentialKey builds the credential-manager key for a mapped drive.
func WindowsCredentialKey(unc, username string) string {
	norm, err := NormalizeWindowsUNC(unc)
	if err != nil {
		norm = strings.TrimSpace(unc)
	}
	return "windows|" + strings.ToLower(norm) + "|" + strings.ToLower(strings.TrimSpace(username))
}

// WindowsMapRequest describes a request to map a Windows network drive.
type WindowsMapRequest struct {
	Drive      string
	UNC        string
	Username   string
	Password   string
	Persistent bool
}

// ValidateWindowsMapRequest normalizes a map-drive request.
func ValidateWindowsMapRequest(req WindowsMapRequest) (WindowsMapRequest, error) {
	drive, err := NormalizeWindowsDriveLetter(req.Drive)
	if err != nil {
		return req, err
	}
	unc, err := NormalizeWindowsUNC(req.UNC)
	if err != nil {
		return req, err
	}
	if strings.ContainsAny(req.Username, "\x00\r\n\t") {
		return req, &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	req.Drive = drive
	req.UNC = unc
	req.Username = strings.TrimSpace(req.Username)
	return req, nil
}

// ClassifyWindowsNetworkError maps a Win32 error code to a network error kind.
func ClassifyWindowsNetworkError(code uint32) NetworkErrorKind {
	switch code {
	case 86, 1326, 1327, 1909, 1204, 2219: // invalid password / logon failure / account restrictions
		return NetworkErrAuthFailed
	case 5, 1314: // access denied / privilege not held
		return NetworkErrPermission
	case 53, 67, 1203, 2250: // bad net path/name/not connected
		return NetworkErrNotFound
	case 1219, 1200: // session credential conflict / bad device
		return NetworkErrCredentialConflict
	case 85: // local device already assigned
		return NetworkErrDriveInUse
	case 51, 64, 1222, 1231, 1232, 1722: // network unavailable / unreachable
		return NetworkErrUnreachable
	case 121, 1460: // semaphore timeout / timeout
		return NetworkErrTimeout
	default:
		return NetworkErrUnknown
	}
}

// ClassifyWindowsNetworkErrorText classifies an error message when a numeric
// Win32 code is not available.
func ClassifyWindowsNetworkErrorText(text string) NetworkErrorKind {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "password"), strings.Contains(low, "logon"), strings.Contains(low, "authentication"),
		strings.Contains(low, "credential") && !strings.Contains(low, "conflict"), strings.Contains(low, "access is denied"):
		return NetworkErrAuthFailed
	case strings.Contains(low, "conflict"):
		return NetworkErrCredentialConflict
	case strings.Contains(low, "already"), strings.Contains(low, "in use"):
		return NetworkErrDriveInUse
	case strings.Contains(low, "timeout"), strings.Contains(low, "timed out"):
		return NetworkErrTimeout
	case strings.Contains(low, "not found"), strings.Contains(low, "cannot find"), strings.Contains(low, "does not exist"):
		return NetworkErrNotFound
	case strings.Contains(low, "unreachable"), strings.Contains(low, "network path"), strings.Contains(low, "no network"),
		strings.Contains(low, "host is down"), strings.Contains(low, "connection refused"):
		return NetworkErrUnreachable
	case strings.Contains(low, "denied"), strings.Contains(low, "permission"):
		return NetworkErrPermission
	default:
		return NetworkErrUnknown
	}
}

// PathWithinWindowsDrive reports whether dir is the drive root or inside it.
func PathWithinWindowsDrive(dir, driveRoot string) bool {
	cleanDir := strings.ToLower(strings.TrimSpace(dir))
	cleanRoot := strings.ToLower(strings.TrimSpace(driveRoot))
	if cleanDir == "" || cleanRoot == "" {
		return false
	}
	cleanDir = strings.ReplaceAll(cleanDir, "/", "\\")
	cleanRoot = strings.ReplaceAll(cleanRoot, "/", "\\")
	cleanRoot = strings.TrimRight(cleanRoot, "\\")
	if len(cleanRoot) == 2 && cleanRoot[1] == ':' {
		cleanRoot += "\\"
	}
	if cleanDir == cleanRoot || cleanDir == strings.TrimRight(cleanRoot, "\\") {
		return true
	}
	if !strings.HasSuffix(cleanRoot, "\\") {
		cleanRoot += "\\"
	}
	return strings.HasPrefix(cleanDir, cleanRoot)
}
