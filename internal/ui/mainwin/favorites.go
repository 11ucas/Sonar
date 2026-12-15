package mainwin

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	FavKindHome         = favorites.KindHome
	FavKindDesktop      = favorites.KindDesktop
	FavKindDownloads    = favorites.KindDownloads
	FavKindDocuments    = favorites.KindDocuments
	FavKindPictures     = favorites.KindPictures
	FavKindApplications = favorites.KindApplications
	FavKindProjects     = favorites.KindProjects
	FavKindCustom       = favorites.KindCustom
)

type favoriteItem struct {
	Kind  string
	Label string
	Path  string
	Icon  *ui.SVG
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
			Kind:  kind,
			Label: favorites.DisplayFallbackForOS(clean, it.Label, targetOS),
			Path:  clean,
			Icon:  favoriteIconForKind(kind),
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
		}
	}
	return ""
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

// favoritesForHost returns the sidebar locations for the selected host. Local
// favorites are user-configurable; desktop Daemon/Sonar Connect hosts mirror the
// remote device's materialized favorites read-only; other remote hosts (SSH, S3,
// Android share, or older daemons) expose a single read-only home entry.
func (a *App) favoritesForHost(hostID provider.HostID) ([]favoriteItem, bool) {
	if hostID == provider.LocalHostID {
		return a.favorites, a.favoritesLoading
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
	dp, ok := p.(*remote.DaemonProvider)
	if !ok || dp.Capabilities().AndroidShare {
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
	favSpringStiff    = 420.0
	favSpringDamp     = 34.0
)

type favoriteSlotAnim struct {
	pos    float32
	vel    float32
	target float32
}

type favoriteDragState struct {
	active            bool
	path              string
	startIdx          int
	targetIdx         int
	step              float32
	skipDraggablePath string
	dragOffsets       map[string]*ui.Point
	anim              map[string]*favoriteSlotAnim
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
	now := c.Now()
	if !s.lastTick.IsZero() && now.After(s.lastTick) && len(s.anim) > 0 {
		elapsed := now.Sub(s.lastTick)
		if elapsed > 2*time.Second {
			elapsed = 2 * time.Second
		}
		const maxStep = 8 * time.Millisecond
		for elapsed > 0 {
			dt := elapsed
			if dt > maxStep {
				dt = maxStep
			}
			elapsed -= dt
			dtSec := dt.Seconds()
			for _, st := range s.anim {
				if st.pos == st.target && st.vel == 0 {
					continue
				}
				disp := float64(st.target - st.pos)
				acc := favSpringStiff*disp - favSpringDamp*float64(st.vel)
				st.vel += float32(acc * dtSec)
				st.pos += st.vel * float32(dtSec)
				if math.Abs(float64(st.target-st.pos)) < 0.25 && math.Abs(float64(st.vel)) < 1.0 {
					st.pos = st.target
					st.vel = 0
				}
			}
		}
	}
	s.lastTick = now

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
	if s.anim == nil {
		s.anim = make(map[string]*favoriteSlotAnim)
	}
	st := s.anim[path]
	if st == nil {
		st = &favoriteSlotAnim{pos: 0, target: target}
		s.anim[path] = st
	}
	st.target = target
	if math.Abs(float64(st.target-st.pos)) > 0.25 || math.Abs(float64(st.vel)) > 1.0 {
		c.AnimationFrame()
	} else {
		st.pos = st.target
		st.vel = 0
	}
	return st.pos
}

func (s *favoriteDragState) seedReorderTransition(oldOrder, newOrder []favoriteItem, draggedPath string, draggedVisualY, step float32) {
	if s.anim == nil {
		s.anim = make(map[string]*favoriteSlotAnim)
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
			st = &favoriteSlotAnim{}
			s.anim[fav.Path] = st
		}
		st.pos = initY
		st.vel = 0
		st.target = 0
	}
}
