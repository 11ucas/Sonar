package mainwin

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	FavKindHome         = favorites.KindHome
	FavKindDesktop      = favorites.KindDesktop
	FavKindDownloads    = favorites.KindDownloads
	FavKindDocuments    = favorites.KindDocuments
	FavKindPictures     = favorites.KindPictures
	FavKindPhotos       = favorites.KindPhotos
	FavKindVideos       = favorites.KindVideos
	FavKindAudio        = favorites.KindAudio
	FavKindApplications = favorites.KindApplications
	FavKindProjects     = favorites.KindProjects
	FavKindCustom       = favorites.KindCustom
)

type favoriteItem struct {
	Kind     string
	Label    string
	Path     string
	Icon     *ui.SVG
	ReadOnly bool
}

type favoriteCandidate = favorites.Candidate

type favoritesSnapshot = favorites.Snapshot

func normalizeFavoriteKind(kind string) string {
	return favorites.NormalizeKind(kind)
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
	case FavKindPhotos:
		return theme.IconImage
	case FavKindVideos:
		return theme.IconVideo
	case FavKindAudio:
		return theme.IconAudio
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
	case FavKindPhotos:
		return p.IconRose
	case FavKindVideos:
		return p.IconIndigo
	case FavKindAudio:
		return p.IconTeal
	case FavKindApplications:
		return p.IconCyan
	case FavKindProjects:
		return p.IconViolet
	default:
		return p.IconFolderT
	}
}

func favoriteDisplayFallback(path, label string) string {
	return favorites.DisplayFallback(path, label)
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

func favoriteItemsFromProvider(items []provider.Favorite, hostID provider.HostID, targetOS string) []favoriteItem {
	out := make([]favoriteItem, 0, len(items))
	for _, it := range items {
		kind := normalizeFavoriteKind(it.Kind)
		clean := cleanPathForHost(hostID, it.Path)
		if clean == "" {
			continue
		}
		out = append(out, favoriteItem{
			Kind:     kind,
			Label:    favorites.DisplayFallbackForOS(clean, it.Label, targetOS),
			Path:     clean,
			Icon:     favoriteIconForKind(kind),
			ReadOnly: it.ReadOnly,
		})
	}
	return out
}

func materializeFavorites(candidates []favoriteCandidate, allowMissingHome bool) []favoriteItem {
	return favoriteItemsFromProvider(favorites.Materialize(candidates, allowMissingHome), provider.LocalHostID, runtime.GOOS)
}

func resolveFavorites(home string, snap favoritesSnapshot) []favoriteItem {
	return favoriteItemsFromProvider(favorites.Resolve(home, snap), provider.LocalHostID, runtime.GOOS)
}

func parseXDGUserDirs(content, home string) map[string]string {
	return favorites.ParseXDGUserDirs(content, home)
}

func sameDirPath(a, b string) bool {
	return favorites.SameDirPath(a, b)
}

func inferFavoriteKind(home, dirPath string) string {
	return favorites.InferKind(home, dirPath)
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

func (a *App) hostOS(hostID provider.HostID) string {
	if hostID == "" || hostID == provider.LocalHostID {
		return a.platformOS()
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			if fp, ok := p.(provider.HostFavoritesProvider); ok {
				if osName := strings.TrimSpace(fp.HostOS()); osName != "" {
					return osName
				}
			}
			if hp, ok := p.(provider.HostOSProvider); ok {
				if osName := strings.TrimSpace(hp.HostOS()); osName != "" {
					return osName
				}
			}
		}
	}
	return ""
}

type sshProbeAttempt struct {
	provider provider.FileProvider
	epoch    uint64
}

func (a *App) favoriteHostKind(hostID provider.HostID) string {
	if hostID == provider.LocalHostID {
		return "local"
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			return p.Kind()
		}
	}
	if isS3Host(hostID) {
		return "s3"
	}
	return ""
}

