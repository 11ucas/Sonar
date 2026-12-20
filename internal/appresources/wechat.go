package appresources

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var imageExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".jfif": true, ".png": true, ".gif": true,
	".webp": true, ".bmp": true, ".tif": true, ".tiff": true, ".heic": true,
	".heif": true, ".avif": true, ".ico": true, ".svg": true,
}

var videoExtensions = map[string]bool{
	".mp4": true, ".mov": true, ".m4v": true, ".avi": true, ".mkv": true,
	".webm": true, ".wmv": true, ".flv": true, ".3gp": true, ".mpeg": true,
	".mpg": true, ".ts": true,
}

// Detect cheaply locates WeChat data roots for the current platform. It never
// walks resource directories.
func Detect(opts Options) Discovery {
	var disc Discovery
	platform := strings.ToLower(strings.TrimSpace(opts.Platform))
	home := strings.TrimSpace(opts.HomeDir)
	if home == "" && (platform == "darwin" || platform == "windows") {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	if home == "" {
		return disc
	}
	var candidates []Root
	switch platform {
	case "darwin":
		candidates = append(candidates, macOSWeChatRoots(home)...)
	case "windows":
		candidates = append(candidates, windowsWeChatRoots(home, opts.env)...)
	default:
		return disc
	}

	seen := make(map[string]bool)
	for _, c := range candidates {
		if strings.TrimSpace(c.Path) == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(c.Path))
		if seen[key] {
			continue
		}
		seen[key] = true
		found, denied := probeRoot(c.Path)
		if denied {
			disc.PermissionDenied = true
		}
		if found {
			disc.Roots = append(disc.Roots, Root{Path: c.Path, Layout: c.Layout})
		}
	}
	return disc
}

func probeRoot(path string) (found, denied bool) {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return false, false
		}
		if _, rerr := os.ReadDir(path); rerr != nil {
			if IsPermissionError(rerr) {
				return true, true
			}
			// The directory exists; let Scan surface the specific error.
			return true, false
		}
		return true, false
	}
	if IsPermissionError(err) {
		// Treat a permission-blocked candidate as present so the sidebar can
		// offer the Full Disk Access / permission guide.
		return true, true
	}
	return false, false
}

func macOSWeChatRoots(home string) []Root {
	containerData := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
	return []Root{
		{
			Path:   filepath.Join(containerData, "Documents", "xwechat_files"),
			Layout: LayoutWeChat4,
		},
		{
			Path:   filepath.Join(containerData, "Library", "Application Support", "com.tencent.xinWeChat"),
			Layout: LayoutWeChat3Mac,
		},
		{
			// Non-container legacy location occasionally left behind by old builds.
			Path:   filepath.Join(home, "Library", "Application Support", "com.tencent.xinWeChat"),
			Layout: LayoutWeChat3Mac,
		},
	}
}

func windowsWeChatRoots(home string, env func(string) string) []Root {
	docs := filepath.Join(home, "Documents")
	roots := []Root{
		{Path: filepath.Join(docs, "xwechat_files"), Layout: LayoutWeChat4},
		{Path: filepath.Join(home, "xwechat_files"), Layout: LayoutWeChat4},
		{Path: filepath.Join(docs, "WeChat Files"), Layout: LayoutWeChat3Win},
		{Path: filepath.Join(home, "WeChat Files"), Layout: LayoutWeChat3Win},
	}

	// Custom storage paths recorded by WeChat itself (registry / ini files).
	var rawPaths []string
	if env != nil {
		rawPaths = append(rawPaths, windowsConfigFilePaths(env)...)
	}
	rawPaths = append(rawPaths, readWindowsRegistrySavePaths()...)
	for _, raw := range rawPaths {
		raw = strings.TrimSpace(strings.Trim(raw, "\"'\x00"))
		if raw == "" {
			continue
		}
		roots = append(roots, windowsCustomRoots(filepath.Clean(raw))...)
	}
	return roots
}

