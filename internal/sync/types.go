package sonarsync

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	ModeRealtime  = "realtime"
	ModeScheduled = "scheduled"

	RuleGlob   = "glob"
	RuleSuffix = "suffix"
	RuleSize   = "size"

	SizeGE = "ge"
	SizeGT = "gt"
	SizeLE = "le"
	SizeLT = "lt"
)

// Rule is one match or ignore condition.
type Rule struct {
	Type    string  `json:"type"`
	Pattern string  `json:"pattern,omitempty"`
	Suffix  string  `json:"suffix,omitempty"`
	Op      string  `json:"op,omitempty"`
	Value   float64 `json:"value,omitempty"`
	Unit    string  `json:"unit,omitempty"`
	Bytes   int64   `json:"bytes,omitempty"`
}

// Config is a runtime folder-sync configuration.
type Config struct {
	ID                string
	SourcePath        string
	TargetHostID      provider.HostID
	TargetHostName    string
	TargetKind        string
	TargetPath        string
	TargetDisplayPath string
	Mode              string
	DailyTime         string
	Match             []Rule
	Ignore            []Rule
	Enabled           bool
	CreatedAt         int64
	UpdatedAt         int64

	globs *compiledRules
}

// ConfigInput is the user-editable form payload for creating/updating a config.
type ConfigInput struct {
	SourcePath   string
	TargetHostID provider.HostID
	TargetPath   string
	Match        []Rule
	Ignore       []Rule
	Mode         string
	DailyTime    string
}

// ValidationError carries a stable code so the UI can localize validation errors.
type ValidationError struct {
	Code   string
	Detail string
}

func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

func validationErr(code, detail string) error {
	return &ValidationError{Code: code, Detail: detail}
}

// ConfigView is the UI-ready snapshot of a config plus runner state.
type ConfigView struct {
	Config
	Checking          bool
	UnavailableCode   string
	UnavailableDetail string
}

// BadgeKind identifies the status icon to display.
type BadgeKind int

const (
	BadgeNone BadgeKind = iota
	BadgeSyncing
	BadgeFailed
)

// Badge is the computed icon state for a file, folder, or the global settings row.
type Badge struct {
	Kind  BadgeKind
	Count int
}

// FileStateView is one row in the file metadata "sync" block.
type FileStateView struct {
	ConfigID          string
	TargetHostName    string
	TargetDisplayPath string
	TargetKind        string
	Enabled           bool
	Status            string // "", "success", "failed", "syncing"
	LastAttemptAt     int64
	LastError         string
}

// RetryDelay returns the retry backoff duration for the given zero-based attempt.
func RetryDelay(attempt int, delays []time.Duration) time.Duration {
	if len(delays) == 0 {
		delays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 24 * time.Hour}
	}
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(delays) {
		attempt = len(delays) - 1
	}
	return delays[attempt]
}

// NormalizeRules validates and canonicalizes a rule list.
func NormalizeRules(in []Rule) ([]Rule, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]Rule, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, r := range in {
		nr, err := normalizeRule(r)
		if err != nil {
			return nil, err
		}
		key := ruleKey(nr)
		if _, dup := seen[key]; dup {
			return nil, validationErr("duplicate_rule", "")
		}
		seen[key] = struct{}{}
		out = append(out, nr)
	}
	return out, nil
}

