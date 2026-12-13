package search

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

type spotlightIndex struct{}

func platformSystemIndex() systemIndex { return spotlightIndex{} }

type spotlightAPI struct {
	stringCreate func(uintptr, string, uint32) uintptr
	stringGet    func(uintptr, *byte, int, uint32) bool
	arrayCreate  func(uintptr, *uintptr, int, uintptr) uintptr
	release      func(uintptr)
	queryCreate  func(uintptr, uintptr, uintptr, uintptr) uintptr
	queryScope   func(uintptr, uintptr, uint32)
	execute      func(uintptr, uint64) bool
	done         func(uintptr) bool
	count        func(uintptr) int
	resultAt     func(uintptr, int) uintptr
	copyAttr     func(uintptr, uintptr) uintptr
	stop         func(uintptr)
	runLoop      func(uintptr, float64, bool) int32
}

var loadSpotlight = sync.OnceValues(func() (spotlightAPI, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return spotlightAPI{}, err
	}
	cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return spotlightAPI{}, err
	}
	var api spotlightAPI
	for _, symbol := range []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{cf, "CFStringCreateWithCString", &api.stringCreate},
		{cf, "CFStringGetCString", &api.stringGet},
		{cf, "CFArrayCreate", &api.arrayCreate},
		{cf, "CFRelease", &api.release},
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
		address, err := purego.Dlsym(symbol.lib, symbol.name)
		if err != nil {
			return spotlightAPI{}, err
		}
		purego.RegisterFunc(symbol.dst, address)
	}
	return api, nil
})

func (s spotlightIndex) paths(ctx context.Context, roots []string, pq ParsedQuery, limit int) ([]string, error) {
	return s.queryExpr(ctx, roots, spotlightExpression(pq), limit)
}

func (s spotlightIndex) mediaPaths(ctx context.Context, roots []string, pq ParsedQuery, limit int) ([]string, error) {
	return s.queryExpr(ctx, roots, spotlightMediaExpression(pq), limit)
}

func (spotlightIndex) queryExpr(ctx context.Context, roots []string, rawExpr string, limit int) ([]string, error) {
	if strings.TrimSpace(rawExpr) == "" {
		return nil, nil
	}
	api, err := loadSpotlight()
	if err != nil {
		return nil, err
	}
	// MDQuery delivers results on the thread that executed it. Pump that run
	// loop in short intervals so cancellation can stop the native query.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const utf8 = 0x08000100
	makeString := func(s string) uintptr { return api.stringCreate(0, s, utf8) }
	expr := makeString(rawExpr)
	mode := makeString("kCFRunLoopDefaultMode")
	pathKey := makeString("kMDItemPath")
	for _, ref := range []uintptr{expr, mode, pathKey} {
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
	query := api.queryCreate(0, expr, 0, 0)
	if query == 0 {
		return nil, errors.New("Spotlight rejected the query")
	}
	defer api.release(query)
	api.queryScope(query, dirs, 0)
	if !api.execute(query, 0) {
		return nil, errors.New("Spotlight could not start the query")
	}
	defer api.stop(query)
	for !api.done(query) && api.count(query) < limit && ctx.Err() == nil {
		api.runLoop(mode, 0.02, true)
	}
	var out []string
	buf := make([]byte, 16384)
	for i, count := 0, min(api.count(query), limit); i < count; i++ {
		item := api.resultAt(query, i)
		if item == 0 {
			continue
		}
		value := api.copyAttr(item, pathKey)
		if value == 0 {
			continue
		}
		ok := api.stringGet(value, &buf[0], len(buf), utf8)
		api.release(value)
		if end := bytes.IndexByte(buf, 0); ok && end >= 0 {
			out = append(out, string(buf[:end]))
		}
	}
	return out, ctx.Err()
}

func spotlightExpression(pq ParsedQuery) string {
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "*", `\*`, "?", `\?`)
	var clauses []string
	if pq.Mode == ModeContent {
		for _, token := range strings.Fields(pq.Terms) {
			clauses = append(clauses, `kMDItemTextContent == "`+escape.Replace(token)+`*"cd`)
		}
		return strings.Join(clauses, " && ")
	}
	if pq.Mode == ModeDirsOnly {
		clauses = append(clauses, `kMDItemContentTypeTree == "public.folder"`)
	}
	for _, token := range strings.Fields(pq.Terms) {
		value := `"*` + escape.Replace(token) + `*"cd`
		clauses = append(clauses, "(kMDItemFSName == "+value+" || kMDItemDisplayName == "+value+")")
	}
	return strings.Join(clauses, " && ")
}

func spotlightMediaExpression(pq ParsedQuery) string {
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "*", `\*`, "?", `\?`)
	clauses := []string{`(kMDItemContentTypeTree == "public.image" || kMDItemContentTypeTree == "public.movie")`}
	for _, token := range strings.Fields(pq.Terms) {
		value := `"*` + escape.Replace(token) + `*"cd`
		clauses = append(clauses, "(kMDItemFSName == "+value+" || kMDItemDisplayName == "+value+")")
	}
	return strings.Join(clauses, " && ")
}