// windowsCustomRoots expands a WeChat-recorded custom storage path into the
// concrete data roots that could live there. It only recognizes standard
// xwechat_files / WeChat Files shapes so unrelated paths from config files are
// not mistaken for WeChat storage.
func windowsCustomRoots(clean string) []Root {
	switch strings.ToLower(filepath.Base(clean)) {
	case "xwechat_files":
		return []Root{{Path: clean, Layout: LayoutWeChat4}}
	case "wechat files":
		return []Root{{Path: clean, Layout: LayoutWeChat3Win}}
	default:
		return []Root{
			{Path: filepath.Join(clean, "xwechat_files"), Layout: LayoutWeChat4},
			{Path: filepath.Join(clean, "WeChat Files"), Layout: LayoutWeChat3Win},
		}
	}
}

var windowsPathPattern = regexp.MustCompile("[A-Za-z]:[\\\\/][^\\x00\\r\\n\"'<>|?*]+")

func windowsConfigFilePaths(env func(string) string) []string {
	appData := strings.TrimSpace(env("APPDATA"))
	if appData == "" {
		return nil
	}
	dirs := []string{
		filepath.Join(appData, "Tencent", "xwechat", "config"),
		filepath.Join(appData, "Tencent", "WeChat", "All Users", "config"),
	}
	var out []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext != ".ini" && ext != ".cfg" && ext != ".conf" && ext != ".txt" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil || len(data) == 0 || len(data) > 256*1024 {
				continue
			}
			out = append(out, parseWindowsConfigPaths(data)...)
		}
	}
	return out
}

