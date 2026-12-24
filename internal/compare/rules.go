package compare

import (
	"fmt"
	"math"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const (
	RuleGlob   = "glob"
	RuleSuffix = "suffix"
	RuleSize   = "size"

	SizeGE = "ge"
	SizeGT = "gt"
	SizeLE = "le"
	SizeLT = "lt"
)

// Rule is one include or exclude condition. Its shape and normalization match
// internal/sync rules without importing the sync package.
type Rule struct {
	Type    string  `json:"type"`
	Pattern string  `json:"pattern,omitempty"`
	Suffix  string  `json:"suffix,omitempty"`
	Op      string  `json:"op,omitempty"`
	Value   float64 `json:"value,omitempty"`
	Unit    string  `json:"unit,omitempty"`
	Bytes   int64   `json:"bytes,omitempty"`
}

// RuleError carries a stable validation code for an invalid rule list.
type RuleError struct {
	Code   string
	Detail string
}

func (e *RuleError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

func ruleErr(code, detail string) error {
	return &RuleError{Code: code, Detail: detail}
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
			return nil, ruleErr("duplicate_rule", "")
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
			return r, ruleErr("invalid_rule", "glob pattern is empty")
		}
		if strings.Contains(r.Pattern, "\\") {
			r.Pattern = strings.ReplaceAll(r.Pattern, "\\", "/")
		}
		if _, err := compileGlob(r.Pattern, false); err != nil {
			return r, ruleErr("invalid_rule", err.Error())
		}
		r.Suffix, r.Op, r.Value, r.Unit, r.Bytes = "", "", 0, "", 0
	case RuleSuffix:
		s := strings.TrimSpace(strings.ToLower(r.Suffix))
		s = strings.TrimPrefix(s, ".")
		if s == "" || strings.ContainsAny(s, "/\\*?[] \t\r\n.") {
			return r, ruleErr("invalid_rule", "invalid suffix")
		}
		r.Suffix = s
		r.Pattern, r.Op, r.Value, r.Unit, r.Bytes = "", "", 0, "", 0
	case RuleSize:
		r.Op = strings.ToLower(strings.TrimSpace(r.Op))
		switch r.Op {
		case SizeGE, SizeGT, SizeLE, SizeLT:
		default:
			return r, ruleErr("invalid_rule", "invalid size operator")
		}
		u := strings.ToUpper(strings.TrimSpace(r.Unit))
		if u == "" && r.Value > 0 {
			u = "MB"
		}
		if r.Value > 0 {
			mult, ok := sizeUnitMultiplier(u)
			if !ok {
				return r, ruleErr("invalid_rule", "invalid size unit")
			}
			if math.IsNaN(r.Value) || math.IsInf(r.Value, 0) || r.Value <= 0 {
				return r, ruleErr("invalid_rule", "size must be positive")
			}
			r.Bytes = int64(math.Round(r.Value * float64(mult)))
			if r.Bytes <= 0 {
				return r, ruleErr("invalid_rule", "size must be positive")
			}
			r.Unit = u
		} else if r.Bytes > 0 {
			r.Value, r.Unit = displaySize(r.Bytes)
		} else {
			return r, ruleErr("invalid_rule", "size must be positive")
		}
		r.Pattern, r.Suffix = "", ""
	default:
		return r, ruleErr("invalid_rule", "unknown rule type")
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

func globCaseInsensitive() bool {
	return runtime.GOOS != "linux"
}

type globRule struct {
	raw      string
	re       *regexp.Regexp
	basename bool
	prune    *globRule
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
		prefixExpr := globToRegex(prefix)
		if caseInsensitive {
			prefixExpr = "(?i)" + prefixExpr
		}
		if pre, err := regexp.Compile("^" + prefixExpr + "$"); err == nil {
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

func matchGlobRule(g globRule, rel, base string) bool {
	if g.basename {
		return g.re.MatchString(base)
	}
	return g.re.MatchString(rel)
}

// Rules is a compiled include/exclude rule set.
type Rules struct {
	include      []Rule
	exclude      []Rule
	includeGlobs map[string]globRule
	excludeGlobs map[string]globRule
}

// CompileRules validates and compiles include/exclude rule lists.
func CompileRules(include, exclude []Rule) (*Rules, error) {
	inc, err := NormalizeRules(include)
	if err != nil {
		return nil, err
	}
	exc, err := NormalizeRules(exclude)
	if err != nil {
		return nil, err
	}
	ci := globCaseInsensitive()
	r := &Rules{
		include:      inc,
		exclude:      exc,
		includeGlobs: make(map[string]globRule),
		excludeGlobs: make(map[string]globRule),
	}
	for _, rule := range r.include {
		if rule.Type != RuleGlob {
			continue
		}
		g, err := compileGlob(rule.Pattern, ci)
		if err != nil {
			return nil, ruleErr("invalid_rule", err.Error())
		}
		r.includeGlobs[rule.Pattern] = *g
	}
	for _, rule := range r.exclude {
		if rule.Type != RuleGlob {
			continue
		}
		g, err := compileGlob(rule.Pattern, ci)
		if err != nil {
			return nil, ruleErr("invalid_rule", err.Error())
		}
		r.excludeGlobs[rule.Pattern] = *g
	}
	return r, nil
}

func matchesRule(rule Rule, globs map[string]globRule, rel, base string, size int64, forDir bool) bool {
	if forDir && rule.Type != RuleGlob {
		return false
	}
	switch rule.Type {
	case RuleGlob:
		if g, ok := globs[rule.Pattern]; ok {
			return matchGlobRule(g, rel, base)
		}
		g, err := compileGlob(rule.Pattern, globCaseInsensitive())
		return err == nil && matchGlobRule(*g, rel, base)
	case RuleSuffix:
		if forDir {
			return false
		}
		return strings.HasSuffix(strings.ToLower(base), "."+rule.Suffix)
	case RuleSize:
		if forDir {
			return false
		}
		switch rule.Op {
		case SizeGE:
			return size >= rule.Bytes
		case SizeGT:
			return size > rule.Bytes
		case SizeLE:
			return size <= rule.Bytes
		case SizeLT:
			return size < rule.Bytes
		}
	}
	return false
}

// HasInclude reports whether include rules are configured.
func (r *Rules) HasInclude() bool {
	return r != nil && len(r.include) > 0
}

// ExcludedFile reports whether a file matches any exclude rule.
func (r *Rules) ExcludedFile(rel, base string, size int64) bool {
	if r == nil {
		return false
	}
	for _, rule := range r.exclude {
		if matchesRule(rule, r.excludeGlobs, rel, base, size, false) {
			return true
		}
	}
	return false
}

// IncludedFile reports whether a file satisfies the include rule list. With no
// include rules every file is included.
func (r *Rules) IncludedFile(rel, base string, size int64) bool {
	if r == nil || len(r.include) == 0 {
		return true
	}
	for _, rule := range r.include {
		if matchesRule(rule, r.includeGlobs, rel, base, size, false) {
			return true
		}
	}
	return false
}

// AllowFile reports whether a single file passes include and exclude rules.
func (r *Rules) AllowFile(rel, base string, size int64) bool {
	return !r.ExcludedFile(rel, base, size) && r.IncludedFile(rel, base, size)
}

// SkipDir reports whether a directory matches an exclude glob rule and should
// be pruned without listing its children.
func (r *Rules) SkipDir(rel, base string) bool {
	if r == nil {
		return false
	}
	for _, rule := range r.exclude {
		if rule.Type != RuleGlob {
			continue
		}
		g, ok := r.excludeGlobs[rule.Pattern]
		if !ok {
			continue
		}
		if matchGlobRule(g, rel, base) {
			return true
		}
		if g.prune != nil && matchGlobRule(*g.prune, rel, base) {
			return true
		}
	}
	return false
}
