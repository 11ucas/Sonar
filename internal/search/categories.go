package search

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
)

// HitCategory classifies a search hit for structured Quick Jump display.
type HitCategory string

const (
	CategoryOther HitCategory = "other"
	CategoryMedia HitCategory = "media"
	CategoryApp   HitCategory = "app"
)

// MediaKind distinguishes image and video hits within CategoryMedia.
type MediaKind string

const (
	MediaNone  MediaKind = ""
	MediaImage MediaKind = "image"
	MediaVideo MediaKind = "video"
)

const (
	DefaultMediaLimit = 16
	DefaultAppLimit   = 16
	DefaultOtherLimit = 24
)

// IsImageExt reports whether ext is a recognized image file extension.
func IsImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".avif", ".ico":
		return true
	}
	return false
}

// IsVideoExt reports whether ext is a recognized video file extension.
func IsVideoExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".mpeg", ".mpg", ".wmv":
		return true
	}
	return false
}

// IsMediaExt reports whether ext is a recognized image or video extension.
func IsMediaExt(ext string) bool {
	return IsImageExt(ext) || IsVideoExt(ext)
}

// ClassifyMediaKind reports whether a non-directory name is an image or video.
func ClassifyMediaKind(name string, isDir bool) MediaKind {
	if isDir {
		return MediaNone
	}
	ext := strings.ToLower(filepath.Ext(name))
	if IsImageExt(ext) {
		return MediaImage
	}
	if IsVideoExt(ext) {
		return MediaVideo
	}
	return MediaNone
}

// IsAppName reports whether a file/bundle entry is a desktop application for platform.
// If platform is empty, runtime.GOOS is used.
func IsAppName(name string, isDir bool, platform string) bool {
	if platform == "" {
		platform = runtime.GOOS
	}
	trimmed := strings.TrimRight(name, "/\\")
	ext := strings.ToLower(filepath.Ext(trimmed))
	if len(trimmed) <= len(ext) || ext == "" {
		return false
	}
	switch platform {
	case "darwin":
		return ext == ".app"
	case "windows":
		if isDir {
			return false
		}
		return ext == ".exe" || ext == ".lnk" || ext == ".msi" || ext == ".appref-ms"
	case "linux":
		return !isDir && ext == ".desktop"
	default:
		return ext == ".app" || (!isDir && (ext == ".desktop" || ext == ".exe" || ext == ".lnk"))
	}
}

// ClassifyHit determines the structured Quick Jump category and media kind of hit.
func ClassifyHit(hit Hit, platform string) (HitCategory, MediaKind) {
	if hit.Category == CategoryApp {
		return CategoryApp, MediaNone
	}
	name := hit.Name
	if name == "" {
		name = filepath.Base(hit.Path)
	}
	if hit.HostID == provider.LocalHostID && IsAppName(name, hit.IsDir, platform) {
		return CategoryApp, MediaNone
	}
	if mk := ClassifyMediaKind(name, hit.IsDir); mk != MediaNone {
		return CategoryMedia, mk
	}
	return CategoryOther, MediaNone
}

func hitDedupKey(host provider.HostID, p string) string {
	return string(host) + "\x00" + pathKey(p)
}

// PartitionCategorized merges dedicated media, app, and general hits into three
// deduplicated buckets with independent quotas.
func PartitionCategorized(mediaIn, appIn, generalIn []Hit, platform string, mediaLimit, appLimit, otherLimit int) (media, apps, others []Hit) {
	if mediaLimit <= 0 {
		mediaLimit = DefaultMediaLimit
	}
	if appLimit <= 0 {
		appLimit = DefaultAppLimit
	}
	if otherLimit <= 0 {
		otherLimit = DefaultOtherLimit
	}

	seen := make(map[string]struct{}, len(mediaIn)+len(appIn)+len(generalIn))
	addApp := func(h Hit) {
		if len(apps) >= appLimit {
			return
		}
		key := hitDedupKey(h.HostID, h.Path)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		h.Category = CategoryApp
		h.MediaKind = MediaNone
		apps = append(apps, h)
	}
	addMedia := func(h Hit, mk MediaKind) {
		if len(media) >= mediaLimit {
			return
		}
		key := hitDedupKey(h.HostID, h.Path)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		h.Category = CategoryMedia
		h.MediaKind = mk
		media = append(media, h)
	}
	addOther := func(h Hit) {
		if len(others) >= otherLimit {
			return
		}
		key := hitDedupKey(h.HostID, h.Path)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		h.Category = CategoryOther
		h.MediaKind = MediaNone
		others = append(others, h)
	}

	// 1. Dedicated app hits first (highest priority for app dedup).
	for _, h := range appIn {
		addApp(h)
	}
	// 2. General hits that are actually apps, media, or others (preserving score order).
	// Also weave dedicated media hits into a combined sorted media slice.
	var mediaCandidates []Hit
	mediaCandidates = append(mediaCandidates, mediaIn...)
	var generalOthers []Hit
	for _, h := range generalIn {
		cat, mk := ClassifyHit(h, platform)
		switch cat {
		case CategoryApp:
			addApp(h)
		case CategoryMedia:
			h.Category = CategoryMedia
			h.MediaKind = mk
			mediaCandidates = append(mediaCandidates, h)
		default:
			generalOthers = append(generalOthers, h)
		}
	}

	mediaCandidates = topHits(mediaCandidates, len(mediaCandidates))
	for _, h := range mediaCandidates {
		mk := h.MediaKind
		if mk == MediaNone {
			name := h.Name
			if name == "" {
				name = filepath.Base(h.Path)
			}
			mk = ClassifyMediaKind(name, h.IsDir)
		}
		if mk != MediaNone {
			addMedia(h, mk)
		}
	}
	for _, h := range generalOthers {
		addOther(h)
	}
	return media, apps, others
}
