package mainwin

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
)

func (a *App) cancelQuickSearch() {
	a.stopQuickSearchTimer()
	a.quickPendingQ = a.quickQuery
	a.cancelInFlightQuickSearch()
}

func (a *App) cancelInFlightQuickSearch() {
	a.quickSearchGen++
	if a.quickSearchCancel != nil {
		a.quickSearchCancel()
		a.quickSearchCancel = nil
	}
	a.quickSearching = false
}

func (a *App) stopQuickSearchTimer() {
	a.quickSearchSched++
	if a.quickSearchTimer != nil {
		a.quickSearchTimer.Stop()
		a.quickSearchTimer = nil
	}
}

func (a *App) quickSearchDebounceDelay() time.Duration {
	if a.quickSearchDelay > 0 {
		return a.quickSearchDelay
	}
	if a.win == nil {
		return 0
	}
	return quickSearchDebounce
}

func (a *App) deliverQuickSearch(fn func()) {
	if a.quickSearchWake != nil {
		a.quickSearchWake(fn)
		return
	}
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// scheduleQuickSearch waits until typing pauses before running a query.
// A search on every keystroke flips the palette between the compact empty
// state and the result list. Headless tests keep the immediate path.
func (a *App) scheduleQuickSearch() {
	a.stopQuickSearchTimer()
	a.cancelInFlightQuickSearch()
	q := a.quickQuery
	a.quickPendingQ = q
	directory := a.quickSearchDirectory()
	if a.quickResultsValid && q == a.quickResultsQ && directory == a.quickScanDir {
		return
	}
	delay := a.quickSearchDebounceDelay()
	if delay <= 0 {
		a.searchQuickJump(directory)
		return
	}
	sched := a.quickSearchSched
	a.quickSearchTimer = time.AfterFunc(delay, func() {
		a.deliverQuickSearch(func() {
			if sched != a.quickSearchSched || !a.quickOpen || a.quickQuery != q {
				return
			}
			a.searchQuickJump(directory)
		})
	})
}

func (a *App) openQuickJump() {
	a.quickOpen = true
	a.resetQuickSelection()
	a.runQuickSearch()
}

func (a *App) closeQuickJump() {
	a.quickOpen = false
	a.quickQuery = ""
	a.quickResultsQ = ""
	a.quickResultsValid = false
	a.quickHits = nil
	a.quickMediaHits = nil
	a.quickAppHits = nil
	a.quickOtherHits = nil
	a.quickStatus = ""
	a.quickScanDir = ""
	a.cancelQuickSearch()
	a.resetQuickSelection()
}

func (a *App) runQuickSearch() {
	a.searchQuickJump("")
}

func (a *App) quickDirectoryTarget() (string, bool) {
	t := a.curTab()
	if t == nil || t.CategoryID != "" || t.Dir == "" {
		return "", false
	}
	pq := search.ParseQuery(a.quickQuery)
	if pq.Terms == "" || pq.Mode == search.ModeHost || pq.Mode == search.ModeTag {
		return "", false
	}
	return t.Dir, true
}

func (a *App) quickSearchDirectory() string {
	if a.quickScanDir == "" {
		return ""
	}
	directory, ok := a.quickDirectoryTarget()
	if !ok {
		return ""
	}
	return directory
}

func (a *App) toggleQuickScope() {
	directory, ok := a.quickDirectoryTarget()
	if !ok {
		return
	}
	if a.quickScanDir == "" {
		a.searchQuickJump(directory)
		return
	}
	a.runQuickSearch()
}

func (a *App) searchQuickJump(directory string) {
	a.stopQuickSearchTimer()
	q := a.quickQuery
	a.quickPendingQ = q
	a.cancelInFlightQuickSearch()
	gen := a.quickSearchGen
	a.quickScanDir, a.quickStatus = directory, ""
	a.quickHits = nil
	a.quickMediaHits = nil
	a.quickAppHits = nil
	a.quickOtherHits = nil
	a.resetQuickSelection()
	a.quickResultsValid = false

	host := provider.LocalHostID
	t := a.curTab()
	if t != nil && t.HostID != "" {
		host = t.HostID
	}
	platform := a.effectivePlatform()
	request := search.Request{
		HostID:      host,
		Directory:   directory,
		Query:       q,
		Limit:       search.DefaultOtherLimit,
		Categorized: true,
		MediaLimit:  search.DefaultMediaLimit,
		AppLimit:    search.DefaultAppLimit,
		OtherLimit:  search.DefaultOtherLimit,
		Platform:    platform,
		Lang:        a.quickLangCode(),
	}
	pq := search.ParseQuery(q)
	if pq.Mode == search.ModeHost {
		request.HostID = provider.LocalHostID
	}
	// On sources without an index, the quick palette can immediately filter
	// the entries already loaded in the directory. It never lists more here.
	var visible []search.Hit
	if directory == "" && pq.Terms != "" && (pq.Mode == search.ModeAll || pq.Mode == search.ModeDirsOnly) && t != nil && t.CategoryID == "" {
		fallback := host == provider.LocalHostID && !a.eng.Search.HasSystemSearch()
		if p, ok := a.eng.Registry.Get(host); ok && host != provider.LocalHostID {
			fallback = !p.Capabilities().SystemSearch
		}
		if fallback {
			for _, entry := range t.Entries {
				if pq.Mode == search.ModeDirsOnly && !entry.IsDir {
					continue
				}
				if a.entryMatchesFilter(entry, strings.ToLower(pq.Terms)) {
					visible = append(visible, search.Hit{
						HostID:      host,
						Path:        entry.Path,
						Name:        entry.Name,
						DisplayPath: a.compactDisplayPath(host, entry.Path),
						IsDir:       entry.IsDir,
						Size:        entry.Size,
						ModTime:     entry.ModTime.UnixNano(),
						NativeTags:  entry.NativeTags,
					})
					if len(visible) == request.MediaLimit+request.AppLimit+request.OtherLimit {
						break
					}
				}
			}
		}
	}

	apply := func(result search.Result) {
		if a.quickSearchGen != gen || !a.quickOpen {
			return
		}
		a.quickSearchCancel = nil
		a.quickSearching = false
		a.quickResultsQ = q
		a.quickResultsValid = true
		a.quickStatus = result.Status
		media, apps, others := result.Media, result.Apps, result.Others
		if result.Status == search.Unavailable && len(visible) > 0 {
			media, apps, others = search.PartitionCategorized(
				media, apps, visible, platform,
				request.MediaLimit, request.AppLimit, request.OtherLimit,
			)
		}
		a.applyCategorizedQuickHits(media, apps, others)
		a.resetQuickSelection()
	}

	a.quickSearching = true
	ctx, cancel := context.WithCancel(context.Background())
	a.quickSearchCancel = cancel
	run := func() {
		defer cancel()
		var emit func([]search.Hit)
		if directory != "" {
			emit = func(batch []search.Hit) {
				a.deliverQuickSearch(func() {
					if a.quickSearchGen == gen && a.quickOpen && a.quickSearching {
						a.quickResultsQ = q
						merged := append(append([]search.Hit(nil), a.quickHits...), batch...)
						media, apps, others := search.PartitionCategorized(
							nil, nil, merged, platform,
							request.MediaLimit, request.AppLimit, request.OtherLimit,
						)
						a.applyCategorizedQuickHits(media, apps, others)
					}
				})
			}
		}
		result := a.eng.Search.Query(ctx, request, emit)
		a.deliverQuickSearch(func() { apply(result) })
	}

	switch {
	case a.quickSearchAsyncFn != nil:
		a.quickSearchAsyncFn(run)
	case a.win != nil:
		go run()
	default:
		run()
	}
}

func (a *App) withCurrentQuickHit(hit search.Hit, use func(provider.Entry)) {
	fs, ok := a.eng.Registry.Get(hit.HostID)
	if !ok {
		a.statusNote = a.t("quick.stale")
		return
	}
	gen := a.quickSearchGen
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		entry, err := fs.Stat(ctx, hit.Path)
		a.deliverQuickSearch(func() {
			if a.quickSearchGen != gen || !a.quickOpen {
				return
			}
			if err != nil {
				a.statusNote = a.t("quick.stale")
				a.quickStatus = search.Partial
				a.removeQuickHit(hit.HostID, hit.Path)
				return
			}
			a.closeQuickJump()
			use(entry)
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func (a *App) activateQuickHit(hit search.Hit) {
	if hit.HostID == provider.LocalHostID && a.isQuickAppHit(hit) {
		a.launchQuickAppHit(hit)
		return
	}
	if a.isQuickMediaHit(hit) {
		a.revealQuickHitInSonar(hit, true)
		return
	}
	a.revealQuickHitInSonar(hit, false)
}

func (a *App) effectivePlatform() string {
	if a.chromePlatform != "" {
		return a.chromePlatform
	}
	return runtime.GOOS
}

func isMacAppName(name string) bool {
	trimmed := strings.TrimRight(name, "/\\")
	return len(trimmed) > 4 && strings.EqualFold(filepath.Ext(trimmed), ".app")
}

func isMacAppBundle(ent provider.Entry) bool {
	return ent.IsDir && isMacAppName(ent.Name)
}

func isWindowsAppName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".exe", ".lnk", ".msi":
		return len(name) > len(ext)
	}
	return false
}

func isLinuxDesktopName(name string) bool {
	return len(name) > len(".desktop") && strings.EqualFold(filepath.Ext(name), ".desktop")
}
