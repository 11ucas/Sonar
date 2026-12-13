package search

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const appCatalogTTL = 60 * time.Second

// InstalledApp describes a locally installed desktop application discovered for Quick Jump.
type InstalledApp struct {
	Path        string
	Name        string   // Raw filename (e.g. "Safari.app", "code.desktop", "Slack.lnk")
	DisplayName string   // Human-friendly localized name (e.g. "Safari", "Visual Studio Code")
	Aliases     []string // Extra searchable names (e.g. English bundle name + localized name)
	IsDir       bool
	ModTime     int64
}

// AppNameResolver optionally resolves localized display names for an application path
// (e.g. macOS InfoPlist.loctable / InfoPlist.strings or Linux .desktop entries).
type AppNameResolver func(path, lang string) string

// SetAppDiscoverFn overrides installed-app discovery (primarily for tests).
func (e *Engine) SetAppDiscoverFn(fn func(lang string) []InstalledApp) {
	e.appMu.Lock()
	e.appDiscoverFn = fn
	e.appCatalog = nil
	e.appCatalogAt = time.Time{}
	e.appMu.Unlock()
}

// SetAppDirs overrides the directories scanned for installed applications.
func (e *Engine) SetAppDirs(dirs []string) {
	e.appMu.Lock()
	e.appDirsOverride = append([]string(nil), dirs...)
	e.appCatalog = nil
	e.appCatalogAt = time.Time{}
	e.appMu.Unlock()
}

// SetAppNameResolver registers an optional localized application display-name resolver.
func (e *Engine) SetAppNameResolver(fn AppNameResolver) {
	e.appMu.Lock()
	e.appNameResolver = fn
	e.appCatalog = nil
	e.appCatalogAt = time.Time{}
	e.appMu.Unlock()
}

// InvalidateAppCatalog clears the cached installed-app catalog so the next search rescans.
func (e *Engine) InvalidateAppCatalog() {
	e.appMu.Lock()
	e.appCatalog = nil
	e.appCatalogAt = time.Time{}
	e.appMu.Unlock()
}

func (e *Engine) loadInstalledApps(lang, platform string) []InstalledApp {
	if platform == "" {
		platform = runtime.GOOS
	}
	e.appMu.RLock()
	if len(e.appCatalog) > 0 && time.Since(e.appCatalogAt) < appCatalogTTL && e.appCatalogLang == lang && e.appCatalogPlatform == platform {
		cached := e.appCatalog
		e.appMu.RUnlock()
		return cached
	}
	discoverFn := e.appDiscoverFn
	dirsOverride := append([]string(nil), e.appDirsOverride...)
	resolver := e.appNameResolver
	e.appMu.RUnlock()

	var apps []InstalledApp
	if discoverFn != nil {
		apps = discoverFn(lang)
	} else {
		dirs := dirsOverride
		if len(dirs) == 0 {
			dirs = defaultAppDirs(platform, e.homeDir)
		}
		apps = scanAppDirs(dirs, platform, lang, resolver)
	}

	e.appMu.Lock()
	e.appCatalog = apps
	e.appCatalogAt = time.Now()
	e.appCatalogLang = lang
	e.appCatalogPlatform = platform
	e.appMu.Unlock()
	return apps
}

