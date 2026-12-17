package space

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
)

// ArchiveProgress reports archive creation progress.
type ArchiveProgress struct {
	Files int
	Name  string
}

// ArchiveOptions tunes archive creation.
type ArchiveOptions struct {
	OnProgress func(ArchiveProgress)
}

// ArchiveService creates real archives inside the staging space from references
// on any number of hosts.
type ArchiveService struct {
	svc *Service
	reg *provider.Registry
}

// NewArchiveService creates an archive builder bound to the staging service.
func NewArchiveService(svc *Service, reg *provider.Registry) *ArchiveService {
	return &ArchiveService{svc: svc, reg: reg}
}

// ArchiveStem chooses an archive display stem for selected items.
func ArchiveStem(items []Item, fallback string) string {
	if fallback == "" {
		fallback = "Archive"
	}
	if len(items) != 1 {
		return fallback
	}
	name := items[0].Name
	if name == "" {
		name = baseName(items[0].Path)
	}
	if !items[0].IsDir {
		if ext := filepath.Ext(name); ext != "" {
			if stem := strings.TrimSuffix(name, ext); stem != "" {
				return stem
			}
		}
	}
	if name == "" || name == "." || name == "/" {
		return fallback
	}
	return name
}

func baseName(p string) string {
	p = strings.TrimRight(p, "/\\")
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func sanitizeArchiveName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.Trim(name, "/")
	if name == "" || name == "." || name == ".." {
		return "item"
	}
	return name
}

