package compare

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/11ucas/sonar/internal/provider"
)

// Compare resolves both sides and recursively compares them without writing to
// either provider. Root resolution/stat/list failures, invalid options, hash
// failures and context cancellation are returned as errors. Nested directory
// read failures are recorded in Result.Errors while comparison continues.
func Compare(ctx context.Context, resolve Resolver, left, right Side, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if resolve == nil {
		return nil, errors.New("compare: nil resolver")
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	rules, err := CompileRules(opts.Include, opts.Exclude)
	if err != nil {
		return nil, err
	}
	leftP, err := resolve.Resolve(left.HostID)
	if err != nil {
		return nil, fmt.Errorf("compare: resolve left host %q: %w", left.HostID, err)
	}
	if leftP == nil {
		return nil, fmt.Errorf("compare: left host %q resolved to nil provider", left.HostID)
	}
	rightP, err := resolve.Resolve(right.HostID)
	if err != nil {
		return nil, fmt.Errorf("compare: resolve right host %q: %w", right.HostID, err)
	}
	if rightP == nil {
		return nil, fmt.Errorf("compare: right host %q resolved to nil provider", right.HostID)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = DefaultConcurrency
	}
	e := &engine{
		opts:        opts,
		rules:       rules,
		left:        left,
		right:       right,
		leftP:       leftP,
		rightP:      rightP,
		concurrency: concurrency,
		baseline:    normalizeBaseline(opts.Baseline),
	}
	return e.run(ctx)
}

type engine struct {
	opts        Options
	rules       *Rules
	left        Side
	right       Side
	leftP       provider.FileProvider
	rightP      provider.FileProvider
	concurrency int
	baseline    map[string]BaselineEntry

	pending []pending
	issues  []Issue
}

// pending is one aligned relative path before hashing/classification.
type pending struct {
	rel       string
	left      *provider.Entry
	right     *provider.Entry
	leftPath  string
	rightPath string
	category  Category // non-empty for structural items that skip hashing
	reason    string
}

type dirChild struct {
	entry provider.Entry
	path  string
	name  string
	isDir bool
}

type fileRef struct {
	rel   string
	entry provider.Entry
	path  string
}

func normalizeBaseline(in map[string]BaselineEntry) map[string]BaselineEntry {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]BaselineEntry, len(in))
	for k, v := range in {
		key := strings.TrimSpace(strings.ReplaceAll(k, "\\", "/"))
		key = strings.TrimPrefix(key, "./")
		if key == "" {
			continue
		}
		out[key] = v
	}
	return out
}

func (e *engine) run(ctx context.Context) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	leftEntry, err := e.leftP.Stat(ctx, e.left.Path)
	if err != nil {
		return nil, fmt.Errorf("compare: stat left %s:%s: %w", e.left.HostID, e.left.Path, err)
	}
	leftEntry = normalizeRootEntry(e.leftP, leftEntry, e.left.Path)
	rightEntry, err := e.rightP.Stat(ctx, e.right.Path)
	if err != nil {
		return nil, fmt.Errorf("compare: stat right %s:%s: %w", e.right.HostID, e.right.Path, err)
	}
	rightEntry = normalizeRootEntry(e.rightP, rightEntry, e.right.Path)

	switch {
	case leftEntry.IsDir && rightEntry.IsDir:
		if err := e.walkPair(ctx, "", e.left.Path, e.right.Path, true); err != nil {
			return nil, err
		}
	case !leftEntry.IsDir && !rightEntry.IsDir:
		rel := rootFileRel(e.leftP, leftEntry, e.rightP, rightEntry, e.left.Path, e.right.Path)
		if e.allowPair(rel, rel, &leftEntry, &rightEntry) {
			e.pending = append(e.pending, pending{
				rel: rel, left: entryPtr(leftEntry), right: entryPtr(rightEntry),
				leftPath: leftEntry.Path, rightPath: rightEntry.Path,
			})
		}
	case leftEntry.IsDir != rightEntry.IsDir:
		reason := "left is a directory, right is a file"
		if rightEntry.IsDir {
			reason = "left is a file, right is a directory"
		}
		e.pending = append(e.pending, pending{
			rel: ".", left: entryPtr(leftEntry), right: entryPtr(rightEntry),
			leftPath: leftEntry.Path, rightPath: rightEntry.Path,
			category: TypeMismatch, reason: reason,
		})
	}

	leftRefs, rightRefs := e.collectRefs()
	leftHashes, rightHashes, err := e.computeHashes(ctx, leftRefs, rightRefs)
	if err != nil {
		return nil, err
	}
	items := e.buildItems(leftHashes, rightHashes)
	return &Result{
		Left:    e.left,
		Right:   e.right,
		Items:   items,
		Errors:  e.issues,
		Summary: summarize(items),
	}, nil
}