func defaultAppDirs(platform, home string) []string {
	switch platform {
	case "darwin":
		dirs := []string{
			"/Applications",
			"/System/Applications",
			"/System/Applications/Utilities",
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Applications"))
		}
		return dirs
	case "windows":
		var dirs []string
		if pd := strings.TrimSpace(os.Getenv("ProgramData")); pd != "" {
			dirs = append(dirs, filepath.Join(pd, "Microsoft", "Windows", "Start Menu", "Programs"))
		}
		if ad := strings.TrimSpace(os.Getenv("AppData")); ad != "" {
			dirs = append(dirs, filepath.Join(ad, "Microsoft", "Windows", "Start Menu", "Programs"))
		}
		if home != "" && len(dirs) == 0 {
			dirs = append(dirs, filepath.Join(home, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs"))
		}
		return dirs
	case "linux":
		dirs := []string{
			"/usr/share/applications",
			"/usr/local/share/applications",
			"/var/lib/flatpak/exports/share/applications",
		}
		if home != "" {
			dirs = append(dirs,
				filepath.Join(home, ".local", "share", "applications"),
				filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"),
			)
		}
		return dirs
	default:
		return nil
	}
}

func scanAppDirs(dirs []string, platform, lang string, resolver AppNameResolver) []InstalledApp {
	seen := make(map[string]struct{}, 128)
	var out []InstalledApp

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > 2 || dir == "" {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, de := range entries {
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			info, err := os.Stat(full)
			if err != nil {
				continue
			}
			isDir := info.IsDir()

			switch platform {
			case "darwin":
				if strings.EqualFold(filepath.Ext(name), ".app") {
					key := pathKey(full)
					if _, dup := seen[key]; dup {
						continue
					}
					seen[key] = struct{}{}
					out = append(out, buildMacInstalledApp(full, name, isDir, info.ModTime().UnixNano(), lang, resolver))
					continue // never descend inside .app bundles
				}
				if isDir && depth < 2 {
					walk(full, depth+1)
				}
			case "windows":
				if isDir {
					if depth < 2 {
						walk(full, depth+1)
					}
					continue
				}
				ext := strings.ToLower(filepath.Ext(name))
				if ext != ".lnk" && ext != ".exe" && ext != ".appref-ms" {
					continue
				}
				lower := strings.ToLower(name)
				if strings.Contains(lower, "uninstall") || strings.Contains(lower, "卸载") {
					continue
				}
				key := pathKey(full)
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				base := strings.TrimSuffix(name, filepath.Ext(name))
				out = append(out, InstalledApp{
					Path:        full,
					Name:        name,
					DisplayName: base,
					Aliases:     []string{base, name},
					IsDir:       false,
					ModTime:     info.ModTime().UnixNano(),
				})
			case "linux":
				if isDir {
					if depth < 1 {
						walk(full, depth+1)
					}
					continue
				}
				if !strings.EqualFold(filepath.Ext(name), ".desktop") {
					continue
				}
				key := pathKey(full)
				if _, dup := seen[key]; dup {
					continue
				}
				app, ok := buildLinuxInstalledApp(full, name, info.ModTime().UnixNano(), lang, resolver)
				if !ok {
					continue
				}
				seen[key] = struct{}{}
				out = append(out, app)
			}
		}
	}

	for _, d := range dirs {
		walk(d, 0)
	}
	return out
}

func buildMacInstalledApp(full, name string, isDir bool, modNs int64, lang string, resolver AppNameResolver) InstalledApp {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	display := ""
	if resolver != nil {
		display = strings.TrimSpace(resolver(full, lang))
	}
	if display == "" {
		display = base
	}
	aliases := []string{display}
	if !strings.EqualFold(base, display) {
		aliases = append(aliases, base)
	}
	if resolver != nil && lang != "en" {
		if en := strings.TrimSpace(resolver(full, "en")); en != "" && !containsFold(aliases, en) {
			aliases = append(aliases, en)
		}
	}
	return InstalledApp{
		Path:        full,
		Name:        name,
		DisplayName: display,
		Aliases:     aliases,
		IsDir:       isDir,
		ModTime:     modNs,
	}
}

func buildLinuxInstalledApp(full, name string, modNs int64, lang string, resolver AppNameResolver) (InstalledApp, bool) {
	data, err := os.ReadFile(full)
	if err != nil {
		return InstalledApp{}, false
	}
	parsed := parseDesktopAppMeta(string(data), lang)
	if parsed.hidden {
		return InstalledApp{}, false
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	display := ""
	if resolver != nil {
		display = strings.TrimSpace(resolver(full, lang))
	}
	if display == "" {
		display = parsed.displayName
	}
	if display == "" {
		display = base
	}
	var aliases []string
	for _, cand := range []string{display, parsed.defaultName, parsed.genericName, base} {
		cand = strings.TrimSpace(cand)
		if cand != "" && !containsFold(aliases, cand) {
			aliases = append(aliases, cand)
		}
	}
	return InstalledApp{
		Path:        full,
		Name:        name,
		DisplayName: display,
		Aliases:     aliases,
		IsDir:       false,
		ModTime:     modNs,
	}, true
}

type desktopAppMeta struct {
	displayName string
	defaultName string
	genericName string
	hidden      bool
}

func parseDesktopAppMeta(content, lang string) desktopAppMeta {
	var meta desktopAppMeta
	inSection := false
	langLower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(lang), "-", "_"))
	shortLang := langLower
	if idx := strings.IndexByte(shortLang, '_'); idx > 0 {
		shortLang = shortLang[:idx]
	}
	var exactLoc, shortLoc string
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inSection = line == "[Desktop Entry]"
			continue
		}
		if !inSection {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		switch {
		case key == "NoDisplay" || key == "Hidden":
			if strings.EqualFold(val, "true") {
				meta.hidden = true
			}
		case key == "Type":
			if val != "" && !strings.EqualFold(val, "Application") {
				meta.hidden = true
			}
		case key == "Name":
			meta.defaultName = val
		case key == "GenericName":
			meta.genericName = val
		case strings.HasPrefix(key, "Name[") && strings.HasSuffix(key, "]"):
			loc := strings.ToLower(strings.ReplaceAll(key[len("Name["):len(key)-1], "-", "_"))
			if loc == langLower && langLower != "" {
				exactLoc = val
			} else if shortLang != "" && (loc == shortLang || strings.HasPrefix(loc, shortLang+"_")) && shortLoc == "" {
				shortLoc = val
			}
		}
	}
	switch {
	case exactLoc != "":
		meta.displayName = exactLoc
	case shortLoc != "":
		meta.displayName = shortLoc
	default:
		meta.displayName = meta.defaultName
	}
	return meta
}