func uniqueArchiveName(name string, used map[string]bool) string {
	base := sanitizeArchiveName(name)
	if !used[base] {
		used[base] = true
		return base
	}
	ext := ""
	stem := base
	if dot := strings.LastIndex(base, "."); dot > 0 {
		stem, ext = base[:dot], base[dot:]
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

// uniqueDisplayName appends a suffix when another staged item already uses name.
func (a *ArchiveService) uniqueDisplayName(ctx context.Context, base string) string {
	items, _ := a.svc.List(ctx)
	used := make(map[string]bool, len(items))
	for _, it := range items {
		used[it.Name] = true
	}
	return uniqueArchiveName(base, used)
}

// Archive streams the selected staged items into a new local archive and adds
// the real archive file to the staging space. Source items remain staged.
func (a *ArchiveService) Archive(ctx context.Context, items []Item, format fileops.ArchiveFormat, opts ArchiveOptions) (Item, error) {
	if a == nil || a.svc == nil || a.reg == nil {
		return Item{}, fmt.Errorf("archive service unavailable")
	}
	if len(items) == 0 {
		return Item{}, fmt.Errorf("no items selected")
	}
	spec, ok := fileops.ArchiveFormatSpec(format)
	if !ok {
		return Item{}, fmt.Errorf("unsupported archive format: %s", format)
	}
	// Archive creation always works on the currently staged items of these ids.
	current, err := a.svc.List(ctx)
	if err != nil {
		return Item{}, err
	}
	byID := make(map[string]Item, len(current))
	for _, it := range current {
		byID[it.ID] = it
	}
	selected := make([]Item, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		cur, ok := byID[it.ID]
		if !ok {
			return Item{}, fmt.Errorf("item %q is no longer in Sonar Space", it.Name)
		}
		if !seen[cur.ID] {
			seen[cur.ID] = true
			selected = append(selected, cur)
		}
	}
	selected = topLevelItems(selected)

	dir := filepath.Join(a.svc.ArtifactDir(), "archives")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Item{}, err
	}
	id := newItemID()
	finalPath := filepath.Join(dir, id+spec.Ext)
	tmpPath := finalPath + ".part"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return Item{}, err
	}
	committed := false
	defer func() {
		_ = f.Close()
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()
	sink, err := fileops.NewArchiveSink(f, format)
	if err != nil {
		return Item{}, err
	}

	hosts := map[provider.HostID]bool{}
	for _, it := range selected {
		hosts[it.HostID] = true
	}
	multiHost := len(hosts) > 1
	hostRoots := map[provider.HostID]string{}
	if multiHost {
		usedHostRoots := map[string]bool{}
		for _, it := range selected {
			if _, ok := hostRoots[it.HostID]; ok {
				continue
			}
			hostName := string(it.HostID)
			if prov, ok := a.reg.Get(it.HostID); ok {
				if name := strings.TrimSpace(prov.DisplayName()); name != "" {
					hostName = name
				}
			}
			hostRoots[it.HostID] = uniqueArchiveName(hostName, usedHostRoots)
		}
	}
	usedByHost := map[provider.HostID]map[string]bool{}
	filesDone := 0
	for _, it := range selected {
		prov, ok := a.reg.Get(it.HostID)
		if !ok {
			return Item{}, fmt.Errorf("host not found: %s", it.HostID)
		}
		relRoot := hostRoots[it.HostID]
		used := usedByHost[it.HostID]
		if used == nil {
			used = map[string]bool{}
			usedByHost[it.HostID] = used
		}
		rel := uniqueArchiveName(it.Name, used)
		if relRoot != "" {
			rel = path.Join(relRoot, rel)
		}
		if err := ctx.Err(); err != nil {
			return Item{}, err
		}
		if err := a.walkProvider(ctx, prov, it.Path, rel, sink, &filesDone, opts.OnProgress); err != nil {
			return Item{}, fmt.Errorf("%s: %w", it.Name, err)
		}
	}
	if err := sink.Close(); err != nil {
		return Item{}, err
	}
	if err := f.Close(); err != nil {
		return Item{}, err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return Item{}, err
	}
	committed = true
	displayBase := ArchiveStem(selected, "Space Archive") + spec.Ext
	displayName := a.uniqueDisplayName(ctx, displayBase)
	item, _, err := a.svc.AddManaged(ctx, finalPath, displayName, false)
	if err != nil {
		_ = os.Remove(finalPath)
		return Item{}, err
	}
	return item, nil
}

func (a *ArchiveService) walkProvider(ctx context.Context, prov provider.FileProvider, srcPath, archiveRel string, sink fileops.ArchiveSink, filesDone *int, onProgress func(ArchiveProgress)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ent, err := prov.Stat(ctx, srcPath)
	if err != nil {
		return err
	}
	modTime := ent.ModTime
	if modTime.IsZero() {
		modTime = time.Now()
	}
	if ent.Symlink != "" {
		return sink.AddSymlink(archiveRel, ent.Symlink, fs.FileMode(ent.Mode), modTime)
	}
	if !ent.IsDir {
		rc, size, err := prov.OpenRead(ctx, srcPath, provider.ReadRange{})
		if err != nil {
			return err
		}
		defer rc.Close()
		if size <= 0 {
			size = ent.Size
		}
		if size < 0 {
			size = 0
		}
		if err := sink.AddFile(archiveRel, size, fs.FileMode(ent.Mode), modTime, fileops.NewContextReader(ctx, rc)); err != nil {
			return err
		}
		(*filesDone)++
		if onProgress != nil {
			onProgress(ArchiveProgress{Files: *filesDone, Name: ent.Name})
		}
		return nil
	}
	if err := sink.AddDir(archiveRel, fs.FileMode(ent.Mode), modTime); err != nil {
		return err
	}
	children, err := prov.ListDir(ctx, srcPath)
	if err != nil {
		return err
	}
	sort.SliceStable(children, func(i, j int) bool { return children[i].Name < children[j].Name })
	for _, ch := range children {
		if ch.Name == "." || ch.Name == ".." {
			continue
		}
		childRel := path.Join(archiveRel, sanitizeArchiveName(ch.Name))
		if err := a.walkProvider(ctx, prov, ch.Path, childRel, sink, filesDone, onProgress); err != nil {
			return err
		}
	}
	return nil
}

// topLevelItems drops items that are inside another selected directory on the same host.
func topLevelItems(items []Item) []Item {
	out := make([]Item, 0, len(items))
	for i, it := range items {
		nested := false
		for j, other := range items {
			if i == j || other.HostID != it.HostID || !other.IsDir {
				continue
			}
			prefix := strings.TrimRight(other.Path, "/\\")
			if prefix != "" && (strings.HasPrefix(it.Path, prefix+"/") || strings.HasPrefix(it.Path, prefix+`\`)) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, it)
		}
	}
	return out
}
