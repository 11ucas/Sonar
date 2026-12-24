package sshprov

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostKeyUnknownError reports a host that is not present in known_hosts. The
// caller may show the fingerprint to the user and call TrustHostKey.
type HostKeyUnknownError struct {
	Host              string
	Addr              string
	KeyType           string
	FingerprintSHA256 string
	AuthorizedKeyLine string
	KnownHostsPath    string
}

func (e *HostKeyUnknownError) Error() string {
	return fmt.Sprintf("SSH host %s is not trusted (key %s, %s)", e.Host, e.KeyType, e.FingerprintSHA256)
}

// HostKeyMismatchError reports a host whose key changed. It can indicate a
// MITM attack, so callers must not replace the stored key without explicit
// user confirmation.
type HostKeyMismatchError struct {
	Host              string
	Addr              string
	KeyType           string
	FingerprintSHA256 string
	KnownHostsPath    string
	KnownHostsLine    string
	ExistingKeyTypes  []string
	AuthorizedKeyLine string
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf("SSH host key changed for %s (new key %s, %s)", e.Host, e.KeyType, e.FingerprintSHA256)
}

var knownHostsMu sync.Mutex

// DefaultKnownHostsPath resolves the known_hosts file used when a provider
// config does not override it. It prefers ~/.ssh/known_hosts, falling back to
// ~/.config/sonar/known_hosts when ~/.ssh is absent or cannot be written.
func DefaultKnownHostsPath() (string, error) {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	return defaultKnownHostsPathLocked()
}

func defaultKnownHostsPathLocked() (string, error) {
	home, homeErr := os.UserHomeDir()
	if homeErr == nil && home != "" {
		sshDir := filepath.Join(home, ".ssh")
		if info, err := os.Stat(sshDir); err == nil && info.IsDir() {
			candidate := filepath.Join(sshDir, "known_hosts")
			if err := ensureKnownHostsFile(candidate); err == nil {
				return candidate, nil
			}
		}
		fallback := filepath.Join(home, ".config", "sonar", "known_hosts")
		if err := ensureKnownHostsFile(fallback); err == nil {
			return fallback, nil
		}
	}
	if homeErr == nil && home != "" {
		return "", fmt.Errorf("cannot create known_hosts under %s", home)
	}
	return "", fmt.Errorf("cannot locate home directory for known_hosts: %w", homeErr)
}

func resolveKnownHostsPath(explicit string) (string, error) {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	if strings.TrimSpace(explicit) != "" {
		path := strings.TrimSpace(explicit)
		if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			if path == "~" {
				path = home
			} else {
				path = filepath.Join(home, path[2:])
			}
		}
		if err := ensureKnownHostsFile(path); err != nil {
			return "", err
		}
		return filepath.Clean(path), nil
	}
	return defaultKnownHostsPathLocked()
}

func ensureKnownHostsFile(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// NewHostKeyCallback creates the production host-key verifier for addr. It
// reads known_hosts on every handshake so keys trusted or replaced by another
// window take effect without reconnecting that provider.
func NewHostKeyCallback(knownHostsPath, addr string) (ssh.HostKeyCallback, string, error) {
	resolved, err := resolveKnownHostsPath(knownHostsPath)
	if err != nil {
		return nil, "", err
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		cb, err := knownhosts.New(resolved)
		if err != nil {
			return err
		}
		checkErr := cb(hostname, remote, key)
		if checkErr == nil {
			return nil
		}
		var keyErr *knownhosts.KeyError
		if !errors.As(checkErr, &keyErr) {
			return checkErr
		}
		host := hostOnly(hostname)
		normalized := knownhosts.Normalize(hostname)
		if addr != "" {
			host = hostOnly(addr)
			normalized = knownhosts.Normalize(addr)
		}
		line := strings.TrimSpace(string(knownhosts.Line([]string{normalized}, key)))
		if len(keyErr.Want) == 0 {
			return &HostKeyUnknownError{
				Host:              host,
				Addr:              normalized,
				KeyType:           key.Type(),
				FingerprintSHA256: ssh.FingerprintSHA256(key),
				AuthorizedKeyLine: line,
				KnownHostsPath:    resolved,
			}
		}
		existing := make([]string, 0, len(keyErr.Want))
		seen := make(map[string]bool, len(keyErr.Want))
		for _, known := range keyErr.Want {
			keyType := known.Key.Type()
			if !seen[keyType] {
				seen[keyType] = true
				existing = append(existing, keyType)
			}
		}
		knownLine := knownKeyLine(keyErr.Want[0])
		return &HostKeyMismatchError{
			Host:              host,
			Addr:              normalized,
			KeyType:           key.Type(),
			FingerprintSHA256: ssh.FingerprintSHA256(key),
			KnownHostsPath:    resolved,
			KnownHostsLine:    knownLine,
			ExistingKeyTypes:  existing,
			AuthorizedKeyLine: line,
		}
	}, resolved, nil
}

func knownKeyLine(known knownhosts.KnownKey) string {
	if known.Filename == "" || known.Line <= 0 {
		return ""
	}
	data, err := os.ReadFile(known.Filename)
	if err != nil {
		return known.Filename
	}
	lines := strings.Split(string(data), "\n")
	if known.Line > len(lines) {
		return known.Filename
	}
	if line := strings.TrimSpace(lines[known.Line-1]); line != "" {
		return line
	}
	return known.Filename
}

func hostOnly(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(addr, "[]")
}

// TrustHostKey appends key for addr to the known_hosts file. It is safe to
// call concurrently; writes are serialized and atomically replace the file.
func TrustHostKey(knownHostsPath, addr string, key ssh.PublicKey) error {
	if key == nil {
		return fmt.Errorf("SSH host key is required")
	}
	resolved, err := resolveKnownHostsPath(knownHostsPath)
	if err != nil {
		return err
	}
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()

	lines, err := readKnownHostsLines(resolved)
	if err != nil {
		return err
	}
	normalized := knownhosts.Normalize(addr)
	for _, line := range lines {
		hosts, pattern, lineKey, ok := parseKnownHostsLine(line)
		if !ok || lineKey == nil || !knownHostsEntryTargets(hosts, pattern, normalized, addr) {
			continue
		}
		if bytes.Equal(key.Marshal(), lineKey.Marshal()) {
			return nil
		}
		// The user approved this fingerprint, but known_hosts changed since
		// the challenge was shown. Treat it as a mismatch instead of trusting
		// both keys; the caller must ask the user to verify the new key.
		return fmt.Errorf("SSH host %s already has a different trusted key; verify the new fingerprint before replacing it", hostOnly(normalized))
	}
	lines = append(lines, strings.TrimSpace(string(knownhosts.Line([]string{normalized}, key))))
	return writeKnownHostsLines(resolved, lines)
}

// ReplaceHostKey removes every key entry matching addr and writes key instead.
// It is used only after the user explicitly accepts a changed host key.
func ReplaceHostKey(knownHostsPath, addr string, key ssh.PublicKey) error {
	if key == nil {
		return fmt.Errorf("SSH host key is required")
	}
	resolved, err := resolveKnownHostsPath(knownHostsPath)
	if err != nil {
		return err
	}
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()

	lines, err := readKnownHostsLines(resolved)
	if err != nil {
		return err
	}
	normalized := knownhosts.Normalize(addr)
	kept := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		rewritten, changed, ok := removeKnownHostsTarget(line, normalized, addr)
		if !ok {
			kept = append(kept, line)
			continue
		}
		if changed {
			if rewritten != "" {
				kept = append(kept, rewritten)
			}
			continue
		}
		kept = append(kept, line)
	}
	kept = append(kept, strings.TrimSpace(string(knownhosts.Line([]string{normalized}, key))))
	return writeKnownHostsLines(resolved, kept)
}

