package icloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/11ucas/sonar/internal/i18n"
)

const (
	cloudDocsFolderName = "com~apple~CloudDocs"
	documentsFolderName = "Documents"
)

// Status describes the local availability and permission state of macOS iCloud Drive.
type Status struct {
	Available        bool
	PermissionDenied bool
	RootDir          string
	MobileDocsDir    string
}

// AppContainer represents an iCloud app container whose Documents directory is aggregated
// into the iCloud Drive root (matching macOS Finder behavior).
type AppContainer struct {
	ID           string
	ContainerDir string
	DocumentsDir string
	DisplayName  string
}

// Crumb represents a single display segment in an iCloud breadcrumb path.
type Crumb struct {
	Label string
	Path  string
}

var (
	datalessTestMu   sync.RWMutex
	datalessTestHook func(path string) bool
)

// SetDatalessTestHook registers a test-only predicate to simulate macOS SF_DATALESS files on any OS.
// Pass nil to clear. Returns a restore function.
func SetDatalessTestHook(fn func(path string) bool) func() {
	datalessTestMu.Lock()
	prev := datalessTestHook
	datalessTestHook = fn
	datalessTestMu.Unlock()
	return func() {
		datalessTestMu.Lock()
		datalessTestHook = prev
		datalessTestMu.Unlock()
	}
}

// MobileDocsDir returns ~/Library/Mobile Documents for home.
func MobileDocsDir(home string) string {
	if strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(filepath.Clean(home), "Library", "Mobile Documents")
}

// DriveRoot returns ~/Library/Mobile Documents/com~apple~CloudDocs for home.
func DriveRoot(home string) string {
	md := MobileDocsDir(home)
	if md == "" {
		return ""
	}
	return filepath.Join(md, cloudDocsFolderName)
}

// DriveRootFromMobileDocs returns <mobileDocsDir>/com~apple~CloudDocs.
func DriveRootFromMobileDocs(mobileDocsDir string) string {
	if strings.TrimSpace(mobileDocsDir) == "" {
		return ""
	}
	return filepath.Join(filepath.Clean(mobileDocsDir), cloudDocsFolderName)
}

// Detect checks whether local iCloud Drive is enabled and readable for home on platformOS.
// On non-macOS platforms or when iCloud Drive does not exist, Available is false.
func Detect(home, platformOS string) Status {
	if platformOS == "" {
		platformOS = runtime.GOOS
	}
	if platformOS != "darwin" || strings.TrimSpace(home) == "" {
		return Status{}
	}
	md := MobileDocsDir(home)
	root := DriveRoot(home)

	st, err := os.Stat(root)
	if err != nil {
		if os.IsPermission(err) {
			return Status{
				Available:        true,
				PermissionDenied: true,
				RootDir:          root,
				MobileDocsDir:    md,
			}
		}
		// Check if Mobile Documents exists with permission denied.
		if _, mdErr := os.Stat(md); mdErr != nil && os.IsPermission(mdErr) {
			return Status{
				Available:        true,
				PermissionDenied: true,
				RootDir:          root,
				MobileDocsDir:    md,
			}
		}
		return Status{}
	}
	if !st.IsDir() {
		return Status{}
	}
	f, err := os.Open(root)
	if err != nil {
		if os.IsPermission(err) {
			return Status{
				Available:        true,
				PermissionDenied: true,
				RootDir:          root,
				MobileDocsDir:    md,
			}
		}
		return Status{
			Available:     true,
			RootDir:       root,
			MobileDocsDir: md,
		}
	}
	_ = f.Close()
	return Status{
		Available:     true,
		RootDir:       root,
		MobileDocsDir: md,
	}
}

// IsDataless reports whether info (from os.Lstat / DirEntry.Info) represents a macOS SF_DATALESS file.
func IsDataless(path string, info os.FileInfo) bool {
	if info != nil && info.IsDir() {
		return false
	}
	datalessTestMu.RLock()
	hook := datalessTestHook
	datalessTestMu.RUnlock()
	if hook != nil && hook(filepath.Clean(path)) {
		return true
	}
	return isDatalessFileInfo(info)
}

// IsCloudOnlyPath reports whether path is an undownloaded iCloud file (either a legacy `.icloud` stub
// or a modern macOS SF_DATALESS file) using metadata-only os.Lstat without triggering a download.
func IsCloudOnlyPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	clean := filepath.Clean(path)
	if IsPlaceholderName(filepath.Base(clean)) {
		return true
	}
	datalessTestMu.RLock()
	hook := datalessTestHook
	datalessTestMu.RUnlock()
	if hook != nil && hook(clean) {
		return true
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return false
	}
	return isDatalessFileInfo(info)
}

