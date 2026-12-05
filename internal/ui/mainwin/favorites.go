package mainwin

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	FavKindHome         = "home"
	FavKindDesktop      = "desktop"
	FavKindDownloads    = "downloads"
	FavKindDocuments    = "documents"
	FavKindPictures     = "pictures"
	FavKindApplications = "applications"
	FavKindProjects     = "projects"
	FavKindCustom       = "custom"
)

type favoriteItem struct {
	Kind  string
	Label string
	Path  string
	Icon  *ui.SVG
}

type favoriteCandidate struct {
	Kind  string
	Label string
	Path  string
}

type favoritesSnapshot struct {
	Initialized bool
	Items       []config.FavoriteConfig
}

func normalizeFavoriteKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case FavKindHome:
		return FavKindHome
	case FavKindDesktop:
		return FavKindDesktop
	case FavKindDownloads:
		return FavKindDownloads
	case FavKindDocuments:
		return FavKindDocuments
	case FavKindPictures:
		return FavKindPictures
	case FavKindApplications:
		return FavKindApplications
	case FavKindProjects:
		return FavKindProjects
	default:
		return FavKindCustom
	}
}

func favoriteIconForKind(kind string) *ui.SVG {
	switch normalizeFavoriteKind(kind) {
	case FavKindHome:
		return theme.IconHome
	case FavKindDesktop:
		return theme.IconDevice
	case FavKindDownloads:
		return theme.IconDownload
	case FavKindDocuments:
		return theme.IconDoc
	case FavKindPictures:
		return theme.IconImage
	case FavKindApplications:
		return theme.IconGrid
	case FavKindProjects:
		return theme.IconCode
	default:
		return theme.IconFolder
	}
}

func favoriteIconColorForKind(p theme.Palette, kind string) ui.Color {
	switch normalizeFavoriteKind(kind) {
	case FavKindHome:
		return p.IconBlue
	case FavKindDesktop:
		return p.IconIndigo
	case FavKindDownloads:
		return p.IconTeal
	case FavKindDocuments:
		return p.IconAmber
	case FavKindPictures:
		return p.IconRose
	case FavKindApplications:
		return p.IconCyan
	case FavKindProjects:
		return p.IconViolet
	default:
		return p.IconFolderT
	}
}

func favoriteDisplayFallback(path, label string) string {
	if s := strings.TrimSpace(label); s != "" {
		return s
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return clean
	}
	return base
}

func initialFavorites(home string) []favoriteItem {
	if home == "" {
		return []favoriteItem{}
	}
	return []favoriteItem{{
		Kind:  FavKindHome,
		Label: "Home",
		Path:  filepath.Clean(home),
		Icon:  theme.IconHome,
	}}
}

// materializeFavorites filters candidates to existing directories and deduplicates
// entries pointing to the same physical directory via os.SameFile (handling
// case-insensitive filesystems on macOS/Windows and symlinks).
func materializeFavorites(candidates []favoriteCandidate, allowMissingHome bool) []favoriteItem {
	items := make([]favoriteItem, 0, len(candidates))
	seenPaths := make(map[string]bool, len(candidates))
	seenInfos := make([]os.FileInfo, 0, len(candidates))

	for _, cand := range candidates {
		raw := strings.TrimSpace(cand.Path)
		if raw == "" {
			continue
		}
		clean := filepath.Clean(raw)
		if seenPaths[clean] {
			continue
		}
		kind := normalizeFavoriteKind(cand.Kind)

		st, err := os.Stat(clean)
		if err != nil {
			if !(allowMissingHome && kind == FavKindHome) {
				continue
			}
		} else {
			if !st.IsDir() {
				continue
			}
			dup := false
			for _, prev := range seenInfos {
				if os.SameFile(prev, st) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			seenInfos = append(seenInfos, st)
		}

		seenPaths[clean] = true
		items = append(items, favoriteItem{
			Kind:  kind,
			Label: favoriteDisplayFallback(clean, cand.Label),
			Path:  clean,
			Icon:  favoriteIconForKind(kind),
		})
	}
	return items
}

func resolveFavorites(home string, snap favoritesSnapshot) []favoriteItem {
	if snap.Initialized {
		cands := make([]favoriteCandidate, 0, len(snap.Items))
		for _, fc := range snap.Items {
			cands = append(cands, favoriteCandidate{
				Kind:  normalizeFavoriteKind(fc.Kind),
				Label: fc.Label,
				Path:  fc.Path,
			})
		}
		return materializeFavorites(cands, false)
	}
	return materializeFavorites(platformDefaultFavoriteCandidates(home), true)
}

// parseXDGUserDirs parses the contents of ~/.config/user-dirs.dirs into a map
// of XDG_*_DIR keys to cleaned absolute directory paths.
func parseXDGUserDirs(content, home string) map[string]string {
	out := make(map[string]string)
	cleanHome := ""
	if home != "" {
		cleanHome = filepath.Clean(home)
	}

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)

		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" || val == "" {
			continue
		}

		val = unquoteXDGValue(val)
		if val == "" {
			continue
		}

		if cleanHome != "" {
			if val == "$HOME" || val == "${HOME}" {
				// XDG convention: pointing a user dir to $HOME disables that folder.
				continue
			}
			if strings.HasPrefix(val, "$HOME/") {
				val = filepath.Join(cleanHome, val[len("$HOME/"):])
			} else if strings.HasPrefix(val, "${HOME}/") {
				val = filepath.Join(cleanHome, val[len("${HOME}/"):])
			} else if !filepath.IsAbs(val) {
				val = filepath.Join(cleanHome, val)
			}
		}

		cleanVal := filepath.Clean(val)
		if cleanHome != "" && cleanVal == cleanHome {
			continue
		}
		out[key] = cleanVal
	}
	return out
}