func (e *engine) collectRefs() ([]fileRef, []fileRef) {
	left := make([]fileRef, 0, len(e.pending))
	right := make([]fileRef, 0, len(e.pending))
	for _, p := range e.pending {
		if p.category != "" {
			continue
		}
		if p.left != nil {
			path := p.leftPath
			if path == "" {
				path = p.left.Path
			}
			left = append(left, fileRef{rel: p.rel, entry: *p.left, path: path})
		}
		if p.right != nil {
			path := p.rightPath
			if path == "" {
				path = p.right.Path
			}
			right = append(right, fileRef{rel: p.rel, entry: *p.right, path: path})
		}
	}
	return left, right
}

func (e *engine) computeHashes(ctx context.Context, leftRefs, rightRefs []fileRef) (map[string]provider.HashResult, map[string]provider.HashResult, error) {
	if !e.opts.Hash {
		return weakHashes(leftRefs, "content hashing disabled"), weakHashes(rightRefs, "content hashing disabled"), nil
	}
	left := make(map[string]provider.HashResult, len(leftRefs))
	right := make(map[string]provider.HashResult, len(rightRefs))
	if len(leftRefs) == 0 && len(rightRefs) == 0 {
		return left, right, nil
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, e.concurrency)
	var mu sync.Mutex
	var firstErr error
	recordErr := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
	}
	store := func(side int, rel string, res provider.HashResult) {
		mu.Lock()
		if side == 0 {
			left[rel] = res
		} else {
			right[rel] = res
		}
		mu.Unlock()
	}

	var wg sync.WaitGroup
	type sideBatch struct {
		side  int
		label string
		host  provider.HostID
		p     provider.FileProvider
		refs  []fileRef
	}
	var batches []sideBatch
	var tasks []struct {
		side  int
		label string
		host  provider.HostID
		p     provider.FileProvider
		ref   fileRef
	}
	addSide := func(side int, label string, host provider.HostID, p provider.FileProvider, refs []fileRef) {
		if len(refs) == 0 {
			return
		}
		if _, ok := p.(provider.BatchHasher); ok {
			batches = append(batches, sideBatch{side: side, label: label, host: host, p: p, refs: refs})
			return
		}
		for _, ref := range refs {
			tasks = append(tasks, struct {
				side  int
				label string
				host  provider.HostID
				p     provider.FileProvider
				ref   fileRef
			}{side: side, label: label, host: host, p: p, ref: ref})
		}
	}
	addSide(0, "left", e.left.HostID, e.leftP, leftRefs)
	addSide(1, "right", e.right.HostID, e.rightP, rightRefs)

	acquire := func() error {
		select {
		case sem <- struct{}{}:
			return nil
		case <-runCtx.Done():
			return runCtx.Err()
		}
	}
	release := func() { <-sem }

	for _, b := range batches {
		b := b
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := acquire(); err != nil {
				return
			}
			paths := make([]string, 0, len(b.refs))
			for _, ref := range b.refs {
				paths = append(paths, ref.path)
			}
			results, err := provider.HashFiles(runCtx, b.p, paths)
			release()
			if err != nil {
				if runCtx.Err() != nil {
					return
				}
				recordErr(fmt.Errorf("compare: hash %s host %s: %w", b.label, b.host, err))
				return
			}
			for _, ref := range b.refs {
				if res, ok := results[ref.path]; ok {
					store(b.side, ref.rel, res)
					continue
				}
				if err := acquire(); err != nil {
					return
				}
				res, err := provider.HashFile(runCtx, b.p, ref.path)
				release()
				if err != nil {
					if runCtx.Err() != nil {
						return
					}
					recordErr(fmt.Errorf("compare: hash %s %q (host %s): %w", b.label, ref.rel, b.host, err))
					return
				}
				store(b.side, ref.rel, res)
			}
		}()
	}

	workers := e.concurrency
	if workers > len(tasks) {
		workers = len(tasks)
	}
	var next atomic.Int64
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if runCtx.Err() != nil {
					return
				}
				idx := int(next.Add(1) - 1)
				if idx >= len(tasks) {
					return
				}
				task := tasks[idx]
				if err := acquire(); err != nil {
					return
				}
				res, err := provider.HashFile(runCtx, task.p, task.ref.path)
				release()
				if err != nil {
					if runCtx.Err() != nil {
						return
					}
					recordErr(fmt.Errorf("compare: hash %s %q (host %s): %w", task.label, task.ref.rel, task.host, err))
					return
				}
				store(task.side, task.ref.rel, res)
			}
		}()
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("compare: %w", err)
	}
	mu.Lock()
	err := firstErr
	mu.Unlock()
	if err != nil {
		return nil, nil, err
	}
	return left, right, nil
}

