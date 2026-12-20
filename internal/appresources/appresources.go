package appresources

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AppID identifies a supported desktop application whose download directories
// can be surfaced under Locations → App Resources.
type AppID string

const (
	AppWeChat AppID = "wechat"
)

// ResourceKind classifies a downloaded resource for filtering and display.
type ResourceKind string

const (
	KindFile  ResourceKind = "file"
	KindImage ResourceKind = "image"
	KindVideo ResourceKind = "video"
)

// Filter selects which resource kinds are visible in the App Resources view.
type Filter string

const (
	FilterAll    Filter = "all"
	FilterFiles  Filter = "files"
	FilterImages Filter = "images"
	FilterVideos Filter = "videos"
)

// Item describes one downloaded resource discovered inside an app's storage.
type Item struct {
	AppID         AppID
	Path          string
	Name          string
	Ext           string
	Kind          ResourceKind
	Size          int64
	ModTime       time.Time
	Encrypted     bool   // proprietary/encrypted format that could not be decoded
	Decoded       bool   // ContentPath points to a decoded preview/export image
	ContentPath   string // decoded local cache file used for preview, thumbnails and export
	ThumbnailOnly bool   // WXGF original shown through WeChat's generated thumbnail
	AccountID     string // WeChat account directory id used to derive V2 keys lazily
}

// MatchesFilter reports whether the item belongs to the selected type filter.
func (it Item) MatchesFilter(filter Filter) bool {
	switch filter {
	case FilterFiles:
		return it.Kind == KindFile
	case FilterImages:
		return it.Kind == KindImage
	case FilterVideos:
		return it.Kind == KindVideo
	default:
		return true
	}
}

// Layout identifies the on-disk WeChat storage layout of a discovered root.
type Layout string

const (
	LayoutWeChat4    Layout = "wechat4"     // xwechat_files/<account>/msg/...
	LayoutWeChat3Win Layout = "wechat3-win" // WeChat Files/<account>/FileStorage/...
	LayoutWeChat3Mac Layout = "wechat3-mac" // Application Support/com.tencent.xinWeChat/.../MessageTemp/...
)

// Root is one discovered WeChat storage root.
type Root struct {
	Path   string
	Layout Layout
}

// Discovery is the cheap sidebar-level detection result. It never walks the
// full resource trees; Scan does that lazily when the resource view is opened.
type Discovery struct {
	Roots            []Root
	PermissionDenied bool
}

// Found reports whether WeChat data storage (or a permission-blocked candidate)
// was detected.
func (d Discovery) Found() bool { return len(d.Roots) > 0 || d.PermissionDenied }

// ScanResult is the result of scanning all discovered WeChat roots.
type ScanResult struct {
	Items            []Item
	PermissionDenied bool
	Partial          bool // some paths could not be read while others succeeded
	Fatal            bool // nothing could be scanned; see Error
	Error            string
}

// Options controls WeChat root discovery and scanning.
type Options struct {
	Platform string // "darwin" | "windows"
	HomeDir  string
	Env      func(string) string
	CacheDir string // optional decoded image cache directory
}

func (o Options) env(key string) string {
	if o.Env != nil {
		return o.Env(key)
	}
	return os.Getenv(key)
}

// FilterItems applies the type filter and filename search query (case-insensitive,
// filename and extension only) to items.
func FilterItems(items []Item, filter Filter, query string) []Item {
	if filter == "" {
		filter = FilterAll
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if !it.MatchesFilter(filter) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Name), q) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// Scan lazily walks the discovered roots and returns deduplicated resources
// sorted newest-first by modification time.
func Scan(ctx context.Context, opts Options, disc Discovery) ScanResult {
	if ctx == nil {
		ctx = context.Background()
	}
	st := &scanStats{opts: opts, dec: newWechatDecryptor(opts)}
	accessibleRoots := 0
	failedRoots := 0
	for _, root := range disc.Roots {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(root.Path) == "" {
			continue
		}
		switch root.Layout {
		case LayoutWeChat4:
			scanWeChat4(ctx, root.Path, st)
		case LayoutWeChat3Win:
			scanWeChat3Windows(ctx, root.Path, st)
		case LayoutWeChat3Mac:
			scanWeChat3Mac(ctx, root.Path, st)
		default:
			continue
		}
		if st.rootUnreadable {
			failedRoots++
			st.rootUnreadable = false
		} else {
			accessibleRoots++
		}
	}

	items := dedupeAndSort(st.items)
	res := ScanResult{
		Items:            items,
		PermissionDenied: st.permissionErr || disc.PermissionDenied,
		Error:            st.firstErr,
	}
	if res.PermissionDenied && len(items) == 0 && accessibleRoots == 0 {
		res.Fatal = true
	} else if len(items) == 0 && failedRoots > 0 && accessibleRoots == 0 {
		res.Fatal = true
		if res.Error == "" {
			res.Error = "unable to read WeChat data directories"
		}
	}
	if accessibleRoots > 0 && (st.permissionErr || st.otherErr || failedRoots > 0) {
		res.Partial = true
	}
	if len(items) > 0 && (st.permissionErr || (disc.PermissionDenied && len(disc.Roots) > 0)) {
		res.Partial = true
	}
	return res
}

type scanStats struct {
	opts           Options
	dec            *wechatDecryptor
	accountID      string
	items          []Item
	permissionErr  bool
	otherErr       bool
	errorCount     int
	firstErr       string
	rootUnreadable bool
}

func (s *scanStats) recordErr(err error) {
	if err == nil {
		return
	}
	s.errorCount++
	if s.firstErr == "" {
		s.firstErr = err.Error()
	}
	if IsPermissionError(err) {
		s.permissionErr = true
	} else {
		s.otherErr = true
	}
}

// IsPermissionError reports whether err represents an OS permission denial.
func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if os.IsPermission(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "access is denied")
}

func dedupeAndSort(items []Item) []Item {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(items))
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if it.Path == "" {
			continue
		}
		key := filepath.Clean(it.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		it.Path = key
		if it.Name == "" {
			it.Name = filepath.Base(key)
		}
		if it.Ext == "" {
			it.Ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(it.Name)), ".")
		}
		it.AppID = AppWeChat
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ModTime.Equal(out[j].ModTime) {
			return out[i].ModTime.After(out[j].ModTime)
		}
		ni, nj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].Path < out[j].Path
	})
	return out
}