func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

// queryInstalledApps searches the local installed application catalog.
func (e *Engine) queryInstalledApps(ctx context.Context, pq ParsedQuery, lang, platform string, limit int) []Hit {
	if limit <= 0 {
		limit = DefaultAppLimit
	}
	apps := e.loadInstalledApps(lang, platform)
	if len(apps) == 0 || ctx.Err() != nil {
		return nil
	}

	var frecency map[string]float64
	if e.store != nil {
		recs := make([]store.FileRecord, len(apps))
		for i, app := range apps {
			recs[i] = store.FileRecord{HostID: string(provider.LocalHostID), Path: app.Path}
		}
		frecency, _ = e.store.LoadCandidateFrecency(ctx, recs)
	}

	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(pq.Terms)))
	hits := make([]Hit, 0, min(len(apps), limit*2))
	for _, app := range apps {
		if ctx.Err() != nil {
			break
		}
		if e.isExcludedPath(app.Path) {
			continue
		}
		frecRaw := frecency[string(provider.LocalHostID)+"\x00"+app.Path]
		frecNorm := computeFrecNorm(frecRaw)
		displayName := app.DisplayName
		if displayName == "" {
			displayName = strings.TrimSuffix(app.Name, filepath.Ext(app.Name))
		}
		score := 0.35*frecNorm + 0.05
		var matchIdx []int

		if len(tokens) > 0 {
			bestVal, bestIdx, ok := matchAppTokens(app, displayName, tokens)
			if !ok {
				continue
			}
			score += bestVal * 0.65
			matchIdx = bestIdx
		} else {
			// Empty query: boost frequently used apps, then gently favor user-installed /Applications over /System.
			if strings.HasPrefix(app.Path, "/Applications/") || (e.homeDir != "" && strings.HasPrefix(app.Path, e.homeDir)) {
				score += 0.04
			}
		}

		dispPath := app.Path
		if e.homeDir != "" && strings.HasPrefix(dispPath, e.homeDir) {
			dispPath = "~" + dispPath[len(e.homeDir):]
		}
		hits = append(hits, Hit{
			HostID:       provider.LocalHostID,
			Path:         app.Path,
			DisplayPath:  dispPath,
			Name:         app.Name,
			DisplayName:  displayName,
			IsDir:        app.IsDir,
			ModTime:      app.ModTime,
			Category:     CategoryApp,
			Score:        score,
			MatchIndices: matchIdx,
		})
	}

	slices.SortFunc(hits, func(a, b Hit) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		case strings.ToLower(a.DisplayName) != strings.ToLower(b.DisplayName):
			return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
		default:
			return strings.Compare(a.Path, b.Path)
		}
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func matchAppTokens(app InstalledApp, displayName string, tokens []string) (float64, []int, bool) {
	candidates := make([]string, 0, len(app.Aliases)+2)
	if displayName != "" {
		candidates = append(candidates, displayName)
	}
	for _, a := range app.Aliases {
		if a != "" && !containsFold(candidates, a) {
			candidates = append(candidates, a)
		}
	}
	if app.Name != "" && !containsFold(candidates, app.Name) {
		candidates = append(candidates, app.Name)
	}

	bestScore := -1.0
	var bestIndices []int
	for ci, cand := range candidates {
		lower := strings.ToLower(cand)
		total := 0.0
		var indices []int
		matchedAll := true
		for _, tok := range tokens {
			val, pos, ok := fuzzyMatchPath(lower, cand, tok)
			if !ok {
				matchedAll = false
				break
			}
			// Exact prefix or whole-word match boost for instant app launching.
			if lower == tok {
				val += 0.45
			} else if strings.HasPrefix(lower, tok) {
				val += 0.25
			}
			total += val / float64(len(tokens))
			if ci == 0 {
				indices = append(indices, pos...)
			}
		}
		if !matchedAll {
			continue
		}
		if total > bestScore {
			bestScore = total
			if ci == 0 {
				bestIndices = indices
			} else {
				bestIndices = nil
			}
		}
	}
	if bestScore < 0 {
		return 0, nil, false
	}
	return bestScore, bestIndices, true
}