func weakHashes(refs []fileRef, reason string) map[string]provider.HashResult {
	out := make(map[string]provider.HashResult, len(refs))
	for _, ref := range refs {
		out[ref.rel] = provider.WeakHash(ref.entry, reason)
	}
	return out
}

func (e *engine) buildItems(leftHashes, rightHashes map[string]provider.HashResult) []Item {
	items := make([]Item, 0, len(e.pending))
	for _, p := range e.pending {
		item := Item{RelPath: p.rel, Left: p.left, Right: p.right}
		if p.category != "" {
			item.Category = p.category
			item.Reason = p.reason
			items = append(items, item)
			continue
		}
		var lh, rh provider.HashResult
		var hasLeft, hasRight bool
		if p.left != nil {
			lh, hasLeft = leftHashes[p.rel]
			if !hasLeft {
				lh = provider.WeakHash(*p.left, "left provider returned no hash result")
			}
			lhCopy := lh
			item.LeftHash = &lhCopy
		}
		if p.right != nil {
			rh, hasRight = rightHashes[p.rel]
			if !hasRight {
				rh = provider.WeakHash(*p.right, "right provider returned no hash result")
			}
			rhCopy := rh
			item.RightHash = &rhCopy
		}

		switch {
		case p.left != nil && p.right != nil:
			cmp := provider.CompareHashResults(lh, rh)
			cmpCopy := cmp
			item.Hash = &cmpCopy
			item.Confidence = cmp.Confidence
			item.Reason = cmp.Reason
			switch {
			case cmp.Confidence == provider.HashConfidenceStrong && cmp.Equal:
				item.Category = Identical
			case cmp.Confidence == provider.HashConfidenceStrong && !cmp.Equal:
				item.Category = ModifiedStrong
			case cmp.Equal:
				item.Category = IdenticalWeak
			default:
				item.Category = ModifiedWeak
			}
			if baseRes, ok := e.baselineFor(p.rel); ok {
				baseCopy := baseRes
				item.Baseline = &baseCopy
				item.LeftChanged = !provider.CompareHashResults(lh, baseRes).Equal
				item.RightChanged = !provider.CompareHashResults(rh, baseRes).Equal
				if item.LeftChanged && item.RightChanged &&
					(item.Category == ModifiedStrong || item.Category == ModifiedWeak) {
					item.Category = Conflict
					item.Reason = joinReason(item.Reason, "both sides changed from baseline")
				}
			}
		case p.left != nil:
			item.Category = LeftOnly
			item.Confidence = lh.Confidence
			if lh.Weak() {
				item.Reason = lh.Reason
			}
			if baseRes, ok := e.baselineFor(p.rel); ok {
				baseCopy := baseRes
				item.Baseline = &baseCopy
				item.LeftChanged = !provider.CompareHashResults(lh, baseRes).Equal
				if item.LeftChanged {
					baseCmp := provider.CompareHashResults(lh, baseRes)
					item.Category = Conflict
					item.Confidence = baseCmp.Confidence
					item.Reason = "left changed from baseline while right is missing"
					if baseCmp.Confidence != provider.HashConfidenceStrong && baseCmp.Reason != "" {
						item.Reason += " (" + baseCmp.Reason + ")"
					}
				}
			}
		case p.right != nil:
			item.Category = RightOnly
			item.Confidence = rh.Confidence
			if rh.Weak() {
				item.Reason = rh.Reason
			}
			if baseRes, ok := e.baselineFor(p.rel); ok {
				baseCopy := baseRes
				item.Baseline = &baseCopy
				item.RightChanged = !provider.CompareHashResults(rh, baseRes).Equal
				if item.RightChanged {
					baseCmp := provider.CompareHashResults(rh, baseRes)
					item.Category = Conflict
					item.Confidence = baseCmp.Confidence
					item.Reason = "right changed from baseline while left is missing"
					if baseCmp.Confidence != provider.HashConfidenceStrong && baseCmp.Reason != "" {
						item.Reason += " (" + baseCmp.Reason + ")"
					}
				}
			}
		}
		items = append(items, item)
	}
	return items
}

