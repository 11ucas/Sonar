package index

import (
	"bufio"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxIgnoreFileBytes = 512 * 1024

type ignoreRuleKind uint8

const (
	ruleLiteralName ignoreRuleKind = iota
	ruleExtSuffix
	ruleBaseGlob
	ruleAnchoredLit
	ruleAnchoredGlob
)

type ignoreRule struct {
	negated bool
	dirOnly bool
	kind    ignoreRuleKind
	pattern string
	segs    []string
}

type ignoreScope struct {
	baseDir    string
	basePrefix string
	rules      []ignoreRule
}

type dirIgnoreFrame struct {
	dir       string
	prefix    string
	inGitRepo bool
	scopes    []ignoreScope
}

// ignoreStack tracks hierarchical .gitignore, .git/info/exclude, and .sonarignore rules
// during a depth-first filepath.WalkDir traversal.
type ignoreStack struct {
	frames []dirIgnoreFrame
}

func newIgnoreStack(cleanRoot string) *ignoreStack {
	st := &ignoreStack{}
	st.preloadAncestors(cleanRoot)
	return st
}

// preloadAncestors walks from the filesystem root down to cleanRoot's parent so that
// indexing a subdirectory inside an existing Git repository still respects parent
// .gitignore, .git/info/exclude, and .sonarignore rules.
func (s *ignoreStack) preloadAncestors(cleanRoot string) {
	absRoot := filepath.Clean(cleanRoot)
	parent := filepath.Dir(absRoot)
	if parent == absRoot {
		return
	}
	var chain []string
	for cur := parent; ; {
		chain = append(chain, cur)
		next := filepath.Dir(cur)
		if next == cur {
			break
		}
		cur = next
	}
	// Process top-down (filesystem root -> parent of cleanRoot).
	inGit := false
	for i := len(chain) - 1; i >= 0; i-- {
		dir := chain[i]
		isRepoRoot, isGitDir := detectGitRoot(dir)
		if isRepoRoot {
			inGit = true
		}
		scopes := loadDirIgnoreScopes(dir, inGit, isGitDir)
		if isRepoRoot || len(scopes) > 0 {
			slash := filepath.ToSlash(dir)
			s.frames = append(s.frames, dirIgnoreFrame{
				dir:       slash,
				prefix:    dirPrefix(slash),
				inGitRepo: inGit,
				scopes:    scopes,
			})
		}
	}
}

func (s *ignoreStack) popTo(cleanSlash string) {
	for len(s.frames) > 0 {
		top := s.frames[len(s.frames)-1]
		if cleanSlash == top.dir || strings.HasPrefix(cleanSlash, top.prefix) {
			break
		}
		s.frames = s.frames[:len(s.frames)-1]
	}
}

func (s *ignoreStack) inGitRepo() bool {
	if len(s.frames) == 0 {
		return false
	}
	return s.frames[len(s.frames)-1].inGitRepo
}

// Match reports whether fullPath (with basename name) is ignored by active .gitignore/.sonarignore rules.
func (s *ignoreStack) Match(fullPath, name string, isDir bool) bool {
	cleanSlash := filepath.ToSlash(filepath.Clean(fullPath))
	s.popTo(cleanSlash)
	return matchFrames(s.frames, cleanSlash, name, isDir)
}

// EnterDir loads any .git/info/exclude, .gitignore (when inside a git repo), and .sonarignore
// rules present in dir and pushes a frame onto the stack.
func (s *ignoreStack) EnterDir(dir string) {
	cleanDir := filepath.Clean(dir)
	cleanSlash := filepath.ToSlash(cleanDir)
	s.popTo(cleanSlash)

	parentInGit := s.inGitRepo()
	isRepoRoot, isGitDir := detectGitRoot(cleanDir)
	inGit := parentInGit || isRepoRoot
	scopes := loadDirIgnoreScopes(cleanDir, inGit, isGitDir)
	if (inGit && !parentInGit) || len(scopes) > 0 {
		s.frames = append(s.frames, dirIgnoreFrame{
			dir:       cleanSlash,
			prefix:    dirPrefix(cleanSlash),
			inGitRepo: inGit,
			scopes:    scopes,
		})
	}
}

// isIgnoredByRepoRules performs a standalone check for a single path (used by fsnotify watcher),
// checking both the path itself and every ancestor directory up to stopRoot against active
// .gitignore, .git/info/exclude, and .sonarignore files.
func isIgnoredByRepoRules(stopRoot, fullPath string, isDir bool) bool {
	cleanStop := filepath.Clean(stopRoot)
	cleanPath := filepath.Clean(fullPath)
	if cleanPath == cleanStop {
		return false
	}
	st := newIgnoreStack(cleanStop)
	st.EnterDir(cleanStop)

	rel, err := filepath.Rel(cleanStop, cleanPath)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := cleanStop
	for i, seg := range parts {
		cur = filepath.Join(cur, seg)
		segIsDir := true
		if i == len(parts)-1 {
			segIsDir = isDir
		}
		if st.Match(cur, seg, segIsDir) {
			return true
		}
		if segIsDir && i < len(parts)-1 {
			st.EnterDir(cur)
		}
	}
	return false
}

func detectGitRoot(dir string) (isRepoRoot bool, isGitDir bool) {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil {
		return false, false
	}
	return true, info.IsDir()
}

func loadDirIgnoreScopes(dir string, inGitRepo bool, hasGitDir bool) []ignoreScope {
	var scopes []ignoreScope
	baseSlash := filepath.ToSlash(filepath.Clean(dir))
	if hasGitDir {
		if sc, ok := parseIgnoreFile(filepath.Join(dir, ".git", "info", "exclude"), baseSlash); ok {
			scopes = append(scopes, sc)
		}
	}
	if inGitRepo {
		if sc, ok := parseIgnoreFile(filepath.Join(dir, ".gitignore"), baseSlash); ok {
			scopes = append(scopes, sc)
		}
	}
	if sc, ok := parseIgnoreFile(filepath.Join(dir, ".sonarignore"), baseSlash); ok {
		scopes = append(scopes, sc)
	}
	return scopes
}

func parseIgnoreFile(filePath, baseSlash string) (ignoreScope, bool) {
	f, err := os.Open(filePath)
	if err != nil {
		return ignoreScope{}, false
	}
	defer f.Close()

	rules := parseIgnoreReader(io.LimitReader(f, maxIgnoreFileBytes))
	if len(rules) == 0 {
		return ignoreScope{}, false
	}
	return ignoreScope{
		baseDir:    baseSlash,
		basePrefix: dirPrefix(baseSlash),
		rules:      rules,
	}, true
}

func parseIgnoreReader(r io.Reader) []ignoreRule {
	var rules []ignoreRule
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if rule, ok := parseIgnoreLine(sc.Text()); ok {
			rules = append(rules, rule)
		}
	}
	return rules
}