func normalizeRule(r Rule) (Rule, error) {
	r.Type = strings.ToLower(strings.TrimSpace(r.Type))
	switch r.Type {
	case RuleGlob:
		r.Pattern = strings.TrimSpace(r.Pattern)
		if r.Pattern == "" {
			return r, validationErr("invalid_rule", "glob pattern is empty")
		}
		if strings.Contains(r.Pattern, "\\") {
			r.Pattern = strings.ReplaceAll(r.Pattern, "\\", "/")
		}
		if _, err := compileGlob(r.Pattern, false); err != nil {
			return r, validationErr("invalid_rule", err.Error())
		}
		r.Suffix, r.Op, r.Value, r.Unit, r.Bytes = "", "", 0, "", 0
	case RuleSuffix:
		s := strings.TrimSpace(strings.ToLower(r.Suffix))
		s = strings.TrimPrefix(s, ".")
		if s == "" || strings.ContainsAny(s, "/\\*?[] \t\r\n.") {
			return r, validationErr("invalid_rule", "invalid suffix")
		}
		r.Suffix = s
		r.Pattern, r.Op, r.Value, r.Unit, r.Bytes = "", "", 0, "", 0
	case RuleSize:
		r.Op = strings.ToLower(strings.TrimSpace(r.Op))
		switch r.Op {
		case SizeGE, SizeGT, SizeLE, SizeLT:
		default:
			return r, validationErr("invalid_rule", "invalid size operator")
		}
		u := strings.ToUpper(strings.TrimSpace(r.Unit))
		if u == "" && r.Value > 0 {
			u = "MB"
		}
		if r.Value > 0 {
			mult, ok := sizeUnitMultiplier(u)
			if !ok {
				return r, validationErr("invalid_rule", "invalid size unit")
			}
			if math.IsNaN(r.Value) || math.IsInf(r.Value, 0) || r.Value <= 0 {
				return r, validationErr("invalid_rule", "size must be positive")
			}
			r.Bytes = int64(math.Round(r.Value * float64(mult)))
			if r.Bytes <= 0 {
				return r, validationErr("invalid_rule", "size must be positive")
			}
			r.Unit = u
		} else if r.Bytes > 0 {
			r.Value, r.Unit = displaySize(r.Bytes)
		} else {
			return r, validationErr("invalid_rule", "size must be positive")
		}
		r.Pattern, r.Suffix = "", ""
	default:
		return r, validationErr("invalid_rule", "unknown rule type")
	}
	return r, nil
}

func sizeUnitMultiplier(unit string) (int64, bool) {
	switch unit {
	case "KB":
		return 1024, true
	case "MB":
		return 1024 * 1024, true
	case "GB":
		return 1024 * 1024 * 1024, true
	default:
		return 0, false
	}
}

func displaySize(bytes int64) (float64, string) {
	switch {
	case bytes >= 1024*1024*1024:
		return float64(bytes) / float64(1024*1024*1024), "GB"
	case bytes >= 1024*1024:
		return float64(bytes) / float64(1024*1024), "MB"
	default:
		return float64(bytes) / 1024, "KB"
	}
}

func ruleKey(r Rule) string {
	switch r.Type {
	case RuleGlob:
		return "g:" + r.Pattern
	case RuleSuffix:
		return "s:" + r.Suffix
	case RuleSize:
		return "z:" + r.Op + ":" + strconv.FormatInt(r.Bytes, 10)
	}
	return r.Type + ":" + r.Pattern + r.Suffix + r.Op + strconv.FormatInt(r.Bytes, 10)
}

// NormalizeConfigInput canonicalizes mode/time/rules and validates them.
func NormalizeConfigInput(in ConfigInput) (ConfigInput, error) {
	if strings.TrimSpace(in.Mode) == "" {
		in.Mode = ModeRealtime
	}
	switch in.Mode {
	case ModeRealtime, ModeScheduled:
	default:
		return in, validationErr("invalid_mode", "")
	}
	if strings.TrimSpace(in.DailyTime) == "" {
		in.DailyTime = "02:00"
	}
	if in.Mode == ModeScheduled || strings.TrimSpace(in.DailyTime) != "" {
		if _, _, ok := parseDailyTime(in.DailyTime); !ok {
			return in, validationErr("invalid_schedule", "")
		}
		in.DailyTime = strings.TrimSpace(in.DailyTime)
	}
	match, err := NormalizeRules(in.Match)
	if err != nil {
		return in, err
	}
	ignore, err := NormalizeRules(in.Ignore)
	if err != nil {
		return in, err
	}
	in.Match = match
	in.Ignore = ignore
	return in, nil
}

