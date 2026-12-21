//go:build darwin

package recent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

const (
	cfEpochUnixOffset = 978307200.0
	spotlightMaxScan  = 4000
)

type spotlightRecentAPI struct {
	stringCreate   func(uintptr, string, uint32) uintptr
	stringGet      func(uintptr, *byte, int, uint32) bool
	arrayCreate    func(uintptr, *uintptr, int, uintptr) uintptr
	release        func(uintptr)
	getTypeID      func(uintptr) uintptr
	dateGetTypeID  func() uintptr
	dateGetAbsTime func(uintptr) float64
	runLoop        func(uintptr, float64, bool) int32
	queryCreate    func(uintptr, uintptr, uintptr, uintptr) uintptr
	queryScope     func(uintptr, uintptr, uint32)
	execute        func(uintptr, uint64) bool
	done           func(uintptr) bool
	count          func(uintptr) int
	resultAt       func(uintptr, int) uintptr
	copyAttr       func(uintptr, uintptr) uintptr
	stop           func(uintptr)
}

var loadSpotlightRecent = sync.OnceValues(func() (spotlightRecentAPI, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return spotlightRecentAPI{}, err
	}
	cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return spotlightRecentAPI{}, err
	}
	var api spotlightRecentAPI
	for _, symbol := range []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{cf, "CFStringCreateWithCString", &api.stringCreate},
		{cf, "CFStringGetCString", &api.stringGet},
		{cf, "CFArrayCreate", &api.arrayCreate},
		{cf, "CFRelease", &api.release},
		{cf, "CFGetTypeID", &api.getTypeID},
		{cf, "CFDateGetTypeID", &api.dateGetTypeID},
		{cf, "CFDateGetAbsoluteTime", &api.dateGetAbsTime},
		{cf, "CFRunLoopRunInMode", &api.runLoop},
		{cs, "MDQueryCreate", &api.queryCreate},
		{cs, "MDQuerySetSearchScope", &api.queryScope},
		{cs, "MDQueryExecute", &api.execute},
		{cs, "MDQueryIsGatheringComplete", &api.done},
		{cs, "MDQueryGetResultCount", &api.count},
		{cs, "MDQueryGetResultAtIndex", &api.resultAt},
		{cs, "MDItemCopyAttribute", &api.copyAttr},
		{cs, "MDQueryStop", &api.stop},
	} {
		addr, err := purego.Dlsym(symbol.lib, symbol.name)
		if err != nil {
			return spotlightRecentAPI{}, err
		}
		purego.RegisterFunc(symbol.dst, addr)
	}
	return api, nil
})

func collectPlatformCandidates(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	cands, err := querySpotlightRecent(ctx, kind, roots, since, ignoreNames, limit)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
	}
	hadSpotlight := len(cands) > 0
	if kind != TabOpened {
		cands = append(cands, collectDirectRootCandidates(kind, roots, since, ignoreNames, true)...)
		sort.Slice(cands, func(i, j int) bool {
			if !cands[i].Timestamp.Equal(cands[j].Timestamp) {
				return cands[i].Timestamp.After(cands[j].Timestamp)
			}
			return cands[i].Path < cands[j].Path
		})
		if limit > 0 && len(cands) > limit {
			cands = cands[:limit]
		}
	}
	if hadSpotlight || kind == TabOpened {
		return cands, nil
	}
	// Spotlight also returns no results for directories it does not index
	// (temporary folders, unindexed volumes), so retain the bounded walk as a
	// fallback. Results are cached by Service so it does not run repeatedly.
	walked, walkErr := walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
	if walkErr != nil {
		if len(cands) > 0 {
			return cands, nil
		}
		return nil, walkErr
	}
	if len(walked) > 0 {
		return walked, nil
	}
	return cands, nil
}

