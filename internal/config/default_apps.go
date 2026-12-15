package config

import (
	"net/url"
	"path/filepath"
	"strings"
)

// Git project quick-open editor options.
const (
	GitQuickOpenVSCode = "vscode"
	GitQuickOpenZed    = "zed"
	GitQuickOpenOff    = "off"
)

// NormalizeGitQuickOpenApp returns a valid Git quick-open setting, defaulting to GitQuickOpenVSCode.
func NormalizeGitQuickOpenApp(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case GitQuickOpenZed:
		return GitQuickOpenZed
	case GitQuickOpenOff:
		return GitQuickOpenOff
	case GitQuickOpenVSCode, "":
		return GitQuickOpenVSCode
	default:
		return GitQuickOpenVSCode
	}
}

// Configurable default application file categories.
const (
	DefaultAppCategoryImage = "image"
	DefaultAppCategoryWord  = "word"
	DefaultAppCategoryPPT   = "ppt"
	DefaultAppCategoryExcel = "excel"
	DefaultAppCategoryCode  = "code"
	DefaultAppCategoryAudio = "audio"
	DefaultAppCategoryVideo    = "video"
	DefaultAppCategoryWeb      = "web"
	DefaultAppCategoryTerminal = "terminal"
)

// DefaultAppCategories returns the ordered list of configurable default-app categories.
func DefaultAppCategories() []string {
	return []string{
		DefaultAppCategoryImage,
		DefaultAppCategoryWord,
		DefaultAppCategoryPPT,
		DefaultAppCategoryExcel,
		DefaultAppCategoryCode,
		DefaultAppCategoryAudio,
		DefaultAppCategoryVideo,
		DefaultAppCategoryWeb,
		DefaultAppCategoryTerminal,
	}
}

// IsValidDefaultAppCategory reports whether cat is one of the supported default-app categories.
func IsValidDefaultAppCategory(cat string) bool {
	switch cat {
	case DefaultAppCategoryImage,
		DefaultAppCategoryWord,
		DefaultAppCategoryPPT,
		DefaultAppCategoryExcel,
		DefaultAppCategoryCode,
		DefaultAppCategoryAudio,
		DefaultAppCategoryVideo,
		DefaultAppCategoryWeb,
		DefaultAppCategoryTerminal:
		return true
	default:
		return false
	}
}

// DefaultAppConfig identifies an application chosen to open a file category or web URLs.
type DefaultAppConfig struct {
	Name string `toml:"name,omitempty"`
	ID   string `toml:"id,omitempty"`
	Path string `toml:"path,omitempty"`
}

// IsConfigured reports whether an explicit application is configured (not system default).
func (d DefaultAppConfig) IsConfigured() bool {
	return strings.TrimSpace(d.Path) != "" || strings.TrimSpace(d.ID) != ""
}