// ParseDailyTime parses HH:mm.
func parseDailyTime(s string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// NextDailyOccurrence returns the next local wall-clock occurrence after now.
func NextDailyOccurrence(now time.Time, hhmm string) time.Time {
	h, m, ok := parseDailyTime(hhmm)
	if !ok {
		h, m = 2, 0
	}
	loc := now.Location()
	next := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, loc)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func joinRel(baseDir, rel string) string {
	if rel == "" || rel == "." {
		return baseDir
	}
	return filepath.Join(baseDir, filepath.FromSlash(rel))
}

func absToRel(sourceRoot, abs string) (string, bool) {
	rel, err := filepath.Rel(sourceRoot, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func sourceKey(p string) string {
	c := filepath.Clean(p)
	if runtime.GOOS != "linux" {
		return strings.ToLower(c)
	}
	return c
}

func pathKey(p string) string {
	if p == "" {
		return ""
	}
	clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if strings.HasPrefix(p, "/") && !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	return clean
}

func targetPathsOverlap(a, b string) bool {
	ak, bk := pathKey(a), pathKey(b)
	if ak == bk {
		return ak != ""
	}
	return pathWithinTarget(ak, bk) || pathWithinTarget(bk, ak)
}

func pathWithinTarget(child, parent string) bool {
	if parent == "" || child == "" {
		return false
	}
	if parent == "/" {
		return strings.HasPrefix(child, "/")
	}
	return strings.HasPrefix(child, parent+"/")
}

func globCaseInsensitive() bool {
	return runtime.GOOS != "linux"
}

type globRule struct {
	raw      string
	re       *regexp.Regexp
	basename bool
	prune    *globRule
}

type compiledRules struct {
	match  map[string]globRule
	ignore map[string]globRule
}

func compileGlob(pattern string, caseInsensitive bool) (*globRule, error) {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return nil, fmt.Errorf("empty glob")
	}
	basename := !strings.Contains(p, "/")
	expr := globToRegex(p)
	if caseInsensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile("^" + expr + "$")
	if err != nil {
		return nil, fmt.Errorf("invalid glob: %w", err)
	}
	g := &globRule{raw: p, re: re, basename: basename}
	if strings.HasSuffix(p, "/**") && len(p) > 3 {
		prefix := strings.TrimSuffix(p, "/**")
		expr := globToRegex(prefix)
		if caseInsensitive {
			expr = "(?i)" + expr
		}
		if pre, err := regexp.Compile("^" + expr + "$"); err == nil {
			g.prune = &globRule{raw: prefix, re: pre, basename: !strings.Contains(prefix, "/")}
		}
	}
	return g, nil
}

func globToRegex(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		c := p[i]
		switch c {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				// **/ matches zero or more path segments; ** matches anything.
				if i+2 < len(p) && p[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 3
				} else {
					b.WriteString(".*")
					i += 2
				}
			} else {
				b.WriteString("[^/]*")
				i++
			}
		case '?':
			b.WriteString("[^/]")
			i++
		case '[':
			j := i + 1
			if j < len(p) && (p[j] == '!' || p[j] == '^') {
				j++
			}
			if j < len(p) && p[j] == ']' {
				j++
			}
			for j < len(p) && p[j] != ']' {
				j++
			}
			if j >= len(p) {
				b.WriteString("\\[")
				i++
			} else {
				cls := p[i+1 : j]
				if strings.HasPrefix(cls, "!") {
					cls = "^" + cls[1:]
				}
				b.WriteString("[" + cls + "]")
				i = j + 1
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
			i++
		}
	}
	return b.String()
}

func (c *Config) prepare() error {
	if c.DailyTime == "" {
		c.DailyTime = "02:00"
	}
	if c.Mode == "" {
		c.Mode = ModeRealtime
	}
	insensitive := globCaseInsensitive()
	cr := &compiledRules{match: map[string]globRule{}, ignore: map[string]globRule{}}
	for _, r := range c.Match {
		if r.Type != RuleGlob {
			continue
		}
		g, err := compileGlob(r.Pattern, insensitive)
		if err != nil {
			return err
		}
		cr.match[r.Pattern] = *g
	}
	for _, r := range c.Ignore {
		if r.Type != RuleGlob {
			continue
		}
		g, err := compileGlob(r.Pattern, insensitive)
		if err != nil {
			return err
		}
		cr.ignore[r.Pattern] = *g
	}
	c.globs = cr
	return nil
}

func matchGlobRule(g globRule, rel, base string) bool {
	if g.basename {
		return g.re.MatchString(base)
	}
	return g.re.MatchString(rel)
}

func matchesRule(r Rule, globs *compiledRules, rel, base string, size int64, forDir bool) bool {
	if forDir && r.Type != RuleGlob {
		return false
	}
	switch r.Type {
	case RuleGlob:
		if globs != nil {
			if g, ok := globs.match[r.Pattern]; ok {
				return matchGlobRule(g, rel, base)
			}
			if g, ok := globs.ignore[r.Pattern]; ok {
				return matchGlobRule(g, rel, base)
			}
		}
		g, err := compileGlob(r.Pattern, globCaseInsensitive())
		return err == nil && matchGlobRule(*g, rel, base)
	case RuleSuffix:
		if forDir {
			return false
		}
		return strings.HasSuffix(strings.ToLower(base), "."+r.Suffix)
	case RuleSize:
		if forDir {
			return false
		}
		switch r.Op {
		case SizeGE:
			return size >= r.Bytes
		case SizeGT:
			return size > r.Bytes
		case SizeLE:
			return size <= r.Bytes
		case SizeLT:
			return size < r.Bytes
		}
	}
	return false
}

func (c *Config) isIgnored(rel, base string, size int64, forDir bool) bool {
	for _, r := range c.Ignore {
		if r.Type == RuleGlob && c.globs != nil {
			if g, ok := c.globs.ignore[r.Pattern]; ok {
				if matchGlobRule(g, rel, base) {
					return true
				}
				if forDir && g.prune != nil && matchGlobRule(*g.prune, rel, base) {
					return true
				}
				continue
			}
		}
		if matchesRule(r, c.globs, rel, base, size, forDir) {
			return true
		}
	}
	return false
}

// IgnoredDir reports whether a directory (rel slash path) should be pruned.
func (c *Config) IgnoredDir(rel, base string) bool {
	if c == nil || rel == "" || rel == "." {
		return false
	}
	return c.isIgnored(rel, base, 0, true)
}

// Matches reports whether a regular file is covered by the config.
func (c *Config) Matches(rel, base string, size int64) bool {
	if c == nil {
		return false
	}
	if c.isIgnored(rel, base, size, false) {
		return false
	}
	if len(c.Match) == 0 {
		return true
	}
	for _, r := range c.Match {
		if matchesRule(r, c.globs, rel, base, size, false) {
			return true
		}
	}
	return false
}

func configFromRecord(rec store.SyncConfigRecord) (Config, error) {
	c := Config{
		ID: rec.ID, SourcePath: rec.SourcePath, TargetHostID: provider.HostID(rec.TargetHostID),
		TargetHostName: rec.TargetHostName, TargetKind: rec.TargetKind, TargetPath: rec.TargetPath,
		TargetDisplayPath: rec.TargetDisplayPath, Mode: rec.Mode, DailyTime: rec.DailyTime,
		Enabled: rec.Enabled, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
	}
	if strings.TrimSpace(rec.IncludeRulesJSON) != "" {
		if err := json.Unmarshal([]byte(rec.IncludeRulesJSON), &c.Match); err != nil {
			return c, err
		}
	}
	if strings.TrimSpace(rec.IgnoreRulesJSON) != "" {
		if err := json.Unmarshal([]byte(rec.IgnoreRulesJSON), &c.Ignore); err != nil {
			return c, err
		}
	}
	// Normalize stored rules while keeping older JSON forward-compatible.
	if m, err := NormalizeRules(c.Match); err == nil {
		c.Match = m
	}
	if ig, err := NormalizeRules(c.Ignore); err == nil {
		c.Ignore = ig
	}
	if err := c.prepare(); err != nil {
		return c, err
	}
	return c, nil
}
