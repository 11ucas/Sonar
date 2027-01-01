package sshprov

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// SSHConfigHost is one concrete alias from ~/.ssh/config after Include files
// and wildcard defaults have been resolved.
type SSHConfigHost struct {
	Alias        string
	Name         string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	ProxyJump    string
}

type sshConfigBlock struct {
	patterns []string
	options  map[string]string
}

type sshConfigParser struct {
	home    string
	blocks  []sshConfigBlock
	visited map[string]bool
}

// DefaultSSHConfigPath returns ~/.ssh/config.
func DefaultSSHConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("cannot locate home directory")
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

// LoadDefaultSSHConfig parses the user's ~/.ssh/config. A missing file is not
// an error; callers can show an empty import list.
func LoadDefaultSSHConfig() ([]SSHConfigHost, error) {
	path, err := DefaultSSHConfigPath()
	if err != nil {
		return nil, err
	}
	return ParseSSHConfig(path)
}

// ParseSSHConfig parses path, following one level of Include. Includes nested
// inside included files are ignored deliberately to keep the parser bounded.
func ParseSSHConfig(path string) ([]SSHConfigHost, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	p := &sshConfigParser{home: home, visited: make(map[string]bool)}
	if err := p.parseFile(path, true); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return p.hosts(), nil
}

func (p *sshConfigParser) parseFile(path string, allowInclude bool) error {
	expanded, err := expandSSHPath(path, p.home)
	if err != nil {
		return err
	}
	clean := filepath.Clean(expanded)
	if p.visited[clean] {
		return nil
	}
	p.visited[clean] = true

	f, err := os.Open(clean)
	if err != nil {
		return err
	}
	defer f.Close()

	var current *sshConfigBlock
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := stripSSHComment(scanner.Text())
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := splitSSHConfigLine(line)
		if !ok {
			continue
		}
		switch key {
		case "host":
			p.blocks = append(p.blocks, sshConfigBlock{
				patterns: strings.Fields(value),
				options:  make(map[string]string),
			})
			current = &p.blocks[len(p.blocks)-1]
		case "match":
			current = nil
		case "include":
			if !allowInclude {
				continue
			}
			for _, pattern := range strings.Fields(value) {
				if err := p.parseInclude(pattern, clean); err != nil {
					return err
				}
			}
		default:
			if current == nil {
				continue
			}
			if _, exists := current.options[key]; !exists {
				current.options[key] = value
			}
		}
	}
	return scanner.Err()
}

func (p *sshConfigParser) parseInclude(pattern, basePath string) error {
	original := strings.TrimSpace(expandSSHValue(pattern))
	expanded, err := expandSSHPath(pattern, p.home)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(original) && !strings.HasPrefix(original, "~") {
		if p.home != "" {
			expanded = filepath.Join(p.home, ".ssh", original)
		}
	}
	matches, err := filepath.Glob(expanded)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		// Relative Include paths resolve against ~/.ssh first, then the
		// including file's directory for configs stored outside ~/.ssh.
		relative := filepath.Join(filepath.Dir(basePath), pattern)
		matches, _ = filepath.Glob(relative)
	}
	sort.Strings(matches)
	for _, match := range matches {
		if err := p.parseFile(match, false); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (p *sshConfigParser) hosts() []SSHConfigHost {
	seen := make(map[string]bool)
	out := make([]SSHConfigHost, 0)
	for _, block := range p.blocks {
		for _, alias := range block.patterns {
			if !isConcreteSSHHost(alias) || seen[alias] {
				continue
			}
			seen[alias] = true
			host := SSHConfigHost{Alias: alias, Name: alias}
			// Merge the block that declares the concrete alias first, then
			// fill remaining fields from wildcard blocks in file order. This
			// lets an explicit alias override a broad default such as Host *.
			for _, candidate := range p.blocks {
				if containsSSHHostPattern(candidate.patterns, alias) {
					mergeSSHConfigOptions(&host, candidate.options)
					break
				}
			}
			// Later wildcard blocks act as more specific defaults than an
			// earlier broad block such as Host *, while still only filling
			// fields the declaring block left empty.
			for i := len(p.blocks) - 1; i >= 0; i-- {
				candidate := p.blocks[i]
				if !hasSSHWildcardPattern(candidate.patterns) || !blockMatches(candidate.patterns, alias) {
					continue
				}
				mergeSSHConfigOptions(&host, candidate.options)
			}
			if host.HostName == "" {
				host.HostName = host.Alias
			}
			out = append(out, host)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Alias) < strings.ToLower(out[j].Alias)
	})
	return out
}