// IsDriveRoot reports whether dirPath equals the iCloud Drive com~apple~CloudDocs root.
func IsDriveRoot(mobileDocsDir, dirPath string) bool {
	if mobileDocsDir == "" || dirPath == "" {
		return false
	}
	return filepath.Clean(dirPath) == DriveRootFromMobileDocs(mobileDocsDir)
}

// IsUnderMobileDocs reports whether targetPath equals or resides inside mobileDocsDir
// using a purely lexical path check (never touches the filesystem or triggers macOS TCC).
func IsUnderMobileDocs(mobileDocsDir, targetPath string) bool {
	if strings.TrimSpace(mobileDocsDir) == "" || strings.TrimSpace(targetPath) == "" {
		return false
	}
	cleanMD := filepath.Clean(mobileDocsDir)
	cleanTarget := filepath.Clean(targetPath)
	if cleanTarget == cleanMD {
		return true
	}
	return strings.HasPrefix(cleanTarget, cleanMD+string(os.PathSeparator))
}

// DiscoverAppContainers scans mobileDocsDir for third-party and Apple app containers
// containing a Documents subdirectory (excluding com~apple~CloudDocs).
func DiscoverAppContainers(mobileDocsDir, lang string) []AppContainer {
	if strings.TrimSpace(mobileDocsDir) == "" {
		return nil
	}
	cleanMD := filepath.Clean(mobileDocsDir)
	des, err := os.ReadDir(cleanMD)
	if err != nil {
		return nil
	}
	var out []AppContainer
	for _, de := range des {
		id := de.Name()
		if id == "" || id == cloudDocsFolderName || strings.HasPrefix(id, ".") {
			continue
		}
		containerDir := filepath.Join(cleanMD, id)
		docsDir := filepath.Join(containerDir, documentsFolderName)
		st, err := os.Stat(docsDir)
		if err != nil || !st.IsDir() {
			continue
		}
		out = append(out, AppContainer{
			ID:           id,
			ContainerDir: containerDir,
			DocumentsDir: docsDir,
			DisplayName:  ResolveAppContainerName(id, lang),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].DisplayName) < strings.ToLower(out[j].DisplayName)
	})
	return out
}

// MatchAppContainerRoot reports whether dirPath is the top-level Documents directory
// of an iCloud app container under mobileDocsDir.
func MatchAppContainerRoot(mobileDocsDir, dirPath, lang string) (AppContainer, bool) {
	if mobileDocsDir == "" || dirPath == "" {
		return AppContainer{}, false
	}
	cleanMD := filepath.Clean(mobileDocsDir)
	cleanDir := filepath.Clean(dirPath)
	rel, err := filepath.Rel(cleanMD, cleanDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return AppContainer{}, false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 2 || parts[0] == cloudDocsFolderName || parts[0] == "" || strings.HasPrefix(parts[0], ".") || parts[1] != documentsFolderName {
		return AppContainer{}, false
	}
	id := parts[0]
	return AppContainer{
		ID:           id,
		ContainerDir: filepath.Join(cleanMD, id),
		DocumentsDir: cleanDir,
		DisplayName:  ResolveAppContainerName(id, lang),
	}, true
}

// MatchAppContainerDescendant reports whether targetPath is equal to or inside an app container's Documents directory.
func MatchAppContainerDescendant(mobileDocsDir, targetPath, lang string) (AppContainer, string, bool) {
	if mobileDocsDir == "" || targetPath == "" {
		return AppContainer{}, "", false
	}
	cleanMD := filepath.Clean(mobileDocsDir)
	cleanTarget := filepath.Clean(targetPath)
	rel, err := filepath.Rel(cleanMD, cleanTarget)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return AppContainer{}, "", false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 || parts[0] == cloudDocsFolderName || parts[0] == "" || strings.HasPrefix(parts[0], ".") || parts[1] != documentsFolderName {
		return AppContainer{}, "", false
	}
	id := parts[0]
	docsDir := filepath.Join(cleanMD, id, documentsFolderName)
	subRel := ""
	if len(parts) > 2 {
		subRel = strings.Join(parts[2:], "/")
	}
	return AppContainer{
		ID:           id,
		ContainerDir: filepath.Join(cleanMD, id),
		DocumentsDir: docsDir,
		DisplayName:  ResolveAppContainerName(id, lang),
	}, subRel, true
}

// IsSyncedDesktopOrDocumentsPath reports whether targetPath resides under ~/Desktop or ~/Documents
// when that directory points to the same physical directory as iCloud Drive's Desktop/Documents folder.
func IsSyncedDesktopOrDocumentsPath(home, mobileDocsDir, targetPath string) bool {
	if home == "" || mobileDocsDir == "" || targetPath == "" {
		return false
	}
	cleanHome := filepath.Clean(home)
	cleanTarget := filepath.Clean(targetPath)
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	sep := string(os.PathSeparator)

	for _, folder := range []string{"Desktop", "Documents"} {
		homeSub := filepath.Join(cleanHome, folder)
		if cleanTarget != homeSub && !strings.HasPrefix(cleanTarget, homeSub+sep) {
			continue
		}
		cloudSub := filepath.Join(driveRoot, folder)
		if SamePhysicalDir(homeSub, cloudSub) {
			return true
		}
	}
	return false
}

// SamePhysicalDir reports whether a and b both exist as directories and refer to the same OS file.
func SamePhysicalDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	fa, errA := os.Stat(filepath.Clean(a))
	if errA != nil || !fa.IsDir() {
		return false
	}
	fb, errB := os.Stat(filepath.Clean(b))
	if errB != nil || !fb.IsDir() {
		return false
	}
	return os.SameFile(fa, fb)
}

