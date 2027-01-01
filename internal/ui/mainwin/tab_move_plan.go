package mainwin

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const tabDragHoverSwitchDelay = 500 * time.Millisecond

type moveTabTarget struct {
	Tab   *Tab
	Label string
}

func basePathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		return path.Base(p)
	}
	return filepath.Base(p)
}

func pathSepForHost(hostID provider.HostID) string {
	if hostID != provider.LocalHostID {
		return "/"
	}
	return string(os.PathSeparator)
}

// isDescendantPathForHost reports whether candidate is strictly inside ancestor.
func isDescendantPathForHost(hostID provider.HostID, candidate, ancestor string) bool {
	cand := cleanPathForHost(hostID, candidate)
	anc := cleanPathForHost(hostID, ancestor)
	if cand == anc {
		return false
	}
	sep := pathSepForHost(hostID)
	if strings.HasSuffix(anc, sep) {
		return strings.HasPrefix(cand, anc)
	}
	return strings.HasPrefix(cand, anc+sep)
}

// dedupeMovePaths cleans paths, removes duplicates, and drops any path whose
// strict ancestor is already present in paths (preserving original order).
func dedupeMovePaths(hostID provider.HostID, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(paths))
	cleaned := make([]string, 0, len(paths))
	for _, raw := range paths {
		if raw == "" {
			continue
		}
		cp := cleanPathForHost(hostID, raw)
		if seen[cp] {
			continue
		}
		seen[cp] = true
		cleaned = append(cleaned, cp)
	}
	out := make([]string, 0, len(cleaned))
	for _, cand := range cleaned {
		redundant := false
		for _, other := range cleaned {
			if other != cand && isDescendantPathForHost(hostID, cand, other) {
				redundant = true
				break
			}
		}
		if !redundant {
			out = append(out, cand)
		}
	}
	return out
}

// filterMovablePaths deduplicates selected paths and skips items that cannot or
// need not move into dstDir (self, ancestor of dstDir, or already in dstDir).
func (a *App) filterMovablePaths(hostID provider.HostID, rawPaths []string, dstDir string) []string {
	if len(rawPaths) == 0 || dstDir == "" {
		return nil
	}
	cleanDst := cleanPathForHost(hostID, dstDir)
	deduped := dedupeMovePaths(hostID, rawPaths)
	out := make([]string, 0, len(deduped))
	for _, src := range deduped {
		if hostID == provider.LocalHostID && a.isProtectedICloudAppContainerPath(src) {
			continue
		}
		if src == cleanDst ||
			isDescendantPathForHost(hostID, cleanDst, src) ||
			dirPathForHost(hostID, src) == cleanDst {
			continue
		}
		out = append(out, src)
	}
	return out
}

// canMovePayloadToTab reports whether payload can be moved into target workspace tab.
// Only same-host ordinary directory tabs with at least one movable item are eligible.
func (a *App) canMovePayloadToTab(payload DragPayload, target *Tab) bool {
	if target == nil || target.CategoryID != "" || target.Dir == "" {
		return false
	}
	if len(payload.Paths) == 0 || payload.HostID != target.HostID || isS3Host(payload.HostID) {
		return false
	}
	return len(a.filterMovablePaths(payload.HostID, payload.Paths, target.Dir)) > 0
}

func (a *App) indexOfTab(target *Tab) int {
	pane := a.activeDirPane()
	if pane == nil {
		return -1
	}
	return pane.indexOfTab(target)
}

// moveToTabTargets returns eligible same-host directory tabs across all panes,
// disambiguating duplicate titles by appending a compact display path.
func (a *App) moveToTabTargets(hostID provider.HostID, rawPaths []string) []moveTabTarget {
	if len(rawPaths) == 0 || isS3Host(hostID) {
		return nil
	}
	all := a.allTabs()
	eligible := make([]*Tab, 0, len(all))
	titleCount := make(map[string]int, len(all))
	for _, tab := range all {
		if tab == nil || tab.CategoryID != "" || tab.Dir == "" || tab.HostID != hostID {
			continue
		}
		if len(a.filterMovablePaths(hostID, rawPaths, tab.Dir)) == 0 {
			continue
		}
		eligible = append(eligible, tab)
		titleCount[a.tabDisplayTitle(tab)]++
	}
	if len(eligible) == 0 {
		return nil
	}
	targets := make([]moveTabTarget, 0, len(eligible))
	for _, tab := range eligible {
		lbl := a.tabDisplayTitle(tab)
		if titleCount[lbl] > 1 {
			lbl = fmt.Sprintf("%s (%s)", lbl, a.compactDisplayPath(tab.HostID, tab.Dir))
		}
		targets = append(targets, moveTabTarget{Tab: tab, Label: lbl})
	}
	return targets
}

// uniqueTargetPathForHost returns a non-colliding path in dir on hostID using the
// host provider's Stat (and checking already-reserved destination paths in used).
func (a *App) uniqueTargetPathForHost(ctx context.Context, hostID provider.HostID, dir, name string, isDir bool, used map[string]bool) string {
	exists := func(cand string) bool {
		if used != nil && used[cand] {
			return true
		}
		if p, ok := a.eng.Registry.Get(hostID); ok {
			_, err := p.Stat(ctx, cand)
			return err == nil
		}
		if hostID == provider.LocalHostID {
			_, err := os.Lstat(cand)
			return err == nil
		}
		return false
	}

	dst := joinPathForHost(hostID, dir, name)
	if !exists(dst) {
		return dst
	}
	ext := ""
	stem := name
	if !isDir {
		ext = filepath.Ext(name)
		stem = strings.TrimSuffix(name, ext)
	}
	for n := 1; n < 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		cand := joinPathForHost(hostID, dir, stem+suffix+ext)
		if !exists(cand) {
			return cand
		}
	}
	return joinPathForHost(hostID, dir, fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext))
}
