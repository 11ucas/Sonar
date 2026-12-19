package locations

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// MacMountRequest describes a macOS network volume mount.
type MacMountRequest struct {
	Target     ServerTarget
	Username   string
	Password   string
	MountPoint string
}

// MacMountResult describes a successfully mounted macOS network volume.
type MacMountResult struct {
	Target      ServerTarget
	MountPoint  string
	DisplayName string
}

var urlUserInfoPattern = regexp.MustCompile(`(?i)(://|//)([^/@\s]+)@`)

// DefaultMacNetworkMountsRoot returns the per-user directory used for network
// volume mount points on macOS. Mounting under the user's data directory works
// without administrator rights, unlike creating folders directly in /Volumes.
func DefaultMacNetworkMountsRoot(homeDir string) string {
	home := strings.TrimSpace(homeDir)
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "sonar", "Volumes")
}

// SanitizeMountName converts a share name into a safe single path component.
func SanitizeMountName(name string) string {
	trimmed := strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range trimmed {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if r < 0x20 || r == 0x7f {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), " .")
	if out == "" || out == "." || out == ".." {
		out = "volume"
	}
	runes := []rune(out)
	if len(runes) > 64 {
		out = string(runes[:64])
		out = strings.Trim(out, " .")
		if out == "" {
			out = "volume"
		}
	}
	return out
}

func mountUserInfo(user, pass string) string {
	if user == "" && pass == "" {
		return ""
	}
	if pass == "" {
		return url.User(user).String() + "@"
	}
	return url.UserPassword(user, pass).String() + "@"
}

// BuildMacMountCommand constructs the system mount command and arguments for
// target. Credentials are URL-encoded into userinfo for SMB/AFP/WebDAV; NFS is
// unauthenticated. Callers must never log the resulting command args.
func BuildMacMountCommand(req MacMountRequest) (string, []string, error) {
	target := req.Target
	mountPoint := strings.TrimSpace(req.MountPoint)
	if mountPoint == "" || target.Host == "" || target.Protocol == "" {
		return "", nil, &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = target.User
	}
	if strings.ContainsAny(user, "\x00\r\n\t") || strings.ContainsAny(req.Password, "\x00\r\n\t") {
		return "", nil, &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	userInfo := mountUserInfo(user, req.Password)
	share := strings.TrimPrefix(target.Share, "/")

	switch target.Protocol {
	case ProtocolSMB:
		if share == "" {
			return "", nil, &NetworkError{Kind: NetworkErrMissingShare}
		}
		rawURL := "//" + userInfo + target.HostPort() + "/" + share
		return "/sbin/mount_smbfs", []string{"-o", "nopassprompt", rawURL, mountPoint}, nil
	case ProtocolAFP:
		if share == "" {
			return "", nil, &NetworkError{Kind: NetworkErrMissingShare}
		}
		rawURL := "afp://" + userInfo + target.HostPort() + "/" + share
		return "/sbin/mount_afp", []string{rawURL, mountPoint}, nil
	case ProtocolNFS:
		if share == "" {
			return "", nil, &NetworkError{Kind: NetworkErrMissingShare}
		}
		source := target.HostPort() + ":/" + share
		return "/sbin/mount_nfs", []string{"-o", "soft,intr", source, mountPoint}, nil
	case ProtocolWebDAV:
		scheme := target.Scheme
		if scheme == "" {
			scheme = "https"
		}
		u := &url.URL{
			Scheme: scheme,
			Host:   target.HostPort(),
			Path:   "/" + share,
		}
		if user != "" && req.Password != "" {
			u.User = url.UserPassword(user, req.Password)
		} else if user != "" {
			u.User = url.User(user)
		} else if req.Password != "" {
			u.User = url.UserPassword("", req.Password)
		}
		args := []string{"-S"}
		if scheme == "https" && u.User != nil {
			args = append(args, "-s")
		}
		args = append(args, u.String(), mountPoint)
		return "/sbin/mount_webdav", args, nil
	default:
		return "", nil, &NetworkError{Kind: NetworkErrUnsupportedProtocol, Detail: string(target.Protocol)}
	}
}

// SanitizeMountText removes secrets and URL userinfo from mount output before
// it is shown to the user or written anywhere.
func SanitizeMountText(text string, secrets ...string) string {
	cleaned := text
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		cleaned = strings.ReplaceAll(cleaned, secret, "***")
		escaped := url.QueryEscape(secret)
		if escaped != secret && escaped != "" {
			cleaned = strings.ReplaceAll(cleaned, escaped, "***")
		}
	}
	cleaned = urlUserInfoPattern.ReplaceAllString(cleaned, "${1}***@")
	return strings.TrimSpace(cleaned)
}

// ClassifyMountError converts mount command output/errors into a classified
// NetworkError with secrets removed.
func ClassifyMountError(ctx context.Context, output string, err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	if ctx != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &NetworkError{Kind: NetworkErrTimeout, Detail: "timed out", Err: err}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return &NetworkError{Kind: NetworkErrCanceled, Detail: "canceled", Err: err}
		}
	}
	cleanOutput := SanitizeMountText(output, secrets...)
	detail := cleanOutput
	if detail == "" {
		detail = SanitizeMountText(err.Error(), secrets...)
	}
	combined := strings.ToLower(cleanOutput + " " + err.Error())
	for _, secret := range secrets {
		if secret != "" {
			combined = strings.ReplaceAll(combined, strings.ToLower(secret), "")
		}
	}
	kind := NetworkErrUnknown
	switch {
	case strings.Contains(combined, "context canceled"), strings.Contains(combined, "cancelled"), strings.Contains(combined, "canceled"):
		kind = NetworkErrCanceled
	case strings.Contains(combined, "timed out"), strings.Contains(combined, "timeout"), strings.Contains(combined, "deadline exceeded"):
		kind = NetworkErrTimeout
	case strings.Contains(combined, "authentication error"), strings.Contains(combined, "authentication failed"),
		strings.Contains(combined, "password"), strings.Contains(combined, "logon failure"),
		strings.Contains(combined, "login failed"), strings.Contains(combined, "access denied"),
		strings.Contains(combined, "rejected the connection"), strings.Contains(combined, "unauthorized"),
		strings.Contains(combined, "not authorized"), strings.Contains(combined, "401"):
		kind = NetworkErrAuthFailed
	case strings.Contains(combined, "permission denied"), strings.Contains(combined, "operation not permitted"):
		kind = NetworkErrPermission
	case strings.Contains(combined, "no route to host"), strings.Contains(combined, "network is down"),
		strings.Contains(combined, "host is down"), strings.Contains(combined, "connection refused"),
		strings.Contains(combined, "network unreachable"), strings.Contains(combined, "can't reach"),
		strings.Contains(combined, "could not reach"), strings.Contains(combined, "no such host"),
		strings.Contains(combined, "name or service not known"), strings.Contains(combined, "nodename nor servname"):
		kind = NetworkErrUnreachable
	case strings.Contains(combined, "no such file or directory"), strings.Contains(combined, "does not exist"),
		strings.Contains(combined, "not found"), strings.Contains(combined, "no such share"),
		strings.Contains(combined, "unknown share"):
		kind = NetworkErrNotFound
	}
	return &NetworkError{Kind: kind, Detail: detail, Err: err}
}

func pathWithinDir(root, candidate string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(candidate) == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(candidate))
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