// IsICloudPath reports whether targetPath is inside iCloud Drive, an iCloud App container's Documents,
// or a Desktop/Documents directory synced with iCloud Drive.
func IsICloudPath(home, mobileDocsDir, targetPath string) bool {
	if mobileDocsDir == "" || targetPath == "" {
		return false
	}
	cleanTarget := filepath.Clean(targetPath)
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	sep := string(os.PathSeparator)
	if cleanTarget == driveRoot || strings.HasPrefix(cleanTarget, driveRoot+sep) {
		return true
	}
	if _, _, ok := MatchAppContainerDescendant(mobileDocsDir, cleanTarget, i18n.LangEN); ok {
		return true
	}
	return IsSyncedDesktopOrDocumentsPath(home, mobileDocsDir, cleanTarget)
}

// Breadcrumbs builds Finder-like collapsed breadcrumbs when dirPath is inside iCloud Drive
// or an aggregated App container. Returns (crumbs, true) if handled, or (nil, false) otherwise.
func Breadcrumbs(mobileDocsDir, dirPath, driveLabel, lang string) ([]Crumb, bool) {
	if mobileDocsDir == "" || dirPath == "" {
		return nil, false
	}
	if driveLabel == "" {
		driveLabel = "iCloud Drive"
	}
	cleanDir := filepath.Clean(dirPath)
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	sep := string(os.PathSeparator)

	if cleanDir == driveRoot {
		return []Crumb{{Label: driveLabel, Path: driveRoot}}, true
	}
	if strings.HasPrefix(cleanDir, driveRoot+sep) {
		out := []Crumb{{Label: driveLabel, Path: driveRoot}}
		rest := strings.TrimPrefix(cleanDir[len(driveRoot):], sep)
		cur := driveRoot
		for _, part := range strings.Split(rest, sep) {
			if part == "" {
				continue
			}
			cur = filepath.Join(cur, part)
			out = append(out, Crumb{Label: part, Path: cur})
		}
		return out, true
	}
	if app, subRel, ok := MatchAppContainerDescendant(mobileDocsDir, cleanDir, lang); ok {
		out := []Crumb{
			{Label: driveLabel, Path: driveRoot},
			{Label: app.DisplayName, Path: app.DocumentsDir},
		}
		if subRel != "" {
			cur := app.DocumentsDir
			for _, part := range strings.Split(subRel, "/") {
				if part == "" {
					continue
				}
				cur = filepath.Join(cur, part)
				out = append(out, Crumb{Label: part, Path: cur})
			}
		}
		return out, true
	}
	return nil, false
}

// CompactDisplayPath returns a human-friendly path (e.g. "iCloud Drive/Reports/a.pdf" or
// "iCloud Drive/Pages/Doc.pages") when fullPath resides in iCloud Drive or an App container.
func CompactDisplayPath(mobileDocsDir, fullPath, driveLabel, lang string) (string, bool) {
	if mobileDocsDir == "" || fullPath == "" {
		return "", false
	}
	if driveLabel == "" {
		driveLabel = "iCloud Drive"
	}
	clean := filepath.Clean(fullPath)
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	sep := string(os.PathSeparator)

	formatLeaf := func(parts []string) string {
		if len(parts) > 0 && IsPlaceholderName(parts[len(parts)-1]) {
			parts[len(parts)-1] = FallbackLogicalName(parts[len(parts)-1])
		}
		return strings.Join(parts, "/")
	}

	if clean == driveRoot {
		return driveLabel, true
	}
	if strings.HasPrefix(clean, driveRoot+sep) {
		rest := filepath.ToSlash(strings.TrimPrefix(clean[len(driveRoot):], sep))
		parts := append([]string{driveLabel}, strings.Split(rest, "/")...)
		return formatLeaf(parts), true
	}
	if app, subRel, ok := MatchAppContainerDescendant(mobileDocsDir, clean, lang); ok {
		parts := []string{driveLabel, app.DisplayName}
		if subRel != "" {
			parts = append(parts, strings.Split(subRel, "/")...)
		}
		return formatLeaf(parts), true
	}
	return "", false
}