func parseWindowsConfigPaths(data []byte) []string {
	text := string(data)
	matches := windowsPathPattern.FindAllString(text, -1)
	var out []string
	for _, m := range matches {
		m = strings.TrimSpace(strings.TrimRight(m, "\\/"))
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

func scanWeChat4(ctx context.Context, root string, st *scanStats) {
	st.accountID = ""
	entries, err := os.ReadDir(root)
	if err != nil {
		st.rootUnreadable = true
		st.recordErr(err)
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.EqualFold(name, "all_users") || strings.EqualFold(name, "backup") {
			continue
		}
		account := filepath.Join(root, name)
		st.accountID = name
		msgDir := filepath.Join(account, "msg")
		if info, serr := os.Stat(msgDir); serr != nil || !info.IsDir() {
			if serr != nil && !os.IsNotExist(serr) {
				st.recordErr(serr)
			}
			continue
		}
		scanWeChat4MsgDir(ctx, msgDir, st)
	}
}

func scanWeChat4MsgDir(ctx context.Context, msgDir string, st *scanStats) {
	// msg/file holds document messages (and occasionally images sent as files).
	scanResourceTree(ctx, filepath.Join(msgDir, "file"), st, func(_ []string, _ string, ext string) (ResourceKind, bool, bool) {
		return classifyByExt(ext), false, true
	})
	// msg/video holds video files plus thumbnail/cover JPEGs; include videos only.
	scanResourceTree(ctx, filepath.Join(msgDir, "video"), st, func(_ []string, name string, ext string) (ResourceKind, bool, bool) {
		if IsThumbnailName(name) || !videoExtensions[ext] {
			return "", false, false
		}
		return KindVideo, false, true
	})
	// msg/attach/<chat-hash>/<YYYY-MM>/Img contains received chat images,
	// encrypted as .dat in WeChat 4.x. Exclude _t.dat thumbnails and any
	// non-resource attachment folders (Ann, Rec, voice, etc.).
	scanAttachTree(ctx, filepath.Join(msgDir, "attach"), st)
}

func scanAttachTree(ctx context.Context, attachDir string, st *scanStats) {
	info, err := os.Stat(attachDir)
	if err != nil {
		if !os.IsNotExist(err) {
			st.recordErr(err)
		}
		return
	}
	if !info.IsDir() {
		return
	}
	err = filepath.WalkDir(attachDir, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			st.recordErr(walkErr)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == attachDir {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			lower := strings.ToLower(name)
			switch lower {
			case "rec", "ann", "ptt", "audio", "voice", "emoji", "emoticon", "cache", "temp", "tmp":
				return fs.SkipDir
			}
			rel, _ := filepath.Rel(attachDir, path)
			if len(strings.Split(filepath.ToSlash(rel), "/")) > 6 {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if IsThumbnailName(name) {
			return nil
		}
		rel, _ := filepath.Rel(attachDir, path)
		parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
		dirKind := ResourceKind("")
		for _, part := range parts {
			switch strings.ToLower(part) {
			case "img", "image", "images":
				dirKind = KindImage
			case "video", "videos":
				if dirKind == "" {
					dirKind = KindVideo
				}
			case "file", "files":
				if dirKind == "" {
					dirKind = KindFile
				}
			}
		}
		if dirKind == "" {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			st.recordErr(ierr)
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch dirKind {
		case KindImage:
			if strings.HasSuffix(strings.ToLower(name), ".tmp") {
				return nil
			}
			if ext == ".dat" {
				st.addDatImage(path, name, fi)
			} else {
				st.addItem(path, name, ext, KindImage, fi, false)
			}
		case KindVideo:
			if videoExtensions[ext] {
				st.addItem(path, name, ext, KindVideo, fi, false)
			}
		case KindFile:
			kind := classifyByExt(ext)
			st.addItem(path, name, ext, kind, fi, false)
		}
		return nil
	})
	if err != nil && ctx.Err() == nil {
		st.recordErr(err)
	}
}

func scanWeChat3Windows(ctx context.Context, root string, st *scanStats) {
	st.accountID = ""
	entries, err := os.ReadDir(root)
	if err != nil {
		st.rootUnreadable = true
		st.recordErr(err)
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.EqualFold(name, "All Users") {
			continue
		}
		fsDir := filepath.Join(root, name, "FileStorage")
		if info, serr := os.Stat(fsDir); serr != nil || !info.IsDir() {
			if serr != nil && !os.IsNotExist(serr) {
				st.recordErr(serr)
			}
			continue
		}
		scanResourceTree(ctx, filepath.Join(fsDir, "File"), st, func(_ []string, _ string, ext string) (ResourceKind, bool, bool) {
			return classifyByExt(ext), false, true
		})
		scanResourceTree(ctx, filepath.Join(fsDir, "Image"), st, func(_ []string, name string, ext string) (ResourceKind, bool, bool) {
			if IsThumbnailName(name) {
				return "", false, false
			}
			return KindImage, ext == ".dat", true
		})
		scanResourceTree(ctx, filepath.Join(fsDir, "Video"), st, func(_ []string, name string, ext string) (ResourceKind, bool, bool) {
			if IsThumbnailName(name) || !videoExtensions[ext] {
				return "", false, false
			}
			return KindVideo, false, true
		})
	}
}

func scanWeChat3Mac(ctx context.Context, root string, st *scanStats) {
	st.accountID = ""
	info, err := os.Stat(root)
	if err != nil {
		if IsPermissionError(err) {
			st.rootUnreadable = true
		}
		st.recordErr(err)
		return
	}
	if !info.IsDir() {
		return
	}
	var messageTemps []string
	walkErr := walkLimited(ctx, root, 5, func(path string, d fs.DirEntry) bool {
		if d.IsDir() && strings.EqualFold(d.Name(), "MessageTemp") {
			messageTemps = append(messageTemps, path)
			return false // do not search nested MessageTemp inside it
		}
		return true
	}, st)
	if walkErr != nil && ctx.Err() == nil {
		st.recordErr(walkErr)
	}
	for _, mt := range messageTemps {
		if ctx.Err() != nil {
			return
		}
		scanMessageTemp(ctx, mt, st)
	}
}

func scanMessageTemp(ctx context.Context, messageTemp string, st *scanStats) {
	err := filepath.WalkDir(messageTemp, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			st.recordErr(walkErr)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == messageTemp {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			switch strings.ToLower(name) {
			case "ptt", "audio", "voice", "emoji", "emoticon", "cache", "temp", "tmp", "thumb", "thumbs":
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if IsThumbnailName(name) {
			return nil
		}
		rel, _ := filepath.Rel(messageTemp, path)
		parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
		dirKind := ResourceKind("")
		for i := len(parts) - 1; i >= 0; i-- {
			switch strings.ToLower(parts[i]) {
			case "file", "files":
				dirKind = KindFile
			case "image", "images":
				dirKind = KindImage
			case "video", "videos":
				dirKind = KindVideo
			}
			if dirKind != "" {
				break
			}
		}
		if dirKind == "" {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		fi, ierr := d.Info()
		if ierr != nil {
			st.recordErr(ierr)
			return nil
		}
		switch dirKind {
		case KindFile:
			st.addItem(path, name, ext, classifyByExt(ext), fi, false)
		case KindImage:
			if ext == ".dat" {
				st.addDatImage(path, name, fi)
			} else {
				st.addItem(path, name, ext, KindImage, fi, false)
			}
		case KindVideo:
			if videoExtensions[ext] {
				st.addItem(path, name, ext, KindVideo, fi, false)
			}
		}
		return nil
	})
	if err != nil && ctx.Err() == nil {
		st.recordErr(err)
	}
}

func walkLimited(ctx context.Context, root string, maxDepth int, visit func(path string, d fs.DirEntry) bool, st *scanStats) error {
	rootDepth := strings.Count(filepath.ToSlash(filepath.Clean(root)), "/")
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			st.recordErr(err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		depth := strings.Count(filepath.ToSlash(filepath.Clean(path)), "/") - rootDepth
		if path != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !visit(path, d) && d.IsDir() {
			return fs.SkipDir
		}
		if d.IsDir() && depth >= maxDepth {
			return fs.SkipDir
		}
		return nil
	})
}

func scanResourceTree(ctx context.Context, dir string, st *scanStats, classify func(relParts []string, name, ext string) (kind ResourceKind, encrypted bool, include bool)) {
	info, err := os.Stat(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			st.recordErr(err)
		}
		return
	}
	if !info.IsDir() {
		return
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			st.recordErr(walkErr)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == dir {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
		ext := strings.ToLower(filepath.Ext(name))
		kind, encrypted, include := classify(parts, name, ext)
		if !include {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			st.recordErr(ierr)
			return nil
		}
		if encrypted && ext == ".dat" {
			st.addDatImage(path, name, fi)
		} else {
			st.addItem(path, name, ext, kind, fi, encrypted)
		}
		return nil
	})
	if err != nil && ctx.Err() == nil {
		st.recordErr(err)
	}
}

func (s *scanStats) addItem(path, name, ext string, kind ResourceKind, info fs.FileInfo, encrypted bool) {
	if info == nil || info.IsDir() {
		return
	}
	s.items = append(s.items, Item{
		AppID:     AppWeChat,
		Path:      path,
		Name:      name,
		Ext:       strings.TrimPrefix(ext, "."),
		Kind:      kind,
		Size:      info.Size(),
		ModTime:   info.ModTime(),
		Encrypted: encrypted,
	})
}

func classifyByExt(lowerExt string) ResourceKind {
	if imageExtensions[lowerExt] {
		return KindImage
	}
	if videoExtensions[lowerExt] {
		return KindVideo
	}
	return KindFile
}

// IsThumbnailName reports whether name looks like a generated thumbnail or
// preview cover rather than a user-facing resource.
func IsThumbnailName(name string) bool {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	stem := strings.TrimSuffix(lower, ext)
	if stem == "" {
		return false
	}
	return strings.HasSuffix(stem, "_t") ||
		strings.HasSuffix(stem, "-t") ||
		strings.HasSuffix(stem, "_h") ||
		strings.HasSuffix(stem, "-h") ||
		strings.Contains(stem, "_thumb") ||
		strings.Contains(stem, "-thumb") ||
		strings.HasPrefix(stem, "thumb_") ||
		strings.HasPrefix(stem, "thumb-")
}