func (e *engine) baselineFor(rel string) (provider.HashResult, bool) {
	if len(e.baseline) == 0 {
		return provider.HashResult{}, false
	}
	be, ok := e.baseline[rel]
	if !ok {
		return provider.HashResult{}, false
	}
	if be.Hash != nil {
		return *be.Hash, true
	}
	if be.Entry != nil {
		return provider.WeakHash(*be.Entry, "baseline has no content hash; using size+mtime"), true
	}
	return provider.HashResult{}, false
}

func joinReason(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + "; " + b
	}
}

func (e *engine) allowPair(rel, base string, left, right *provider.Entry) bool {
	if left != nil && e.rules.ExcludedFile(rel, base, left.Size) {
		return false
	}
	if right != nil && e.rules.ExcludedFile(rel, base, right.Size) {
		return false
	}
	if !e.rules.HasInclude() {
		return true
	}
	if left != nil && e.rules.IncludedFile(rel, base, left.Size) {
		return true
	}
	if right != nil && e.rules.IncludedFile(rel, base, right.Size) {
		return true
	}
	return false
}

func (e *engine) walkPair(ctx context.Context, rel, leftPath, rightPath string, root bool) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("compare: %w", err)
	}
	lchildren, lerr := e.listChildren(ctx, e.leftP, leftPath)
	if lerr != nil {
		if err := contextError(ctx, lerr); err != nil {
			return err
		}
	}
	rchildren, rerr := e.listChildren(ctx, e.rightP, rightPath)
	if rerr != nil {
		if err := contextError(ctx, rerr); err != nil {
			return err
		}
	}
	if lerr != nil || rerr != nil {
		if root {
			if lerr != nil {
				return fmt.Errorf("compare: list left %s:%s: %w", e.left.HostID, leftPath, lerr)
			}
			return fmt.Errorf("compare: list right %s:%s: %w", e.right.HostID, rightPath, rerr)
		}
		if lerr != nil {
			e.addIssue("left", "list", rel, leftPath, lerr)
		}
		if rerr != nil {
			e.addIssue("right", "list", rel, rightPath, rerr)
		}
		return nil
	}

	names := make([]string, 0, len(lchildren)+len(rchildren))
	seen := make(map[string]struct{}, len(lchildren)+len(rchildren))
	for name := range lchildren {
		seen[name] = struct{}{}
		names = append(names, name)
	}
	for name := range rchildren {
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("compare: %w", err)
		}
		lc, hasLeft := lchildren[name]
		rc, hasRight := rchildren[name]
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		switch {
		case hasLeft && hasRight:
			switch {
			case lc.isDir && rc.isDir:
				if !e.opts.Recursive || e.rules.SkipDir(childRel, name) {
					continue
				}
				if err := e.walkPair(ctx, childRel, lc.path, rc.path, false); err != nil {
					return err
				}
			case lc.isDir != rc.isDir:
				if e.rules.SkipDir(childRel, name) {
					continue
				}
				var leftFile, rightFile *provider.Entry
				if !lc.isDir {
					leftFile = entryPtr(lc.entry)
				}
				if !rc.isDir {
					rightFile = entryPtr(rc.entry)
				}
				if !e.allowPair(childRel, name, leftFile, rightFile) {
					continue
				}
				reason := "left is a directory, right is a file"
				if rc.isDir {
					reason = "left is a file, right is a directory"
				}
				e.pending = append(e.pending, pending{
					rel: childRel, left: entryPtr(lc.entry), right: entryPtr(rc.entry),
					leftPath: lc.path, rightPath: rc.path,
					category: TypeMismatch, reason: reason,
				})
			default:
				if e.allowPair(childRel, name, &lc.entry, &rc.entry) {
					e.pending = append(e.pending, pending{
						rel: childRel, left: entryPtr(lc.entry), right: entryPtr(rc.entry),
						leftPath: lc.path, rightPath: rc.path,
					})
				}
			}
		case hasLeft:
			if lc.isDir {
				if !e.opts.Recursive || e.rules.SkipDir(childRel, name) {
					continue
				}
				if err := e.walkOnly(ctx, "left", e.leftP, childRel, lc.path); err != nil {
					return err
				}
			} else if e.allowPair(childRel, name, &lc.entry, nil) {
				e.pending = append(e.pending, pending{
					rel: childRel, left: entryPtr(lc.entry), leftPath: lc.path,
				})
			}
		case hasRight:
			if rc.isDir {
				if !e.opts.Recursive || e.rules.SkipDir(childRel, name) {
					continue
				}
				if err := e.walkOnly(ctx, "right", e.rightP, childRel, rc.path); err != nil {
					return err
				}
			} else if e.allowPair(childRel, name, nil, &rc.entry) {
				e.pending = append(e.pending, pending{
					rel: childRel, right: entryPtr(rc.entry), rightPath: rc.path,
				})
			}
		}
	}
	return nil
}