// ParentDir returns the Finder-like parent directory for dirPath inside iCloud.
// At iCloud Drive root, it returns (driveRoot, true) to prevent escaping into ~/Library/Mobile Documents.
// At an App container Documents root, it returns (driveRoot, true).
// Returns ("", false) when dirPath is outside iCloud.
func ParentDir(mobileDocsDir, dirPath string) (string, bool) {
	if mobileDocsDir == "" || dirPath == "" {
		return "", false
	}
	cleanDir := filepath.Clean(dirPath)
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	sep := string(os.PathSeparator)

	if cleanDir == driveRoot {
		return driveRoot, true
	}
	if strings.HasPrefix(cleanDir, driveRoot+sep) {
		return filepath.Dir(cleanDir), true
	}
	if app, subRel, ok := MatchAppContainerDescendant(mobileDocsDir, cleanDir, i18n.LangEN); ok {
		if subRel == "" {
			return driveRoot, true
		}
		parent := filepath.Dir(cleanDir)
		if parent == app.ContainerDir {
			return driveRoot, true
		}
		return parent, true
	}
	return "", false
}

// IndexRoots returns all iCloud directories that should be included in the path index:
// com~apple~CloudDocs plus each App container's Documents directory.
func IndexRoots(mobileDocsDir string) []string {
	if strings.TrimSpace(mobileDocsDir) == "" {
		return nil
	}
	driveRoot := DriveRootFromMobileDocs(mobileDocsDir)
	var roots []string
	if st, err := os.Stat(driveRoot); err == nil && st.IsDir() {
		roots = append(roots, driveRoot)
	}
	for _, app := range DiscoverAppContainers(mobileDocsDir, i18n.LangEN) {
		roots = append(roots, app.DocumentsDir)
	}
	return roots
}

type localizedAppName struct {
	en string
	zh string
}

var knownAppContainers = map[string]localizedAppName{
	"com~apple~pages":                  {en: "Pages", zh: "Pages 文稿"},
	"com~apple~numbers":                {en: "Numbers", zh: "Numbers 表格"},
	"com~apple~keynote":                {en: "Keynote", zh: "Keynote 讲演"},
	"com~apple~preview":                {en: "Preview", zh: "预览"},
	"com~apple~textedit":               {en: "TextEdit", zh: "文本编辑"},
	"com~apple~quicktimeplayerx":       {en: "QuickTime Player", zh: "QuickTime Player"},
	"com~apple~scripteditor2":          {en: "Script Editor", zh: "脚本编辑器"},
	"com~apple~automator":              {en: "Automator", zh: "自动操作"},
	"com~apple~garageband":             {en: "GarageBand", zh: "库乐队"},
	"com~apple~garageband10":           {en: "GarageBand", zh: "库乐队"},
	"com~apple~imovie":                 {en: "iMovie", zh: "iMovie 剪辑"},
	"com~apple~mail":                   {en: "Mail", zh: "邮件"},
	"com~apple~notes":                  {en: "Notes", zh: "备忘录"},
	"com~apple~shoebox":                {en: "Wallet", zh: "钱包"},
	"icloud~com~apple~ibooks":          {en: "Books", zh: "图书"},
	"icloud~com~apple~notes":           {en: "Notes", zh: "备忘录"},
	"icloud~com~apple~freeform":        {en: "Freeform", zh: "无边记"},
	"icloud~com~apple~playgrounds":     {en: "Swift Playgrounds", zh: "Swift Playgrounds"},
	"icloud~com~apple~mobilesafari":    {en: "Safari", zh: "Safari 浏览器"},
	"icloud~is~workflow~my~workflows":  {en: "Shortcuts", zh: "快捷指令"},
	"icloud~md~obsidian":               {en: "Obsidian", zh: "Obsidian"},
	"icloud~com~readdle~pdfexpert5":    {en: "PDF Expert", zh: "PDF Expert"},
	"icloud~com~goodnotesapp~x":        {en: "GoodNotes", zh: "GoodNotes"},
	"icloud~com~notability~notability": {en: "Notability", zh: "Notability"},
	"icloud~com~culturedcode~things":   {en: "Things", zh: "Things"},
	"icloud~com~ulyssesapp~mac":        {en: "Ulysses", zh: "Ulysses"},
	"icloud~com~bear-writer~bear":      {en: "Bear", zh: "熊掌记"},
	"icloud~com~bohemiancoding~sketch": {en: "Sketch", zh: "Sketch"},
	"icloud~com~pixelmatorteam~pixelmator": {en: "Pixelmator", zh: "Pixelmator"},
	"icloud~com~mindnode~mindnode":     {en: "MindNode", zh: "MindNode"},
}