func (a *App) supportsEditableRemoteFavorites(hostID provider.HostID) bool {
	if hostID == "" || hostID == provider.LocalHostID {
		return false
	}
	switch a.favoriteHostKind(hostID) {
	case "ssh", "s3":
		return true
	default:
		return false
	}
}

func (a *App) canEditFavoritesForHost(hostID provider.HostID) bool {
	return hostID == provider.LocalHostID || a.supportsEditableRemoteFavorites(hostID)
}

func (a *App) cleanFavoritePathForHost(hostID provider.HostID, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if hostID == provider.LocalHostID {
		clean := filepath.Clean(raw)
		if clean == "." {
			return ""
		}
		return clean
	}
	if a.favoriteHostKind(hostID) == "s3" {
		if raw == "/" {
			return "/"
		}
		clean := path.Clean(raw)
		if clean == "." {
			return ""
		}
		if !strings.HasPrefix(clean, "/") {
			clean = "/" + clean
		}
		return clean
	}
	return cleanPathForHost(hostID, raw)
}

func (a *App) favoriteDisplayFallbackForHost(hostID provider.HostID, p, label string) string {
	if s := strings.TrimSpace(label); s != "" {
		return s
	}
	if hostID == provider.LocalHostID {
		return favoriteDisplayFallback(p, "")
	}
	if a.favoriteHostKind(hostID) == "s3" {
		return favorites.DisplayFallbackForOS(s3prov.DisplayPath(p), "", "linux")
	}
	return favorites.DisplayFallbackForOS(p, "", a.hostOS(hostID))
}

func (a *App) favoriteDisplayPathForHost(hostID provider.HostID, p string) string {
	if a.favoriteHostKind(hostID) == "s3" {
		return s3prov.DisplayPath(p)
	}
	return p
}

func (a *App) favoriteItemsFromConfig(hostID provider.HostID, items []config.FavoriteConfig) []favoriteItem {
	out := make([]favoriteItem, 0, len(items))
	for _, fc := range items {
		kind := normalizeFavoriteKind(fc.Kind)
		clean := a.cleanFavoritePathForHost(hostID, fc.Path)
		if clean == "" {
			continue
		}
		out = append(out, favoriteItem{
			Kind:  kind,
			Label: a.favoriteDisplayFallbackForHost(hostID, clean, fc.Label),
			Path:  clean,
			Icon:  favoriteIconForKind(kind),
		})
	}
	return out
}

func (a *App) defaultHostFavoriteConfigs(hostID provider.HostID) []config.FavoriteConfig {
	if !a.supportsEditableRemoteFavorites(hostID) {
		return nil
	}
	home := a.cleanFavoritePathForHost(hostID, a.hostHomeDir(hostID))
	if home == "" {
		return nil
	}
	return []config.FavoriteConfig{{Path: home, Kind: FavKindHome}}
}

func (a *App) hostFavoriteConfigs(hostID provider.HostID) []config.FavoriteConfig {
	if a.eng == nil {
		return nil
	}
	initialized, items := a.eng.HostFavoritesSnapshot(hostID)
	if initialized {
		return items
	}
	return a.defaultHostFavoriteConfigs(hostID)
}

func (a *App) snapshotFavoritesConfig() favoritesSnapshot {
	if a.eng == nil {
		return favoritesSnapshot{}
	}
	return a.eng.FavoritesSnapshot()
}

func (a *App) favoriteDisplayLabel(item favoriteItem) string {
	return a.favoriteDisplayLabelForHost(provider.LocalHostID, item)
}

func (a *App) favoriteDisplayLabelForHost(hostID provider.HostID, item favoriteItem) string {
	return a.tr.FavoriteLabelForKindOnPlatform(item.Kind, item.Label, a.hostOS(hostID))
}