func parseIgnoreLine(raw string) (ignoreRule, bool) {
	line := strings.TrimSuffix(raw, "\r")
	line = trimTrailingUnescapedSpaces(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}

	var rule ignoreRule
	if strings.HasPrefix(line, "!") {
		rule.negated = true
		line = line[1:]
	} else if strings.HasPrefix(line, `\#`) || strings.HasPrefix(line, `\!`) {
		line = line[1:]
	}
	line = strings.ReplaceAll(line, `\ `, " ")
	if line == "" {
		return ignoreRule{}, false
	}

	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimRight(line, "/")
		if line == "" {
			return ignoreRule{}, false
		}
	}

	anchored := false
	if strings.HasPrefix(line, "/") {
		anchored = true
		line = strings.TrimLeft(line, "/")
	} else if strings.Contains(line, "/") {
		anchored = true
	}
	if line == "" {
		return ignoreRule{}, false
	}

	rule.pattern = line
	if !anchored {
		if !hasGlobMeta(line) {
			rule.kind = ruleLiteralName
		} else if strings.HasPrefix(line, "*.") && !hasGlobMeta(line[1:]) {
			rule.kind = ruleExtSuffix
			rule.pattern = line[1:] // ".ext"
		} else {
			rule.kind = ruleBaseGlob
		}
		return rule, true
	}

	if !hasGlobMeta(line) {
		rule.kind = ruleAnchoredLit
		return rule, true
	}
	rule.kind = ruleAnchoredGlob
	rule.segs = strings.Split(line, "/")
	return rule, true
}

func trimTrailingUnescapedSpaces(s string) string {
	end := len(s)
	for end > 0 && (s[end-1] == ' ' || s[end-1] == '\t') {
		bs := 0
		for i := end - 2; i >= 0 && s[i] == '\\'; i-- {
			bs++
		}
		if bs%2 == 1 {
			break
		}
		end--
	}
	return s[:end]
}

func hasGlobMeta(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func dirPrefix(slashDir string) string {
	if strings.HasSuffix(slashDir, "/") {
		return slashDir
	}
	return slashDir + "/"
}

func matchFrames(frames []dirIgnoreFrame, cleanSlash, name string, isDir bool) bool {
	ignored := false
	for fi := range frames {
		for si := range frames[fi].scopes {
			sc := &frames[fi].scopes[si]
			if !strings.HasPrefix(cleanSlash, sc.basePrefix) {
				continue
			}
			rel := cleanSlash[len(sc.basePrefix):]
			if rel == "" {
				continue
			}
			var relSegs []string
			for ri := range sc.rules {
				r := &sc.rules[ri]
				if r.dirOnly && !isDir {
					continue
				}
				if matchIgnoreRule(r, name, rel, &relSegs) {
					ignored = !r.negated
				}
			}
		}
	}
	return ignored
}

func matchIgnoreRule(r *ignoreRule, name, rel string, relSegs *[]string) bool {
	switch r.kind {
	case ruleLiteralName:
		return name == r.pattern
	case ruleExtSuffix:
		return strings.HasSuffix(name, r.pattern)
	case ruleBaseGlob:
		ok, err := path.Match(r.pattern, name)
		return err == nil && ok
	case ruleAnchoredLit:
		return rel == r.pattern
	case ruleAnchoredGlob:
		if *relSegs == nil {
			*relSegs = strings.Split(rel, "/")
		}
		return matchGlobSegments(r.segs, *relSegs)
	default:
		return false
	}
}

func matchGlobSegments(patSegs, pathSegs []string) bool {
	return matchGlobSegRec(patSegs, pathSegs, 0, 0)
}

func matchGlobSegRec(patSegs, pathSegs []string, pi, si int) bool {
	for pi < len(patSegs) {
		p := patSegs[pi]
		if p == "**" {
			// Skip consecutive "**" segments.
			for pi+1 < len(patSegs) && patSegs[pi+1] == "**" {
				pi++
			}
			// Trailing "**" (e.g. "foo/**") matches everything inside "foo" (>= 1 segment),
			// while standalone "**" matches any path.
			if pi == len(patSegs)-1 {
				if pi == 0 {
					return true
				}
				return si < len(pathSegs)
			}
			// Match 0 or more path segments.
			for k := si; k <= len(pathSegs); k++ {
				if matchGlobSegRec(patSegs, pathSegs, pi+1, k) {
					return true
				}
			}
			return false
		}
		if si >= len(pathSegs) {
			return false
		}
		ok, err := path.Match(p, pathSegs[si])
		if err != nil || !ok {
			return false
		}
		pi++
		si++
	}
	return si == len(pathSegs)
}