func (e *engine) walkOnly(ctx context.Context, side string, p provider.FileProvider, relDir, dirPath string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("compare: %w", err)
	}
	children, err := e.listChildren(ctx, p, dirPath)
	if err != nil {
		if cerr := contextError(ctx, err); cerr != nil {
			return cerr
		}
		e.addIssue(side, "list", relDir, dirPath, err)
		return nil
	}
	names := make([]string, 0, len(children))
	for name := range children {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("compare: %w", err)
		}
		c := children[name]
		childRel := name
		if relDir != "" {
			childRel = relDir + "/" + name
		}
		if c.isDir {
			if !e.opts.Recursive || e.rules.SkipDir(childRel, name) {
				continue
			}
			if err := e.walkOnly(ctx, side, p, childRel, c.path); err != nil {
				return err
			}
			continue
		}
		if side == "left" {
			if e.allowPair(childRel, name, &c.entry, nil) {
				e.pending = append(e.pending, pending{
					rel: childRel, left: entryPtr(c.entry), leftPath: c.path,
				})
			}
		} else {
			if e.allowPair(childRel, name, nil, &c.entry) {
				e.pending = append(e.pending, pending{
					rel: childRel, right: entryPtr(c.entry), rightPath: c.path,
				})
			}
		}
	}
	return nil
}

func (e *engine) listChildren(ctx context.Context, p provider.FileProvider, dirPath string) (map[string]dirChild, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := p.ListDir(ctx, dirPath)
	if err != nil {
		return nil, err
	}
	out := make(map[string]dirChild, len(entries))
	for _, raw := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entryName(p, raw)
		if name == "" {
			return nil, fmt.Errorf("entry at %q has no name", raw.Path)
		}
		entry := raw
		if entry.Name == "" {
			entry.Name = name
		}
		if entry.Path == "" {
			childPath, err := joinChildPath(p, dirPath, name, entry.IsDir)
			if err != nil {
				return nil, fmt.Errorf("join child %q under %q: %w", name, dirPath, err)
			}
			entry.Path = childPath
		}
		if entry.HostID == "" {
			entry.HostID = p.HostID()
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("duplicate entry name %q in %q", name, dirPath)
		}
		out[name] = dirChild{entry: entry, path: entry.Path, name: name, isDir: entry.IsDir}
	}
	return out, nil
}

func (e *engine) addIssue(side, op, rel, path string, err error) {
	e.issues = append(e.issues, Issue{
		RelPath:   rel,
		Side:      side,
		Operation: op,
		Path:      path,
		Message:   err.Error(),
	})
}

func contextError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx != nil {
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("compare: %w", cerr)
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("compare: %w", err)
	}
	return nil
}

func entryPtr(e provider.Entry) *provider.Entry {
	c := e
	return &c
}

func normalizeRootEntry(p provider.FileProvider, e provider.Entry, pth string) provider.Entry {
	if e.Path == "" {
		e.Path = pth
	}
	if e.Name == "" {
		e.Name = entryName(p, e)
	}
	if e.HostID == "" {
		e.HostID = p.HostID()
	}
	return e
}

func rootFileRel(leftP provider.FileProvider, left provider.Entry, rightP provider.FileProvider, right provider.Entry, leftPath, rightPath string) string {
	name := entryName(leftP, left)
	if name == "" || name == "/" || name == "." {
		name = entryName(rightP, right)
	}
	if name == "" || name == "/" || name == "." {
		name = baseNameFromPath(leftPath)
	}
	if name == "" || name == "/" || name == "." {
		name = baseNameFromPath(rightPath)
	}
	if name == "" || name == "/" || name == "." {
		return "."
	}
	return name
}

func entryName(p provider.FileProvider, e provider.Entry) string {
	if name := strings.TrimSpace(e.Name); name != "" {
		return name
	}
	if pr, ok := p.(provider.PathResolver); ok {
		if name := strings.TrimSpace(pr.BaseName(e.Path)); name != "" {
			return name
		}
	}
	if name := baseNameFromPath(e.Path); name != "" && name != "/" {
		return name
	}
	return ""
}

func baseNameFromPath(raw string) string {
	s := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"), "/")
	if s == "" {
		return ""
	}
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func joinChildPath(p provider.FileProvider, dir, name string, isDir bool) (string, error) {
	if pr, ok := p.(provider.PathResolver); ok {
		return pr.JoinChild(dir, name, isDir)
	}
	return path.Join(strings.ReplaceAll(dir, "\\", "/"), name), nil
}