func unquoteXDGValue(val string) string {
	if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
		inner := val[1 : len(val)-1]
		var b strings.Builder
		b.Grow(len(inner))
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) {
				i++
			}
			b.WriteByte(inner[i])
		}
		return b.String()
	}
	if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
		return val[1 : len(val)-1]
	}
	return val
}

func sameDirPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if ca == cb {
		return true
	}
	fa, errA := os.Stat(ca)
	if errA != nil {
		return false
	}
	fb, errB := os.Stat(cb)
	if errB != nil {
		return false
	}
	return os.SameFile(fa, fb)
}

func inferFavoriteKind(home, dirPath string) string {
	for _, cand := range platformDefaultFavoriteCandidates(home) {
		if sameDirPath(cand.Path, dirPath) {
			return normalizeFavoriteKind(cand.Kind)
		}
	}
	return FavKindCustom
}

func favoriteConfigFromItem(item favoriteItem) config.FavoriteConfig {
	kind := normalizeFavoriteKind(item.Kind)
	label := ""
	if kind == FavKindCustom {
		label = item.Label
	}
	return config.FavoriteConfig{
		Path:  filepath.Clean(item.Path),
		Label: label,
		Kind:  kind,
	}
}

func (a *App) platformOS() string {
	if a.chromePlatform != "" {
		return a.chromePlatform
	}
	return runtime.GOOS
}

func (a *App) snapshotFavoritesConfig() favoritesSnapshot {
	if a.eng == nil || a.eng.Config == nil {
		return favoritesSnapshot{}
	}
	return favoritesSnapshot{
		Initialized: a.eng.Config.FavoritesInitialized,
		Items:       slices.Clone(a.eng.Config.Favorites),
	}
}

func (a *App) favoriteDisplayLabel(item favoriteItem) string {
	return a.tr.FavoriteLabelForKindOnPlatform(item.Kind, item.Label, a.platformOS())
}

// favoritesForHost returns the sidebar locations for the selected host. Local
// favorites are user-configurable; remote hosts expose a single read-only home
// entry so local paths can never leak into a remote file view.
func (a *App) favoritesForHost(hostID provider.HostID) ([]favoriteItem, bool) {
	if hostID == provider.LocalHostID {
		return a.favorites, a.favoritesLoading
	}

	home := cleanPathForHost(hostID, a.hostHomeDir(hostID))
	if home == "" {
		return nil, false
	}
	return []favoriteItem{{
		Kind:  FavKindHome,
		Label: "Home",
		Path:  home,
		Icon:  theme.IconHome,
	}}, false
}

func (a *App) isFavoritePath(dirPath string) bool {
	for _, fav := range a.favorites {
		if sameDirPath(fav.Path, dirPath) {
			return true
		}
	}
	return false
}

func (a *App) ensureFavoritesPersisted() {
	if a.eng == nil || a.eng.Config == nil || a.eng.Config.FavoritesInitialized {
		return
	}
	base := a.favorites
	if a.favoritesLoading {
		base = resolveFavorites(a.homeDir, favoritesSnapshot{})
	}
	persisted := make([]config.FavoriteConfig, 0, len(base))
	for _, item := range base {
		persisted = append(persisted, favoriteConfigFromItem(item))
	}
	a.eng.Config.Favorites = persisted
	a.eng.Config.FavoritesInitialized = true
}