// DisplayName returns a human-friendly application name.
func (d DefaultAppConfig) DisplayName() string {
	if name := strings.TrimSpace(d.Name); name != "" {
		return name
	}
	if p := strings.TrimSpace(d.Path); p != "" {
		base := filepath.Base(p)
		for _, suffix := range []string{".app", ".desktop", ".exe"} {
			if len(base) > len(suffix) && strings.EqualFold(base[len(base)-len(suffix):], suffix) {
				return base[:len(base)-len(suffix)]
			}
		}
		if base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return strings.TrimSpace(d.ID)
}

// NormalizeDefaultApps trims entries and drops unknown categories or empty selections.
func NormalizeDefaultApps(raw map[string]DefaultAppConfig) map[string]DefaultAppConfig {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]DefaultAppConfig, len(raw))
	for k, v := range raw {
		cat := strings.ToLower(strings.TrimSpace(k))
		if !IsValidDefaultAppCategory(cat) {
			continue
		}
		cleaned := DefaultAppConfig{
			Name: strings.TrimSpace(v.Name),
			ID:   strings.TrimSpace(v.ID),
			Path: strings.TrimSpace(v.Path),
		}
		if !cleaned.IsConfigured() {
			continue
		}
		out[cat] = cleaned
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var defaultAppExtMap = map[string]string{
	// Image
	".jpg":  DefaultAppCategoryImage,
	".jpeg": DefaultAppCategoryImage,
	".png":  DefaultAppCategoryImage,
	".gif":  DefaultAppCategoryImage,
	".webp": DefaultAppCategoryImage,
	".bmp":  DefaultAppCategoryImage,
	".tif":  DefaultAppCategoryImage,
	".tiff": DefaultAppCategoryImage,
	".heic": DefaultAppCategoryImage,
	".heif": DefaultAppCategoryImage,
	".avif": DefaultAppCategoryImage,
	".svg":  DefaultAppCategoryImage,
	".ico":  DefaultAppCategoryImage,
	".cr2":  DefaultAppCategoryImage,
	".nef":  DefaultAppCategoryImage,
	".arw":  DefaultAppCategoryImage,
	".dng":  DefaultAppCategoryImage,
	".orf":  DefaultAppCategoryImage,
	".rw2":  DefaultAppCategoryImage,
	".raf":  DefaultAppCategoryImage,
	".pef":  DefaultAppCategoryImage,
	".srw":  DefaultAppCategoryImage,
	".raw":  DefaultAppCategoryImage,

	// Word documents
	".doc":   DefaultAppCategoryWord,
	".docx":  DefaultAppCategoryWord,
	".rtf":   DefaultAppCategoryWord,
	".odt":   DefaultAppCategoryWord,
	".pages": DefaultAppCategoryWord,
	".wps":   DefaultAppCategoryWord,
	".dotx":  DefaultAppCategoryWord,

	// PPT presentations
	".ppt":  DefaultAppCategoryPPT,
	".pptx": DefaultAppCategoryPPT,
	".odp":  DefaultAppCategoryPPT,
	".key":  DefaultAppCategoryPPT,
	".ppsx": DefaultAppCategoryPPT,

	// Excel spreadsheets
	".xls":     DefaultAppCategoryExcel,
	".xlsx":    DefaultAppCategoryExcel,
	".xlsm":    DefaultAppCategoryExcel,
	".xlsb":    DefaultAppCategoryExcel,
	".csv":     DefaultAppCategoryExcel,
	".tsv":     DefaultAppCategoryExcel,
	".ods":     DefaultAppCategoryExcel,
	".numbers": DefaultAppCategoryExcel,

	// Code & config / plain text files
	".go":            DefaultAppCategoryCode,
	".rs":            DefaultAppCategoryCode,
	".ts":            DefaultAppCategoryCode,
	".tsx":           DefaultAppCategoryCode,
	".mts":           DefaultAppCategoryCode,
	".cts":           DefaultAppCategoryCode,
	".js":            DefaultAppCategoryCode,
	".jsx":           DefaultAppCategoryCode,
	".mjs":           DefaultAppCategoryCode,
	".cjs":           DefaultAppCategoryCode,
	".py":            DefaultAppCategoryCode,
	".pyw":           DefaultAppCategoryCode,
	".pyi":           DefaultAppCategoryCode,
	".sh":            DefaultAppCategoryCode,
	".bash":          DefaultAppCategoryCode,
	".zsh":           DefaultAppCategoryCode,
	".fish":          DefaultAppCategoryCode,
	".ps1":           DefaultAppCategoryCode,
	".bat":           DefaultAppCategoryCode,
	".cmd":           DefaultAppCategoryCode,
	".c":             DefaultAppCategoryCode,
	".h":             DefaultAppCategoryCode,
	".cpp":           DefaultAppCategoryCode,
	".cxx":           DefaultAppCategoryCode,
	".cc":            DefaultAppCategoryCode,
	".hpp":           DefaultAppCategoryCode,
	".hxx":           DefaultAppCategoryCode,
	".cs":            DefaultAppCategoryCode,
	".java":          DefaultAppCategoryCode,
	".kt":            DefaultAppCategoryCode,
	".kts":           DefaultAppCategoryCode,
	".swift":         DefaultAppCategoryCode,
	".rb":            DefaultAppCategoryCode,
	".php":           DefaultAppCategoryCode,
	".css":           DefaultAppCategoryCode,
	".scss":          DefaultAppCategoryCode,
	".sass":          DefaultAppCategoryCode,
	".less":          DefaultAppCategoryCode,
	".sql":           DefaultAppCategoryCode,
	".vue":           DefaultAppCategoryCode,
	".svelte":        DefaultAppCategoryCode,
	".astro":         DefaultAppCategoryCode,
	".lua":           DefaultAppCategoryCode,
	".r":             DefaultAppCategoryCode,
	".scala":         DefaultAppCategoryCode,
	".dart":          DefaultAppCategoryCode,
	".ex":            DefaultAppCategoryCode,
	".exs":           DefaultAppCategoryCode,
	".erl":           DefaultAppCategoryCode,
	".hrl":           DefaultAppCategoryCode,
	".hs":            DefaultAppCategoryCode,
	".ml":            DefaultAppCategoryCode,
	".mli":           DefaultAppCategoryCode,
	".zig":           DefaultAppCategoryCode,
	".nim":           DefaultAppCategoryCode,
	".clj":           DefaultAppCategoryCode,
	".cljs":          DefaultAppCategoryCode,
	".groovy":        DefaultAppCategoryCode,
	".gradle":        DefaultAppCategoryCode,
	".pl":            DefaultAppCategoryCode,
	".pm":            DefaultAppCategoryCode,
	".proto":         DefaultAppCategoryCode,
	".graphql":       DefaultAppCategoryCode,
	".gql":           DefaultAppCategoryCode,
	".tf":            DefaultAppCategoryCode,
	".tfvars":        DefaultAppCategoryCode,
	".hcl":           DefaultAppCategoryCode,
	".dockerfile":    DefaultAppCategoryCode,
	".json":          DefaultAppCategoryCode,
	".jsonc":         DefaultAppCategoryCode,
	".json5":         DefaultAppCategoryCode,
	".yaml":          DefaultAppCategoryCode,
	".yml":           DefaultAppCategoryCode,
	".toml":          DefaultAppCategoryCode,
	".ini":           DefaultAppCategoryCode,
	".cfg":           DefaultAppCategoryCode,
	".conf":          DefaultAppCategoryCode,
	".env":           DefaultAppCategoryCode,
	".xml":           DefaultAppCategoryCode,
	".plist":         DefaultAppCategoryCode,
	".md":            DefaultAppCategoryCode,
	".markdown":      DefaultAppCategoryCode,
	".mdx":           DefaultAppCategoryCode,
	".txt":           DefaultAppCategoryCode,
	".log":           DefaultAppCategoryCode,
	".rst":           DefaultAppCategoryCode,
	".tex":           DefaultAppCategoryCode,
	".gitignore":     DefaultAppCategoryCode,
	".gitattributes": DefaultAppCategoryCode,
	".editorconfig":  DefaultAppCategoryCode,
	".mod":           DefaultAppCategoryCode,
	".sum":           DefaultAppCategoryCode,
	".lock":          DefaultAppCategoryCode,

	// Audio
	".mp3":  DefaultAppCategoryAudio,
	".wav":  DefaultAppCategoryAudio,
	".flac": DefaultAppCategoryAudio,
	".aac":  DefaultAppCategoryAudio,
	".m4a":  DefaultAppCategoryAudio,
	".ogg":  DefaultAppCategoryAudio,
	".opus": DefaultAppCategoryAudio,
	".aiff": DefaultAppCategoryAudio,
	".aif":  DefaultAppCategoryAudio,
	".wma":  DefaultAppCategoryAudio,
	".alac": DefaultAppCategoryAudio,

	// Video
	".mp4":  DefaultAppCategoryVideo,
	".mov":  DefaultAppCategoryVideo,
	".mkv":  DefaultAppCategoryVideo,
	".avi":  DefaultAppCategoryVideo,
	".webm": DefaultAppCategoryVideo,
	".m4v":  DefaultAppCategoryVideo,
	".mpeg": DefaultAppCategoryVideo,
	".mpg":  DefaultAppCategoryVideo,
	".wmv":  DefaultAppCategoryVideo,
	".flv":  DefaultAppCategoryVideo,

	// Web
	".html":   DefaultAppCategoryWeb,
	".htm":    DefaultAppCategoryWeb,
	".xhtml":  DefaultAppCategoryWeb,
	".mhtml":  DefaultAppCategoryWeb,
	".url":    DefaultAppCategoryWeb,
	".webloc": DefaultAppCategoryWeb,
}

var defaultAppCodeFilenames = map[string]bool{
	"dockerfile":  true,
	"makefile":    true,
	"gnumakefile": true,
	"justfile":    true,
	"vagrantfile": true,
	"jenkinsfile": true,
	"rakefile":    true,
	"gemfile":     true,
	"podfile":     true,
}

// DefaultAppCategoryForPath returns the configured default-app category for a file path or filename,
// or "" if the file does not belong to any configurable category (e.g. .pdf).
func DefaultAppCategoryForPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(base))
	if ext != "" {
		if cat, ok := defaultAppExtMap[ext]; ok {
			return cat
		}
	}
	if defaultAppCodeFilenames[strings.ToLower(base)] {
		return DefaultAppCategoryCode
	}
	return ""
}

// DefaultAppCategoryForURL returns DefaultAppCategoryWeb for http/https URLs, or "".
func DefaultAppCategoryForURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return DefaultAppCategoryWeb
	default:
		return ""
	}
}
