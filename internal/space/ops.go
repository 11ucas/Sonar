package space

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
)

// BatchAction describes an operation on staged items.
type BatchAction string

const (
	ActionCopy   BatchAction = "copy"
	ActionMove   BatchAction = "move"
	ActionDelete BatchAction = "delete"
)

// ItemResult is the outcome of one selected item in a batch operation.
type ItemResult struct {
	Item     Item
	DestPath string
	Status   string // completed | failed | skipped
	Error    string
}

// BatchResult aggregates item outcomes. It never aborts remaining items when one fails.
type BatchResult struct {
	Action BatchAction
	Items  []ItemResult
}

// CompletedCount returns how many items succeeded.
func (r BatchResult) CompletedCount() int {
	n := 0
	for _, it := range r.Items {
		if it.Status == "completed" {
			n++
		}
	}
	return n
}

// FailedCount returns how many items failed.
func (r BatchResult) FailedCount() int {
	n := 0
	for _, it := range r.Items {
		if it.Status == "failed" {
			n++
		}
	}
	return n
}

// Ops runs mixed-host operations for staged items.
type Ops struct {
	svc       *Service
	reg       *provider.Registry
	fops      *fileops.Manager
	transfers *transfer.Manager
}

// NewOps creates the batch operation runner.
func NewOps(svc *Service, reg *provider.Registry, fops *fileops.Manager, transfers *transfer.Manager) *Ops {
	return &Ops{svc: svc, reg: reg, fops: fops, transfers: transfers}
}

type plannedItem struct {
	item     Item
	destName string
	destPath string
	skip     bool
	skipMsg  string
}

func handledNames(items []Item) map[string]bool {
	out := map[string]bool{}
	for _, it := range items {
		out[it.ID] = true
	}
	return out
}