// ParseAuthorizedKeyLine parses the key carried by HostKeyUnknownError or
// HostKeyMismatchError so the UI can pass it back to the engine.
func ParseAuthorizedKeyLine(line string) (ssh.PublicKey, error) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(line)))
	if err != nil {
		return nil, err
	}
	return key, nil
}

func readKnownHostsLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := strings.Split(string(data), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines, nil
}

func writeKnownHostsLines(path string, lines []string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".known_hosts-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	body := strings.Join(lines, "\n")
	if body != "" {
		body += "\n"
	}
	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func parseKnownHostsLine(line string) ([]string, string, ssh.PublicKey, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return nil, "", nil, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return nil, "", nil, false
	}
	marker, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(trimmed))
	if err != nil || marker != "" || len(hosts) == 0 {
		return nil, "", nil, false
	}
	return hosts, fields[0], key, true
}

// removeKnownHostsTarget removes one host from a plain comma-separated host
// list. OpenSSH allows a single key line to serve several hosts, so deleting
// the whole line would revoke trust for unrelated hosts. Wildcard and @-marked
// rules are left intact because they are author-level policy shared by other
// hosts; an exact hashed host is safe to remove.
func removeKnownHostsTarget(line, normalized, addr string) (rewritten string, changed, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", false, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 3 || strings.HasPrefix(fields[0], "@") {
		return "", false, false
	}
	if strings.HasPrefix(fields[0], "|") {
		_, pattern, _, ok := parseKnownHostsLine(trimmed)
		if !ok || !knownHostsEntryTargets(nil, pattern, normalized, addr) {
			return "", false, true
		}
		return "", true, true
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[1:], " ")))
	if err != nil {
		return "", false, false
	}
	patterns := strings.Split(fields[0], ",")
	kept := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") || strings.ContainsAny(pattern, "*?") {
			kept = append(kept, pattern)
			continue
		}
		if knownHostsEntryTargets([]string{pattern}, pattern, normalized, addr) {
			changed = true
			continue
		}
		kept = append(kept, pattern)
	}
	if !changed {
		return "", false, true
	}
	if len(kept) == 0 {
		return "", true, true
	}
	return strings.Join(kept, ",") + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), true, true
}

// knownHostsEntryTargets reports whether a known_hosts line is a record for
// this exact address. Wildcards and certificate-authority lines are shared by
// other hosts and must not be removed when one host's key is replaced.
func knownHostsEntryTargets(hosts []string, pattern, normalized, addr string) bool {
	candidates := []string{normalized}
	if addr != "" && addr != normalized {
		candidates = append(candidates, addr)
	}
	// A bare host name implicitly means port 22. A host name with an explicit
	// non-default port is a different known_hosts entry and must be preserved.
	host := hostOnly(normalized)
	if host == normalized {
		candidates = append(candidates, host)
	}
	if pattern != "" && strings.HasPrefix(pattern, "|") {
		for _, candidate := range candidates {
			if hashedHostMatches(pattern, candidate) {
				return true
			}
		}
		return false
	}
	for _, hostPattern := range hosts {
		if strings.HasPrefix(hostPattern, "!") {
			continue
		}
		if strings.ContainsAny(hostPattern, "*?") {
			continue
		}
		for _, candidate := range candidates {
			if hostPattern == candidate {
				return true
			}
		}
	}
	return false
}

func hashedHostMatches(pattern, candidate string) bool {
	parts := strings.Split(pattern, "|")
	if len(parts) != 4 || parts[1] != "1" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	mac := hmac.New(sha1.New, salt)
	_, _ = mac.Write([]byte(candidate))
	return hmac.Equal(mac.Sum(nil), want)
}