// spotlightQueryScopes returns the top-level subdirectories that Spotlight
// should search. Searching individual allowed directories instead of the whole
// root keeps ignored trees such as ~/Library out of the query entirely; files
// directly under a root are collected separately by collectDirectRootCandidates.
func spotlightQueryScopes(roots []string, ignoreNames map[string]struct{}) []string {
	seen := make(map[string]struct{})
	var scopes []string
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if _, ignored := ignoreNames[name]; ignored {
				continue
			}
			if strings.HasSuffix(strings.ToLower(name), ".app") {
				continue
			}
			scope := filepath.Join(root, name)
			if _, dup := seen[scope]; dup {
				continue
			}
			seen[scope] = struct{}{}
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func spotlightDateAttr(kind TabKind) string {
	switch kind {
	case TabOpened:
		return "kMDItemLastUsedDate"
	case TabAdded:
		return "kMDItemDateAdded"
	case TabModified:
		return "kMDItemContentModificationDate"
	default:
		return "kMDItemLastUsedDate"
	}
}

func spotlightRecentPredicate(kind TabKind, since time.Time) string {
	attr := spotlightDateAttr(kind)
	iso := since.UTC().Format("2006-01-02T15:04:05Z")
	return fmt.Sprintf(`%s >= $time.iso(%s) && !(kMDItemContentTypeTree == "public.folder") && !(kMDItemContentTypeTree == "com.apple.application-bundle")`, attr, iso)
}

func querySpotlightRecent(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	api, err := loadSpotlightRecent()
	if err != nil {
		return nil, err
	}
	scopes := roots
	if kind != TabOpened {
		scopes = spotlightQueryScopes(roots, ignoreNames)
		if len(scopes) == 0 {
			return nil, nil
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const utf8 = 0x08000100
	makeString := func(s string) uintptr { return api.stringCreate(0, s, utf8) }

	expr := makeString(spotlightRecentPredicate(kind, since))
	mode := makeString("kCFRunLoopDefaultMode")
	pathKey := makeString("kMDItemPath")
	dateKey := makeString(spotlightDateAttr(kind))
	for _, ref := range []uintptr{expr, mode, pathKey, dateKey} {
		if ref == 0 {
			return nil, errors.New("could not allocate Spotlight query")
		}
		defer api.release(ref)
	}

	scope := make([]uintptr, len(scopes))
	for i, root := range scopes {
		scope[i] = makeString(root)
		if scope[i] == 0 {
			return nil, errors.New("could not allocate Spotlight scope")
		}
		defer api.release(scope[i])
	}
	dirs := api.arrayCreate(0, &scope[0], len(scope), 0)
	if dirs == 0 {
		return nil, errors.New("could not create Spotlight scope")
	}
	defer api.release(dirs)

	valKeys := []uintptr{pathKey, dateKey}
	valAttrs := api.arrayCreate(0, &valKeys[0], len(valKeys), 0)
	if valAttrs != 0 {
		defer api.release(valAttrs)
	}
	sortKeys := []uintptr{dateKey}
	sortAttrs := api.arrayCreate(0, &sortKeys[0], len(sortKeys), 0)
	if sortAttrs != 0 {
		defer api.release(sortAttrs)
	}

	query := api.queryCreate(0, expr, valAttrs, sortAttrs)
	if query == 0 {
		return nil, errors.New("Spotlight rejected recent files query")
	}
	defer api.release(query)

	api.queryScope(query, dirs, 0)
	if !api.execute(query, 0) {
		return nil, errors.New("Spotlight could not start recent files query")
	}
	defer api.stop(query)

	for !api.done(query) && ctx.Err() == nil {
		api.runLoop(mode, 0.02, true)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	total := api.count(query)
	if total <= 0 {
		return nil, nil
	}
	dateTypeID := api.dateGetTypeID()
	buf := make([]byte, 16384)

	// Spotlight sorts ascending by default when sortAttrs is set, so iterate from
	// the end first to examine the newest items within the scan cap.
	scanLimit := min(total, max(limit*10, spotlightMaxScan))
	out := make([]candidate, 0, min(limit, total))
	for step := 0; step < scanLimit; step++ {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		idx := total - 1 - step
		item := api.resultAt(query, idx)
		if item == 0 {
			continue
		}
		pathVal := api.copyAttr(item, pathKey)
		if pathVal == 0 {
			continue
		}
		ok := api.stringGet(pathVal, &buf[0], len(buf), utf8)
		api.release(pathVal)
		end := bytes.IndexByte(buf, 0)
		if !ok || end <= 0 {
			continue
		}
		path := string(buf[:end])
		if !AllowedPath(path, roots, ignoreNames, true) {
			continue
		}

		dateVal := api.copyAttr(item, dateKey)
		if dateVal == 0 {
			continue
		}
		var ts time.Time
		if api.getTypeID(dateVal) == dateTypeID {
			absSec := api.dateGetAbsTime(dateVal)
			if !math.IsNaN(absSec) && !math.IsInf(absSec, 0) {
				unixSec := absSec + cfEpochUnixOffset
				sec, frac := math.Modf(unixSec)
				ts = time.Unix(int64(sec), int64(frac*1e9))
			}
		}
		api.release(dateVal)
		if ts.IsZero() || ts.Before(since) {
			continue
		}
		out = append(out, candidate{
			Path:      path,
			Timestamp: ts,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].Path < out[j].Path
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