func joinDest(dp provider.FileProvider, dir, name string, isDir bool) (string, error) {
	if r, ok := dp.(provider.PathResolver); ok {
		return r.JoinChild(dir, name, isDir)
	}
	sep := "/"
	if looksWindowsPath(dir) {
		sep = `\`
	}
	dir = strings.TrimRight(dir, "/\\")
	if dir == "" {
		return name, nil
	}
	return dir + sep + name, nil
}

func looksWindowsPath(p string) bool {
	if strings.Contains(p, `\`) {
		return true
	}
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}

func splitNameExt(name string, isDir bool) (string, string) {
	if isDir {
		return name, ""
	}
	ext := filepath.Ext(name)
	if ext == name || ext == "" {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

// planCopies computes destination paths and resolves conflicts across every
// source host in the batch before anything is written.
func (o *Ops) planCopies(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy) ([]plannedItem, error) {
	return o.planCopiesWithPolicies(ctx, items, destHost, destDir, policy, nil)
}

func (o *Ops) planCopiesWithPolicies(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy, perSource map[string]transfer.ConflictPolicy) ([]plannedItem, error) {
	dp, ok := o.reg.Get(destHost)
	if !ok {
		return nil, fmt.Errorf("destination host not found: %s", destHost)
	}
	if !dp.Capabilities().Writable {
		return nil, fmt.Errorf("destination host %q is read-only", dp.DisplayName())
	}
	if policy == "" {
		policy = transfer.ConflictRename
	}
	reserved := map[string]bool{}
	out := make([]plannedItem, 0, len(items))
	for _, it := range items {
		p := plannedItem{item: it, destName: it.Name}
		itemPolicy := policy
		if perSource != nil {
			if ov, ok := perSource[it.Path]; ok && ov != "" {
				itemPolicy = ov
			} else if it.ID != "" {
				if ov, ok := perSource[it.ID]; ok && ov != "" {
					itemPolicy = ov
				}
			}
		}
		baseName := it.Name
		if baseName == "" {
			baseName = baseNameOfPath(it.Path)
		}
		stem, ext := splitNameExt(baseName, it.IsDir)
		tryName := func(name string) (string, bool) {
			dest, err := joinDest(dp, destDir, name, it.IsDir)
			if err != nil {
				return "", false
			}
			key := strings.ToLower(dest)
			if reserved[key] {
				return dest, false
			}
			_, statErr := dp.Stat(ctx, dest)
			if statErr == nil {
				return dest, false
			}
			return dest, true
		}
		dest, free := tryName(baseName)
		if free {
			reserved[strings.ToLower(dest)] = true
			p.destName, p.destPath = baseName, dest
			out = append(out, p)
			continue
		}
		switch itemPolicy {
		case transfer.ConflictSkip:
			p.skip = true
			p.skipMsg = "destination already exists"
			out = append(out, p)
		case transfer.ConflictOverwrite:
			// Overwrite is allowed for a pre-existing destination, but two items
			// in the same batch must never target the same path.
			if _, err := dp.Stat(ctx, dest); err == nil && !reserved[strings.ToLower(dest)] {
				reserved[strings.ToLower(dest)] = true
				p.destName, p.destPath = baseName, dest
				out = append(out, p)
				continue
			}
			fallthrough
		default: // rename / keep both
			found := ""
			for n := 1; n < 10000; n++ {
				cand := fmt.Sprintf("%s copy%s", stem, ext)
				if n > 1 {
					cand = fmt.Sprintf("%s copy %d%s", stem, n, ext)
				}
				if d, ok := tryName(cand); ok {
					found = d
					p.destName = cand
					break
				}
			}
			if found == "" {
				p.skip = true
				p.skipMsg = "could not find a free destination name"
			} else {
				reserved[strings.ToLower(found)] = true
				p.destPath = found
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func baseNameOfPath(p string) string {
	p = strings.TrimRight(p, "/\\")
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// CopyItems copies items to destDir on destHost. It supports items from any
// number of hosts in one call and leaves staged items untouched.
func (o *Ops) CopyItems(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy) (BatchResult, error) {
	return o.copyOrMove(ctx, ActionCopy, items, destHost, destDir, policy, nil)
}

// CopyItemsWithPolicies is CopyItems with optional per-source conflict policies
// (keyed by Item.Path or Item.ID), used by the unified conflict dialog.
func (o *Ops) CopyItemsWithPolicies(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy, perSource map[string]transfer.ConflictPolicy) (BatchResult, error) {
	return o.copyOrMove(ctx, ActionCopy, items, destHost, destDir, policy, perSource)
}

// MoveItems moves items to destDir on destHost. Same-host items are renamed;
// cross-host items are copied, verified, and then removed from the source.
// Successful items are taken out of Sonar Space.
func (o *Ops) MoveItems(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy) (BatchResult, error) {
	return o.copyOrMove(ctx, ActionMove, items, destHost, destDir, policy, nil)
}

// MoveItemsWithPolicies is MoveItems with optional per-source conflict policies.
func (o *Ops) MoveItemsWithPolicies(ctx context.Context, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy, perSource map[string]transfer.ConflictPolicy) (BatchResult, error) {
	return o.copyOrMove(ctx, ActionMove, items, destHost, destDir, policy, perSource)
}

// ScanConflicts returns top-level destination collisions for items before a
// paste/move so the UI can show the unified conflict dialog.
func (o *Ops) ScanConflicts(ctx context.Context, items []Item, destHost provider.HostID, destDir string) ([]transfer.ConflictItem, error) {
	if o == nil || o.reg == nil {
		return nil, fmt.Errorf("space operations unavailable")
	}
	dp, ok := o.reg.Get(destHost)
	if !ok {
		return nil, fmt.Errorf("destination host not found: %s", destHost)
	}
	var conflicts []transfer.ConflictItem
	seen := map[string]bool{}
	for _, it := range topLevelItems(items) {
		name := it.Name
		if name == "" {
			name = baseNameOfPath(it.Path)
		}
		dest, err := joinDest(dp, destDir, name, it.IsDir)
		if err != nil {
			continue
		}
		key := strings.ToLower(dest)
		if seen[key] {
			conflicts = append(conflicts, transfer.ConflictItem{
				SourcePath: it.Path,
				DestPath:   dest,
				Name:       name,
				SrcIsDir:   it.IsDir,
				DstIsDir:   true,
			})
			continue
		}
		if st, err := dp.Stat(ctx, dest); err == nil {
			seen[key] = true
			conflicts = append(conflicts, transfer.ConflictItem{
				SourcePath: it.Path,
				DestPath:   dest,
				Name:       name,
				SrcIsDir:   it.IsDir,
				DstIsDir:   st.IsDir,
			})
		} else {
			seen[key] = true
		}
	}
	return conflicts, nil
}

func (o *Ops) copyOrMove(ctx context.Context, action BatchAction, items []Item, destHost provider.HostID, destDir string, policy transfer.ConflictPolicy, perSource map[string]transfer.ConflictPolicy) (BatchResult, error) {
	res := BatchResult{Action: action}
	if o == nil || o.svc == nil || o.reg == nil {
		return res, fmt.Errorf("space operations unavailable")
	}
	items = topLevelItems(items)
	if len(items) == 0 {
		return res, nil
	}
	planned, err := o.planCopiesWithPolicies(ctx, items, destHost, destDir, policy, perSource)
	if err != nil {
		for _, it := range items {
			res.Items = append(res.Items, ItemResult{Item: it, Status: "failed", Error: err.Error()})
		}
		return res, nil
	}

	sameHost := map[provider.HostID][]plannedItem{}
	crossHost := map[provider.HostID][]plannedItem{}

	for _, p := range planned {
		if p.skip {
			res.Items = append(res.Items, ItemResult{Item: p.item, Status: "skipped", Error: p.skipMsg})
			continue
		}
		if p.item.HostID == destHost {
			sameHost[p.item.HostID] = append(sameHost[p.item.HostID], p)
		} else {
			crossHost[p.item.HostID] = append(crossHost[p.item.HostID], p)
		}
	}

	results := make([]ItemResult, len(planned))
	index := map[string]int{}
	for i, p := range planned {
		index[p.item.ID] = i
		if p.skip {
			results[i] = ItemResult{Item: p.item, Status: "skipped", Error: p.skipMsg}
		}
	}

	// Same-host items: execute directly per item.
	for _, group := range sameHost {
		for _, p := range group {
			r := o.sameHostOne(ctx, action, p, destHost)
			results[index[p.item.ID]] = r
		}
	}

	// Cross-host groups: one transfer task per source host.
	if len(crossHost) > 0 {
		var mu sync.Mutex
		var wg sync.WaitGroup
		for srcHost, group := range crossHost {
			srcHost := srcHost
			group := group
			wg.Add(1)
			go func() {
				defer wg.Done()
				gr := o.crossHostGroup(ctx, action, srcHost, destHost, destDir, group)
				mu.Lock()
				for _, r := range gr {
					if idx, ok := index[r.Item.ID]; ok {
						results[idx] = r
					}
				}
				mu.Unlock()
			}()
		}
		wg.Wait()
	}

	res.Items = results
	o.afterResults(ctx, action, destHost, res.Items)
	return res, nil
}

func (o *Ops) sameHostOne(ctx context.Context, action BatchAction, p plannedItem, destHost provider.HostID) ItemResult {
	r := ItemResult{Item: p.item, DestPath: p.destPath}
	dp, ok := o.reg.Get(destHost)
	if !ok {
		r.Status, r.Error = "failed", "destination host not found"
		return r
	}
	if p.item.Path == p.destPath {
		r.Status, r.Error = "failed", "source and destination are the same path"
		return r
	}
	// For overwrite, move any pre-existing target to trash first; restore it if
	// the copy/move itself fails.
	var trashedPath string
	if _, err := dp.Stat(ctx, p.destPath); err == nil {
		trashed, terr := dp.MoveToTrash(ctx, p.destPath)
		if terr == nil {
			trashedPath = trashed
		} else if terr != nil && dp.Kind() == "s3" {
			if derr := dp.DeletePermanent(ctx, p.destPath); derr != nil {
				r.Status, r.Error = "failed", derr.Error()
				return r
			}
		} else if terr != nil {
			r.Status, r.Error = "failed", terr.Error()
			return r
		}
	}
	var err error
	if action == ActionMove {
		err = dp.Rename(ctx, p.item.Path, p.destPath)
	} else {
		err = dp.Copy(ctx, p.item.Path, p.destPath)
	}
	if err != nil {
		if trashedPath != "" {
			_ = dp.Rename(ctx, trashedPath, p.destPath)
		}
		r.Status, r.Error = "failed", err.Error()
		return r
	}
	r.Status = "completed"
	return r
}

func (o *Ops) crossHostGroup(ctx context.Context, action BatchAction, srcHost, dstHost provider.HostID, destDir string, group []plannedItem) []ItemResult {
	results := make([]ItemResult, 0, len(group))
	sp, ok := o.reg.Get(srcHost)
	if !ok {
		for _, p := range group {
			results = append(results, ItemResult{Item: p.item, Status: "failed", Error: "source host not found"})
		}
		return results
	}
	if !sp.Online() && sp.Kind() != "local" {
		for _, p := range group {
			results = append(results, ItemResult{Item: p.item, Status: "failed", Error: "source host is offline"})
		}
		return results
	}
	if o.transfers == nil {
		for _, p := range group {
			results = append(results, ItemResult{Item: p.item, Status: "failed", Error: "transfer manager unavailable"})
		}
		return results
	}
	paths := make([]string, 0, len(group))
	overrides := make(map[string]string, len(group))
	for _, p := range group {
		paths = append(paths, p.item.Path)
		overrides[p.item.Path] = p.destName
	}
	done := make(chan transfer.TaskView, 1)
	tv, err := o.transfers.Enqueue(transfer.EnqueueRequest{
		SourceHostID:      srcHost,
		DestHostID:        dstHost,
		SourcePaths:       paths,
		DestDir:           destDir,
		ConflictPolicy:    transfer.ConflictOverwrite,
		RootNameOverrides: overrides,
		DisplayName:       fmt.Sprintf("Sonar Space (%d)", len(group)),
		OnComplete: func(tv transfer.TaskView) {
			select {
			case done <- tv:
			default:
			}
		},
	})
	if err != nil {
		for _, p := range group {
			results = append(results, ItemResult{Item: p.item, Status: "failed", Error: err.Error()})
		}
		return results
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
waitLoop:
	for {
		select {
		case tv = <-done:
			break waitLoop
		case <-ticker.C:
			if cur, ok := o.transfers.Get(tv.ID); ok && cur.Status.IsTerminal() {
				tv = cur
				break waitLoop
			}
		case <-ctx.Done():
			_ = o.transfers.Cancel(tv.ID)
			for _, p := range group {
				results = append(results, ItemResult{Item: p.item, Status: "failed", Error: "canceled"})
			}
			return results
		}
	}
	for _, p := range group {
		r := ItemResult{Item: p.item, DestPath: p.destPath}
		if tv.Status != transfer.StatusCompleted {
			r.Status = "failed"
			r.Error = tv.ErrorMsg
			if r.Error == "" {
				r.Error = string(tv.Status)
			}
			results = append(results, r)
			continue
		}
		// For moves, only delete the source after the destination copy completed.
		if action == ActionMove {
			cleanupErr := o.removeMovedSource(ctx, sp, p.item)
			if cleanupErr != nil {
				r.Status = "failed"
				r.Error = "copied, but could not remove source: " + cleanupErr.Error()
				results = append(results, r)
				continue
			}
		}
		r.Status = "completed"
		results = append(results, r)
	}
	return results
}

func (o *Ops) removeMovedSource(ctx context.Context, sp provider.FileProvider, it Item) error {
	_, err := sp.MoveToTrash(ctx, it.Path)
	if err == nil {
		return nil
	}
	if sp.Kind() == "s3" {
		return sp.DeletePermanent(ctx, it.Path)
	}
	return err
}

// afterResults updates staging references based on successful operations.
func (o *Ops) afterResults(ctx context.Context, action BatchAction, destHost provider.HostID, results []ItemResult) {
	if o.svc == nil {
		return
	}
	var removeIDs []string
	for _, r := range results {
		if r.Status != "completed" {
			continue
		}
		if action != ActionMove {
			continue
		}
		if r.Item.ID != "" {
			removeIDs = append(removeIDs, r.Item.ID)
		}
		oldHost := r.Item.HostID
		if oldHost == destHost {
			// Same-host move: keep unselected staged descendants pointing at the
			// new location, then remove the selected items themselves.
			_ = o.svc.RemapRefs(ctx, oldHost, r.Item.Path, r.DestPath, baseNameOfPath(r.DestPath), r.Item.IsDir)
		} else {
			// Cross-host move: everything under a moved directory left this host.
			_, _ = o.svc.RemoveMatching(ctx, oldHost, []string{r.Item.Path}, true)
		}
	}
	if len(removeIDs) > 0 {
		_, _ = o.svc.Remove(ctx, removeIDs)
	}
}

// DeleteItems deletes sources (or staging-owned archive files) and removes them
// from the staging space only when deletion succeeded.
func (o *Ops) DeleteItems(ctx context.Context, items []Item, permanent bool) (BatchResult, error) {
	res := BatchResult{Action: ActionDelete}
	if o == nil || o.svc == nil || o.reg == nil {
		return res, fmt.Errorf("space operations unavailable")
	}
	items = topLevelItems(items)
	var removeIDs []string
	var deleteRefs []Item
	for _, it := range items {
		if it.Kind == KindManaged {
			// A managed archive is trashed like any real local file.
			err := o.fops.Trash(ctx, it.HostID, it.Path)
			if err != nil && permanent {
				err = o.deletePermanent(ctx, it)
			}
			if err != nil {
				res.Items = append(res.Items, ItemResult{Item: it, Status: "failed", Error: err.Error()})
				continue
			}
			removeIDs = append(removeIDs, it.ID)
			res.Items = append(res.Items, ItemResult{Item: it, Status: "completed"})
			continue
		}
		deleteRefs = append(deleteRefs, it)
	}
	byHost := map[provider.HostID][]Item{}
	for _, it := range deleteRefs {
		byHost[it.HostID] = append(byHost[it.HostID], it)
	}
	for host, group := range byHost {
		prov, ok := o.reg.Get(host)
		if !ok {
			for _, it := range group {
				res.Items = append(res.Items, ItemResult{Item: it, Status: "failed", Error: "host not found"})
			}
			continue
		}
		for _, it := range group {
			r := ItemResult{Item: it}
			var err error
			if permanent {
				err = prov.DeletePermanent(ctx, it.Path)
			} else {
				_, err = prov.MoveToTrash(ctx, it.Path)
				if err != nil && prov.Kind() == "s3" {
					err = prov.DeletePermanent(ctx, it.Path)
				}
			}
			if err != nil {
				r.Status, r.Error = "failed", err.Error()
			} else {
				r.Status = "completed"
				removeIDs = append(removeIDs, it.ID)
				// Deleting a directory also invalidates staged descendants.
				_, _ = o.svc.RemoveMatching(ctx, host, []string{it.Path}, true)
			}
			res.Items = append(res.Items, r)
		}
	}
	if len(removeIDs) > 0 {
		_, _ = o.svc.Remove(ctx, removeIDs)
	}
	return res, nil
}

func (o *Ops) deletePermanent(ctx context.Context, it Item) error {
	prov, ok := o.reg.Get(it.HostID)
	if !ok {
		return fmt.Errorf("host not found: %s", it.HostID)
	}
	return prov.DeletePermanent(ctx, it.Path)
}