func containsSSHHostPattern(patterns []string, alias string) bool {
	for _, pattern := range patterns {
		if !strings.HasPrefix(pattern, "!") && strings.EqualFold(pattern, alias) {
			return true
		}
	}
	return false
}

func hasSSHWildcardPattern(patterns []string) bool {
	for _, pattern := range patterns {
		if strings.ContainsAny(strings.TrimPrefix(pattern, "!"), "*?") {
			return true
		}
	}
	return false
}

func mergeSSHConfigOptions(host *SSHConfigHost, options map[string]string) {
	if host.HostName == "" {
		if value := options["hostname"]; value != "" {
			host.HostName = expandSSHValue(value)
		}
	}
	if host.User == "" {
		if value := options["user"]; value != "" {
			host.User = expandSSHValue(value)
		}
	}
	if host.Port == "" {
		if value := options["port"]; value != "" {
			host.Port = expandSSHValue(value)
		}
	}
	if host.IdentityFile == "" {
		if value := options["identityfile"]; value != "" {
			host.IdentityFile = expandSSHIdentityPath(value)
		}
	}
	if host.ProxyJump == "" {
		if value := options["proxyjump"]; value != "" && !strings.EqualFold(value, "none") {
			host.ProxyJump = expandSSHValue(value)
		}
	}
}

func isConcreteSSHHost(pattern string) bool {
	if pattern == "" || strings.HasPrefix(pattern, "!") {
		return false
	}
	return !strings.ContainsAny(pattern, "*?")
}

func blockMatches(patterns []string, alias string) bool {
	matched := false
	for _, pattern := range patterns {
		negated := strings.HasPrefix(pattern, "!")
		candidate := strings.TrimPrefix(pattern, "!")
		ok, err := filepath.Match(candidate, alias)
		if err != nil {
			continue
		}
		if negated {
			if ok {
				return false
			}
			continue
		}
		if ok {
			matched = true
		}
	}
	return matched
}

// FindSSHConfigHost returns the effective config for alias. It also resolves
// an alias referenced by ProxyJump.
func FindSSHConfigHost(hosts []SSHConfigHost, alias string) (SSHConfigHost, bool) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return SSHConfigHost{}, false
	}
	for _, host := range hosts {
		if strings.EqualFold(host.Alias, alias) {
			return host, true
		}
	}
	return SSHConfigHost{}, false
}

// ResolveSSHConfigAlias expands a ProxyJump alias into connection details.
func ResolveSSHConfigAlias(alias string) (SSHConfigHost, bool) {
	hosts, err := LoadDefaultSSHConfig()
	if err != nil {
		return SSHConfigHost{}, false
	}
	return FindSSHConfigHost(hosts, alias)
}

func expandSSHPath(value, home string) (string, error) {
	value = strings.TrimSpace(expandSSHValue(value))
	if value == "~" {
		if home == "" {
			return "", fmt.Errorf("cannot expand ~ without a home directory")
		}
		return home, nil
	}
	if strings.HasPrefix(value, "~/") {
		if home == "" {
			return "", fmt.Errorf("cannot expand ~ without a home directory")
		}
		return filepath.Join(home, value[2:]), nil
	}
	if strings.HasPrefix(value, "~") {
		return value, nil
	}
	return value, nil
}

func expandSSHIdentityPath(value string) string {
	value = strings.TrimSpace(expandSSHValue(value))
	if value == "~" || strings.HasPrefix(value, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if value == "~" {
				return home
			}
			return filepath.Join(home, value[2:])
		}
	}
	return value
}

func expandSSHValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	if strings.Contains(value, "%d") {
		if home, err := os.UserHomeDir(); err == nil {
			value = strings.ReplaceAll(value, "%d", home)
		}
	}
	return value
}

func stripSSHComment(line string) string {
	inQuote := false
	for i, r := range line {
		switch r {
		case '"':
			inQuote = !inQuote
		case '#':
			if !inQuote {
				return line[:i]
			}
		}
	}
	return line
}

func splitSSHConfigLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}
	if idx := strings.IndexAny(line, " \t"); idx >= 0 {
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		value := strings.TrimSpace(line[idx+1:])
		value = strings.TrimPrefix(value, "=")
		return key, strings.TrimSpace(value), key != ""
	}
	if before, after, ok := strings.Cut(line, "="); ok {
		return strings.ToLower(strings.TrimSpace(before)), strings.TrimSpace(after), true
	}
	return strings.ToLower(line), "", true
}

// HostAddress joins HostName and Port, preserving an already complete address
// and IPv6 literals.
func HostAddress(hostName, port string) string {
	host := strings.TrimSpace(hostName)
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	if strings.TrimSpace(port) == "" {
		return host
	}
	if _, err := strconv.Atoi(strings.TrimSpace(port)); err != nil {
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}
