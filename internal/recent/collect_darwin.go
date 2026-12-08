//go:build darwin

package recent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

const (
	cfEpochUnixOffset = 978307200.0
	spotlightMaxScan  = 4000
)

type spotlightRecentAPI struct {
	stringCreate    func(uintptr, string, uint32) uintptr
	stringGet       func(uintptr, *byte, int, uint32) bool
	arrayCreate     func(uintptr, *uintptr, int, uintptr) uintptr
	release         func(uintptr)
	getTypeID       func(uintptr) uintptr
	dateGetTypeID   func() uintptr
	dateGetAbsTime  func(uintptr) float64
	runLoop         func(uintptr, float64, bool) int32
	queryCreate     func(uintptr, uintptr, uintptr, uintptr) uintptr
	queryScope      func(uintptr, uintptr, uint32)
	execute         func(uintptr, uint64) bool
	done            func(uintptr) bool
	count           func(uintptr) int
	resultAt        func(uintptr, int) uintptr
	copyAttr        func(uintptr, uintptr) uintptr
	stop            func(uintptr)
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
	if err == nil && (len(cands) > 0 || kind == TabOpened) {
		return cands, nil
	}
	if kind == TabOpened {
		return nil, err
	}
	return walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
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

	scope := make([]uintptr, len(roots))
	for i, root := range roots {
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