// ResolveAppContainerName maps an iCloud container ID (e.g. "com~apple~Pages", "iCloud~md~obsidian")
// into a Finder-friendly display name localized for lang.
func ResolveAppContainerName(containerID, lang string) string {
	id := strings.TrimSpace(containerID)
	if id == "" {
		return ""
	}
	lower := strings.ToLower(id)
	if entry, ok := knownAppContainers[lower]; ok {
		if lang == i18n.LangZH && entry.zh != "" {
			return entry.zh
		}
		return entry.en
	}
	// Strip optional Apple TeamID prefix (e.g. "F3LWYJ7GM7~com~apple~Pages")
	if tilde := strings.IndexByte(lower, '~'); tilde > 0 && tilde <= 12 {
		stripped := lower[tilde+1:]
		if entry, ok := knownAppContainers[stripped]; ok {
			if lang == i18n.LangZH && entry.zh != "" {
				return entry.zh
			}
			return entry.en
		}
	}

	parts := strings.Split(id, "~")
	for i := len(parts) - 1; i >= 0; i-- {
		seg := strings.TrimSpace(parts[i])
		if seg == "" {
			continue
		}
		low := strings.ToLower(seg)
		if low == "mac" || low == "ios" || low == "app" || low == "icloud" || low == "documents" {
			continue
		}
		return prettifyContainerSegment(seg)
	}
	return id
}

func prettifyContainerSegment(seg string) string {
	if seg == "" {
		return ""
	}
	runes := []rune(seg)
	allLower := true
	for _, r := range runes {
		if unicode.IsUpper(r) {
			allLower = false
			break
		}
	}
	if allLower {
		runes[0] = unicode.ToUpper(runes[0])
		return string(runes)
	}
	return seg
}

// SyncOps abstracts macOS `brctl` download and evict operations for testability.
type SyncOps interface {
	Download(ctx context.Context, path string) error
	Evict(ctx context.Context, path string) error
}

// DefaultSyncOps executes macOS `brctl download` / `brctl evict` without CGO.
type DefaultSyncOps struct {
	PollInterval time.Duration
	WaitTimeout  time.Duration
}

// Download invokes `brctl download <path>` and waits until the file is materialized locally
// (or until ctx / WaitTimeout expires).
func (d DefaultSyncOps) Download(ctx context.Context, path string) error {
	clean := filepath.Clean(path)
	if clean == "" {
		return errors.New("empty path")
	}
	cmd := exec.CommandContext(ctx, "brctl", "download", clean)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("brctl download: %s", msg)
		}
		return fmt.Errorf("brctl download: %w", err)
	}

	// Determine the target materialized path.
	target := clean
	if info, ok := ParsePlaceholderPath(clean); ok {
		target = LogicalPathForStub(clean, info.LogicalName)
	}

	poll := d.PollInterval
	if poll <= 0 {
		poll = 250 * time.Millisecond
	}
	timeout := d.WaitTimeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	isMaterialized := func() bool {
		st, err := os.Lstat(target)
		if err != nil {
			return false
		}
		return !IsDataless(target, st)
	}
	if isMaterialized() {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("iCloud download timed out for %s", filepath.Base(target))
		case <-ticker.C:
			if isMaterialized() {
				return nil
			}
		}
	}
}

// Evict invokes `brctl evict <path>` to release local disk space while keeping the file in iCloud.
func (d DefaultSyncOps) Evict(ctx context.Context, path string) error {
	clean := filepath.Clean(path)
	if clean == "" {
		return errors.New("empty path")
	}
	cmd := exec.CommandContext(ctx, "brctl", "evict", clean)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("brctl evict: %s", msg)
		}
		return fmt.Errorf("brctl evict: %w", err)
	}
	return nil
}