// favoriteHomeBadgeForHost returns the directory basename to render as a capsule
// next to the Home favorite item (e.g. "lucas" for /Users/lucas).
func (a *App) favoriteHomeBadgeForHost(hostID provider.HostID, item favoriteItem) string {
	if item.Kind != FavKindHome {
		return ""
	}
	raw := strings.TrimSpace(item.Path)
	if raw == "" {
		return ""
	}
	var base string
	if hostID == provider.LocalHostID && a.hostOS(hostID) != "windows" {
		clean := filepath.Clean(raw)
		if clean == "" || clean == "." || clean == string(filepath.Separator) {
			return ""
		}
		base = filepath.Base(clean)
	} else {
		norm := strings.ReplaceAll(raw, "\\", "/")
		clean := path.Clean(norm)
		if clean == "" || clean == "." || clean == "/" || strings.HasSuffix(clean, ":") {
			return ""
		}
		base = path.Base(clean)
	}
	if base == "" || base == "." || base == "/" || strings.HasSuffix(base, ":") {
		return ""
	}
	return base
}

// favoritesForHost returns the sidebar locations for a host and lazily probes
// SSH defaults when needed. favoritesForSidebarHost is the non-probing variant
// used to render the global Favorites list without triggering network probes
// for every registered host.
func (a *App) favoritesForHost(hostID provider.HostID) ([]favoriteItem, bool) {
	return a.favoritesForHostWithProbe(hostID, true)
}

func (a *App) favoritesForSidebarHost(hostID provider.HostID) ([]favoriteItem, bool) {
	return a.favoritesForHostWithProbe(hostID, false)
}