func (a *App) rebuildFavoritesFromConfig() {
	a.favorites = resolveFavorites(a.homeDir, a.snapshotFavoritesConfig())
	a.favoritesLoading = false
}

func (a *App) addFavorite(dirPath string) bool {
	clean := filepath.Clean(strings.TrimSpace(dirPath))
	if clean == "" || clean == "." {
		return false
	}
	st, err := os.Stat(clean)
	if err != nil || !st.IsDir() {
		a.statusNote = a.tf("note.path_not_found", clean)
		return false
	}

	displayName := favoriteDisplayFallback(clean, "")
	if a.isFavoritePath(clean) {
		a.statusNote = a.tf("note.favorite_exists", displayName)
		return false
	}

	a.ensureFavoritesPersisted()
	kind := inferFavoriteKind(a.homeDir, clean)
	cfgItem := config.FavoriteConfig{
		Path: clean,
		Kind: kind,
	}
	if kind == FavKindCustom {
		cfgItem.Label = displayName
	}

	// Guard against duplicate entry already present in persisted config.
	for _, existing := range a.eng.Config.Favorites {
		if sameDirPath(existing.Path, clean) {
			a.rebuildFavoritesFromConfig()
			a.statusNote = a.tf("note.favorite_exists", displayName)
			return false
		}
	}

	a.eng.Config.Favorites = append(a.eng.Config.Favorites, cfgItem)
	a.rebuildFavoritesFromConfig()

	lbl := a.tr.FavoriteLabelForKindOnPlatform(kind, displayName, a.platformOS())
	a.statusNote = a.tf("note.favorite_added", lbl)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) removeFavorite(dirPath string) bool {
	clean := filepath.Clean(strings.TrimSpace(dirPath))
	if clean == "" {
		return false
	}

	var removedLabel string
	for _, fav := range a.favorites {
		if sameDirPath(fav.Path, clean) {
			removedLabel = a.favoriteDisplayLabel(fav)
			break
		}
	}

	a.ensureFavoritesPersisted()
	kept := make([]config.FavoriteConfig, 0, len(a.eng.Config.Favorites))
	removed := false
	for _, existing := range a.eng.Config.Favorites {
		if sameDirPath(existing.Path, clean) {
			removed = true
			continue
		}
		kept = append(kept, existing)
	}
	if !removed {
		return false
	}

	a.eng.Config.Favorites = kept
	a.rebuildFavoritesFromConfig()
	if removedLabel == "" {
		removedLabel = favoriteDisplayFallback(clean, "")
	}
	a.statusNote = a.tf("note.favorite_removed", removedLabel)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) moveFavorite(dirPath string, delta int) bool {
	if delta == 0 {
		return false
	}
	visibleIdx := -1
	for i, fav := range a.favorites {
		if sameDirPath(fav.Path, dirPath) {
			visibleIdx = i
			break
		}
	}
	targetVisible := visibleIdx + delta
	if visibleIdx < 0 || targetVisible < 0 || targetVisible >= len(a.favorites) {
		return false
	}

	srcPath := a.favorites[visibleIdx].Path
	dstPath := a.favorites[targetVisible].Path

	a.ensureFavoritesPersisted()
	cfgSrc, cfgDst := -1, -1
	for i, fc := range a.eng.Config.Favorites {
		if cfgSrc < 0 && sameDirPath(fc.Path, srcPath) {
			cfgSrc = i
		}
		if cfgDst < 0 && sameDirPath(fc.Path, dstPath) {
			cfgDst = i
		}
	}
	if cfgSrc < 0 || cfgDst < 0 || cfgSrc == cfgDst {
		return false
	}

	a.eng.Config.Favorites[cfgSrc], a.eng.Config.Favorites[cfgDst] = a.eng.Config.Favorites[cfgDst], a.eng.Config.Favorites[cfgSrc]
	a.rebuildFavoritesFromConfig()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) resetDefaultFavorites() {
	if a.eng != nil && a.eng.Config != nil {
		a.eng.Config.Favorites = nil
		a.eng.Config.FavoritesInitialized = false
	}
	a.rebuildFavoritesFromConfig()
	a.statusNote = a.t("note.favorites_reset")
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) payloadLocalDirs(payload DragPayload) []string {
	if payload.HostID != provider.LocalHostID || len(payload.Paths) == 0 {
		return nil
	}
	var dirs []string
	for _, p := range payload.Paths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			dirs = append(dirs, filepath.Clean(p))
		}
	}
	return dirs
}