func (a *App) favoritesForHostWithProbe(hostID provider.HostID, probe bool) ([]favoriteItem, bool) {
	if hostID == provider.LocalHostID {
		return a.favorites, a.favoritesLoading
	}

	if a.supportsEditableRemoteFavorites(hostID) {
		initialized := false
		if a.eng != nil {
			initialized, _ = a.eng.HostFavoritesSnapshot(hostID)
		}
		if !initialized {
			if a.favoriteHostKind(hostID) == "ssh" {
				if probe {
					a.maybeProbeSSHDefaults(hostID)
				} else {
					return nil, false
				}
			} else if !probe {
				return a.favoriteItemsFromConfig(hostID, a.defaultHostFavoriteConfigs(hostID)), false
			}
		}
		return a.favoriteItemsFromConfig(hostID, a.hostFavoriteConfigs(hostID)), false
	}

	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			if fp, ok := p.(provider.HostFavoritesProvider); ok {
				if remoteFavs, known := fp.HostFavorites(); known {
					return favoriteItemsFromProvider(remoteFavs, hostID, fp.HostOS()), false
				}
			}
		}
	}

	if !probe {
		return nil, false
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

// refreshRemoteHostMetadataAsync asynchronously refreshes OS, capabilities, and
// sidebar favorites for a paired desktop daemon host without blocking the UI.
func (a *App) refreshRemoteHostMetadataAsync(hostID provider.HostID) {
	if hostID == "" || hostID == provider.LocalHostID || a.eng == nil || a.eng.Registry == nil {
		return
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return
	}
	if _, ok := p.(*remote.DaemonProvider); !ok {
		return
	}
	a.hostMetaMu.Lock()
	if a.hostMetaRefreshing == nil {
		a.hostMetaRefreshing = make(map[provider.HostID]bool)
	}
	if a.hostMetaRefreshing[hostID] {
		a.hostMetaMu.Unlock()
		return
	}
	a.hostMetaRefreshing[hostID] = true
	a.hostMetaMu.Unlock()

	go func() {
		defer func() {
			a.hostMetaMu.Lock()
			delete(a.hostMetaRefreshing, hostID)
			a.hostMetaMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.eng.RefreshHostCapabilities(ctx, hostID)
	}()
}

func (a *App) isFavoritePath(dirPath string) bool {
	for _, fav := range a.favorites {
		if sameDirPath(fav.Path, dirPath) {
			return true
		}
	}
	return false
}

func (a *App) isFavoritePathForHost(hostID provider.HostID, dirPath string) bool {
	if hostID == provider.LocalHostID {
		return a.isFavoritePath(dirPath)
	}
	if !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	clean := a.cleanFavoritePathForHost(hostID, dirPath)
	if clean == "" {
		return false
	}
	for _, fc := range a.hostFavoriteConfigs(hostID) {
		if samePathForHost(hostID, fc.Path, clean) {
			return true
		}
	}
	return false
}

// advertisedFavoriteItemForHostPath returns the localized favorite item
// advertised by a remote host when dirPath exactly matches its path.
func (a *App) advertisedFavoriteItemForHostPath(hostID provider.HostID, dirPath string) (favoriteItem, bool) {
	if hostID == "" || hostID == provider.LocalHostID || a.eng == nil || a.eng.Registry == nil {
		return favoriteItem{}, false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return favoriteItem{}, false
	}
	fp, ok := p.(provider.HostFavoritesProvider)
	if !ok {
		return favoriteItem{}, false
	}
	favs, known := fp.HostFavorites()
	if !known {
		return favoriteItem{}, false
	}
	clean := cleanPathForHost(hostID, dirPath)
	for _, fav := range favs {
		if samePathForHost(hostID, fav.Path, clean) {
			items := favoriteItemsFromProvider([]provider.Favorite{fav}, hostID, fp.HostOS())
			if len(items) == 1 {
				return items[0], true
			}
		}
	}
	return favoriteItem{}, false
}

// isReadOnlyPathForHost reports whether the host marks dir as a read-only
// location (for example Android media collections).
func (a *App) isReadOnlyPathForHost(hostID provider.HostID, dir string) bool {
	if hostID == "" || hostID == provider.LocalHostID || a.eng == nil || a.eng.Registry == nil {
		return false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return false
	}
	if ro, ok := p.(provider.ReadOnlyPathProvider); ok {
		return ro.IsReadOnlyPath(dir)
	}
	return false
}

func (a *App) favoriteLabelForHostPath(hostID provider.HostID, dirPath string) string {
	if hostID == provider.LocalHostID {
		clean := filepath.Clean(strings.TrimSpace(dirPath))
		for _, fav := range a.favorites {
			if sameDirPath(fav.Path, clean) {
				return a.favoriteDisplayLabel(fav)
			}
		}
		if clean == "" || clean == "." {
			return ""
		}
		return favoriteDisplayFallback(clean, "")
	}
	clean := a.cleanFavoritePathForHost(hostID, dirPath)
	for _, item := range a.favoriteItemsFromConfig(hostID, a.hostFavoriteConfigs(hostID)) {
		if samePathForHost(hostID, item.Path, clean) {
			return a.favoriteDisplayLabelForHost(hostID, item)
		}
	}
	if item, ok := a.advertisedFavoriteItemForHostPath(hostID, clean); ok {
		return a.favoriteDisplayLabelForHost(hostID, item)
	}
	if clean == "" {
		return ""
	}
	return a.favoriteDisplayFallbackForHost(hostID, clean, "")
}

func (a *App) ensureFavoritesPersisted() {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	snap := a.eng.FavoritesSnapshot()
	if snap.Initialized {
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
	a.eng.SetFavorites(true, persisted)
}

func (a *App) rebuildFavoritesFromConfig() {
	a.favorites = resolveFavorites(a.homeDir, a.snapshotFavoritesConfig())
	a.favoritesLoading = false
	a.favoritesSkeleton.reset()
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

	snap := a.eng.FavoritesSnapshot()
	// Guard against duplicate entry already present in persisted config.
	for _, existing := range snap.Items {
		if sameDirPath(existing.Path, clean) {
			a.rebuildFavoritesFromConfig()
			a.statusNote = a.tf("note.favorite_exists", displayName)
			return false
		}
	}

	next := append(snap.Items, cfgItem)
	a.eng.SetFavorites(true, next)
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
	snap := a.eng.FavoritesSnapshot()
	kept := make([]config.FavoriteConfig, 0, len(snap.Items))
	removed := false
	for _, existing := range snap.Items {
		if sameDirPath(existing.Path, clean) {
			removed = true
			continue
		}
		kept = append(kept, existing)
	}
	if !removed {
		return false
	}

	a.eng.SetFavorites(true, kept)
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
	if visibleIdx < 0 {
		return false
	}
	oldFavs := append([]favoriteItem(nil), a.favorites...)
	targetVisible := visibleIdx + delta
	if !a.moveFavoriteToIndex(dirPath, targetVisible) {
		return false
	}
	step := a.favDrag.effectiveStep()
	a.favDrag.seedReorderTransition(oldFavs, a.favorites, "", 0, step)
	return true
}

func (a *App) moveFavoriteToIndex(dirPath string, targetVisible int) bool {
	visibleIdx := -1
	for i, fav := range a.favorites {
		if sameDirPath(fav.Path, dirPath) {
			visibleIdx = i
			break
		}
	}
	if visibleIdx < 0 || targetVisible < 0 || targetVisible >= len(a.favorites) || visibleIdx == targetVisible {
		return false
	}

	srcPath := a.favorites[visibleIdx].Path
	dstPath := a.favorites[targetVisible].Path

	a.ensureFavoritesPersisted()
	snap := a.eng.FavoritesSnapshot()
	cfgSrc, cfgDst := -1, -1
	for i, fc := range snap.Items {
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

	moved := snap.Items[cfgSrc]
	if cfgSrc < cfgDst {
		copy(snap.Items[cfgSrc:cfgDst], snap.Items[cfgSrc+1:cfgDst+1])
	} else {
		copy(snap.Items[cfgDst+1:cfgSrc+1], snap.Items[cfgDst:cfgSrc])
	}
	snap.Items[cfgDst] = moved

	a.eng.SetFavorites(true, snap.Items)
	a.rebuildFavoritesFromConfig()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) resetDefaultFavorites() {
	if a.eng != nil {
		a.eng.SetFavorites(false, nil)
	}
	a.rebuildFavoritesFromConfig()
	a.statusNote = a.t("note.favorites_reset")
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) addFavoriteForHost(hostID provider.HostID, dirPath string) {
	if hostID == provider.LocalHostID {
		a.addFavorite(dirPath)
		return
	}
	if !a.supportsEditableRemoteFavorites(hostID) {
		return
	}
	a.addRemoteFavoriteAsync(hostID, dirPath)
}

func (a *App) removeFavoriteForHost(hostID provider.HostID, dirPath string) bool {
	if hostID == provider.LocalHostID {
		return a.removeFavorite(dirPath)
	}
	if !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	return a.removeRemoteFavorite(hostID, dirPath)
}

func (a *App) moveFavoriteForHost(hostID provider.HostID, dirPath string, delta int) bool {
	if hostID == provider.LocalHostID {
		return a.moveFavorite(dirPath, delta)
	}
	if !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	return a.moveRemoteFavorite(hostID, dirPath, delta)
}

func (a *App) moveFavoriteToIndexForHost(hostID provider.HostID, dirPath string, targetVisible int) bool {
	if hostID == provider.LocalHostID {
		return a.moveFavoriteToIndex(dirPath, targetVisible)
	}
	if !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	return a.moveRemoteFavoriteToIndex(hostID, dirPath, targetVisible)
}

func (a *App) resetDefaultFavoritesForHost(hostID provider.HostID) {
	if hostID == provider.LocalHostID {
		a.resetDefaultFavorites()
		return
	}
	if !a.supportsEditableRemoteFavorites(hostID) || a.eng == nil {
		return
	}
	a.eng.ClearHostFavorites(hostID)
	a.statusNote = a.t("note.favorites_reset")
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	if a.favoriteHostKind(hostID) == "ssh" {
		a.hostMetaMu.Lock()
		delete(a.sshProbeAttempted, hostID)
		a.hostMetaMu.Unlock()
		a.maybeProbeSSHDefaults(hostID)
	}
}

func (a *App) addRemoteFavoriteAsync(hostID provider.HostID, rawPath string) {
	if a.eng == nil || a.eng.Registry == nil {
		return
	}
	clean := a.cleanFavoritePathForHost(hostID, rawPath)
	if clean == "" {
		return
	}
	displayName := a.favoriteDisplayFallbackForHost(hostID, clean, "")
	if a.isFavoritePathForHost(hostID, clean) {
		a.statusNote = a.tf("note.favorite_exists", displayName)
		return
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return
	}
	if !prov.Online() {
		a.statusNote = a.t("note.favorite_host_offline")
		return
	}
	displayPath := a.favoriteDisplayPathForHost(hostID, clean)
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		ent, err := prov.Stat(ctx, clean)
		cancel()
		apply := func() {
			cur, exists := a.eng.Registry.Get(hostID)
			if !exists || cur != prov {
				return
			}
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					a.statusNote = a.tf("note.path_not_found", displayPath)
				} else {
					a.statusNote = err.Error()
				}
				return
			}
			if !ent.IsDir {
				a.statusNote = a.tf("note.path_not_found", displayPath)
				return
			}
			a.addRemoteFavoriteValidated(hostID, clean)
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	a.runFavoriteAsync(run)
}

func (a *App) addRemoteFavoriteValidated(hostID provider.HostID, clean string) bool {
	if a.eng == nil || !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	displayName := a.favoriteDisplayFallbackForHost(hostID, clean, "")
	if a.isFavoritePathForHost(hostID, clean) {
		a.statusNote = a.tf("note.favorite_exists", displayName)
		return false
	}
	base := a.hostFavoriteConfigs(hostID)
	next := append([]config.FavoriteConfig(nil), base...)
	next = append(next, config.FavoriteConfig{
		Path:  clean,
		Label: displayName,
		Kind:  FavKindCustom,
	})
	a.eng.SetHostFavorites(hostID, true, next)
	lbl := a.tr.FavoriteLabelForKindOnPlatform(FavKindCustom, displayName, a.hostOS(hostID))
	a.statusNote = a.tf("note.favorite_added", lbl)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) removeRemoteFavorite(hostID provider.HostID, rawPath string) bool {
	if a.eng == nil || !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	clean := a.cleanFavoritePathForHost(hostID, rawPath)
	if clean == "" {
		return false
	}
	removedLabel := a.favoriteLabelForHostPath(hostID, clean)
	base := a.hostFavoriteConfigs(hostID)
	kept := make([]config.FavoriteConfig, 0, len(base))
	removed := false
	for _, fc := range base {
		if samePathForHost(hostID, fc.Path, clean) {
			removed = true
			continue
		}
		kept = append(kept, fc)
	}
	if !removed {
		return false
	}
	a.eng.SetHostFavorites(hostID, true, kept)
	if removedLabel == "" {
		removedLabel = a.favoriteDisplayFallbackForHost(hostID, clean, "")
	}
	a.statusNote = a.tf("note.favorite_removed", removedLabel)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) moveRemoteFavorite(hostID provider.HostID, rawPath string, delta int) bool {
	if delta == 0 || !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	clean := a.cleanFavoritePathForHost(hostID, rawPath)
	visible := a.favoriteItemsFromConfig(hostID, a.hostFavoriteConfigs(hostID))
	idx := -1
	for i, item := range visible {
		if samePathForHost(hostID, item.Path, clean) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	return a.moveRemoteFavoriteToIndex(hostID, clean, idx+delta)
}

func (a *App) moveRemoteFavoriteToIndex(hostID provider.HostID, rawPath string, targetVisible int) bool {
	if a.eng == nil || !a.supportsEditableRemoteFavorites(hostID) {
		return false
	}
	clean := a.cleanFavoritePathForHost(hostID, rawPath)
	base := a.hostFavoriteConfigs(hostID)
	if len(base) < 2 || targetVisible < 0 || targetVisible >= len(base) {
		return false
	}
	src := -1
	for i, fc := range base {
		if samePathForHost(hostID, a.cleanFavoritePathForHost(hostID, fc.Path), clean) {
			src = i
			break
		}
	}
	if src < 0 || src == targetVisible {
		return false
	}
	moved := base[src]
	if src < targetVisible {
		copy(base[src:targetVisible], base[src+1:targetVisible+1])
	} else {
		copy(base[targetVisible+1:src+1], base[targetVisible:src])
	}
	base[targetVisible] = moved
	a.eng.SetHostFavorites(hostID, true, base)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) runFavoriteAsync(fn func()) {
	if a.favoriteAsyncFn != nil {
		a.favoriteAsyncFn(fn)
		return
	}
	go fn()
}

func (a *App) maybeProbeSSHDefaults(hostID provider.HostID) {
	if a.eng == nil || a.eng.Registry == nil || a.favoriteHostKind(hostID) != "ssh" {
		return
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok || !p.Online() {
		return
	}
	prober, ok := p.(provider.DefaultFavoritesProber)
	if !ok {
		return
	}
	if initialized, _ := a.eng.HostFavoritesSnapshot(hostID); initialized {
		return
	}
	epoch := uint64(0)
	if cg, ok := p.(interface{ ConnectionGeneration() uint64 }); ok {
		epoch = cg.ConnectionGeneration()
	}
	a.hostMetaMu.Lock()
	if a.sshProbeInFlight == nil {
		a.sshProbeInFlight = make(map[provider.HostID]bool)
	}
	if a.sshProbeAttempted == nil {
		a.sshProbeAttempted = make(map[provider.HostID]sshProbeAttempt)
	}
	if a.sshProbeInFlight[hostID] {
		a.hostMetaMu.Unlock()
		return
	}
	if prev, ok := a.sshProbeAttempted[hostID]; ok && prev.provider == p && prev.epoch == epoch {
		a.hostMetaMu.Unlock()
		return
	}
	a.sshProbeInFlight[hostID] = true
	a.sshProbeAttempted[hostID] = sshProbeAttempt{provider: p, epoch: epoch}
	a.hostMetaMu.Unlock()

	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		favs, err := prober.ProbeDefaultFavorites(ctx)
		cancel()
		apply := func() {
			a.hostMetaMu.Lock()
			delete(a.sshProbeInFlight, hostID)
			a.hostMetaMu.Unlock()
			if err != nil {
				return
			}
			cur, exists := a.eng.Registry.Get(hostID)
			if !exists || cur != p {
				return
			}
			if initialized, _ := a.eng.HostFavoritesSnapshot(hostID); initialized {
				return
			}
			items := make([]config.FavoriteConfig, 0, len(favs))
			for _, fav := range favs {
				clean := a.cleanFavoritePathForHost(hostID, fav.Path)
				if clean == "" {
					continue
				}
				kind := normalizeFavoriteKind(fav.Kind)
				label := ""
				if kind == FavKindCustom {
					label = a.favoriteDisplayFallbackForHost(hostID, clean, fav.Label)
				}
				items = append(items, config.FavoriteConfig{Path: clean, Label: label, Kind: kind})
			}
			if len(items) == 0 {
				items = a.defaultHostFavoriteConfigs(hostID)
			}
			a.eng.SetHostFavorites(hostID, true, items)
			a.saveConfigAsync()
			a.notifyPrefsChanged()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	a.runFavoriteAsync(run)
}

func (a *App) payloadFavoriteDirsForHost(t *Tab, payload DragPayload) []string {
	if t == nil {
		return nil
	}
	if t.HostID == provider.LocalHostID {
		return a.payloadLocalDirs(payload)
	}
	if !a.supportsEditableRemoteFavorites(t.HostID) || payload.HostID != t.HostID || len(payload.Paths) == 0 {
		return nil
	}
	if len(payload.Paths) == 1 {
		if !payload.IsDir {
			return nil
		}
		clean := a.cleanFavoritePathForHost(t.HostID, payload.Paths[0])
		if clean == "" {
			return nil
		}
		return []string{clean}
	}
	dirs := make(map[string]bool)
	add := func(e provider.Entry) {
		if !e.IsDir {
			return
		}
		if clean := a.cleanFavoritePathForHost(t.HostID, e.Path); clean != "" {
			dirs[clean] = true
		}
	}
	for _, e := range t.Entries {
		add(e)
	}
	for _, e := range t.Filtered {
		add(e)
	}
	for _, row := range t.TreeRows {
		if row.Kind == TreeRowEntry {
			add(row.Entry)
		}
	}
	for _, e := range a.selectedEntries(t) {
		add(e)
	}
	out := make([]string, 0, len(payload.Paths))
	seen := make(map[string]bool, len(payload.Paths))
	for _, p := range payload.Paths {
		clean := a.cleanFavoritePathForHost(t.HostID, p)
		if clean == "" || !dirs[clean] || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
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

const (
	defaultFavRowStep = float32(32) // 30px sidebarRow height + 2px Column gap
)

type favoriteDragState struct {
	active            bool
	path              string
	startIdx          int
	targetIdx         int
	step              float32
	skipDraggablePath string
	dragOffsets       map[string]*ui.Point
	anim              map[string]*slotSpringAnim
	lastTick          time.Time
}

func (s *favoriteDragState) effectiveStep() float32 {
	if s.step > 0 {
		return s.step
	}
	return defaultFavRowStep
}

func (s *favoriteDragState) rowOffset(path string) *ui.Point {
	if s.dragOffsets == nil {
		s.dragOffsets = make(map[string]*ui.Point)
	}
	pt := s.dragOffsets[path]
	if pt == nil {
		pt = &ui.Point{}
		s.dragOffsets[path] = pt
	}
	return pt
}

func (s *favoriteDragState) beginFrame(c *ui.Context, favorites []favoriteItem) {
	advanceSlotSprings(s.anim, &s.lastTick, c.Now())

	if s.active {
		found := false
		if len(favorites) > 1 {
			for i, fav := range favorites {
				if fav.Path == s.path {
					s.startIdx = i
					found = true
					break
				}
			}
		}
		if !found {
			s.active = false
			s.path = ""
		}
	}
}

func (s *favoriteDragState) siblingTargetShift(idx int) float32 {
	if !s.active {
		return 0
	}
	step := s.effectiveStep()
	if s.startIdx < s.targetIdx && idx > s.startIdx && idx <= s.targetIdx {
		return -step
	}
	if s.startIdx > s.targetIdx && idx >= s.targetIdx && idx < s.startIdx {
		return step
	}
	return 0
}

func (s *favoriteDragState) stepSlotAnim(c *ui.Context, path string, target float32) float32 {
	return stepSlotSpring(c, &s.anim, path, target)
}

func (s *favoriteDragState) seedReorderTransition(oldOrder, newOrder []favoriteItem, draggedPath string, draggedVisualY, step float32) {
	if s.anim == nil {
		s.anim = make(map[string]*slotSpringAnim)
	}
	if step <= 0 {
		step = defaultFavRowStep
	}
	oldIdxByPath := make(map[string]int, len(oldOrder))
	for i, fav := range oldOrder {
		oldIdxByPath[fav.Path] = i
	}
	for newIdx, fav := range newOrder {
		oldIdx, ok := oldIdxByPath[fav.Path]
		if !ok {
			continue
		}
		var initY float32
		if fav.Path == draggedPath {
			initY = draggedVisualY - float32(newIdx-oldIdx)*step
		} else {
			var curPos float32
			if prev := s.anim[fav.Path]; prev != nil {
				curPos = prev.pos
			}
			initY = curPos + float32(oldIdx-newIdx)*step
		}
		st := s.anim[fav.Path]
		if st == nil {
			st = &slotSpringAnim{}
			s.anim[fav.Path] = st
		}
		st.pos = initY
		st.vel = 0
		st.target = 0
	}
}
