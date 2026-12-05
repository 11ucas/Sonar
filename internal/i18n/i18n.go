package i18n

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	LangEN = "en"
	LangZH = "zh-CN"
)

// Bundle resolves localized UI strings for a single active language.
type Bundle struct {
	lang string
}

// New creates a Bundle for the requested language ("en", "zh-CN", or "auto").
func New(lang string) *Bundle {
	return &Bundle{lang: Normalize(lang)}
}

// Normalize canonicalizes a language code into LangEN or LangZH.
// Empty or "auto" falls back to OS locale detection.
func Normalize(lang string) string {
	s := strings.ToLower(strings.TrimSpace(lang))
	if s == "" || s == "auto" {
		return DetectSystem()
	}
	if strings.HasPrefix(s, "zh") || s == "cn" || strings.Contains(s, "chinese") {
		return LangZH
	}
	return LangEN
}

var (
	darwinLocaleOnce sync.Once
	darwinLocaleVal  string
)

func detectDarwinAppleLanguages() string {
	darwinLocaleOnce.Do(func() {
		darwinLocaleVal = LangEN
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				s := strings.Trim(strings.TrimSpace(line), `",()`)
				if s == "" {
					continue
				}
				ls := strings.ToLower(s)
				if strings.HasPrefix(ls, "zh") {
					darwinLocaleVal = LangZH
					return
				}
				darwinLocaleVal = LangEN
				return
			}
		}
	})
	return darwinLocaleVal
}

// DetectSystem inspects standard POSIX/macOS locale environment variables
// (and macOS AppleLanguages when launched as a GUI app), falling back to English.
func DetectSystem() string {
	for _, env := range []string{"SONAR_LANG", "LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			lv := strings.ToLower(v)
			if strings.HasPrefix(lv, "zh") {
				return LangZH
			}
			if lv != "c" && lv != "posix" {
				return LangEN
			}
		}
	}
	if runtime.GOOS == "darwin" {
		return detectDarwinAppleLanguages()
	}
	return LangEN
}

func (b *Bundle) Lang() string {
	if b == nil || b.lang == "" {
		return LangEN
	}
	return b.lang
}

func (b *Bundle) IsZH() bool {
	return b.Lang() == LangZH
}

// ToggleLang returns the opposite supported language code.
func (b *Bundle) ToggleLang() string {
	if b.IsZH() {
		return LangEN
	}
	return LangZH
}

// T looks up a translation key, falling back to English and finally the key itself.
func (b *Bundle) T(key string) string {
	if b.IsZH() {
		if v, ok := zhMessages[key]; ok {
			return v
		}
	}
	if v, ok := enMessages[key]; ok {
		return v
	}
	return key
}

// Tf formats a localized template string with fmt.Sprintf.
func (b *Bundle) Tf(key string, args ...any) string {
	return fmt.Sprintf(b.T(key), args...)
}

// CategoryName returns the localized name for built-in AI categories, or fallback for custom ones.
func (b *Bundle) CategoryName(id, fallback string) string {
	key := "cat." + id
	if b.IsZH() {
		if v, ok := zhMessages[key]; ok {
			return v
		}
	} else {
		if v, ok := enMessages[key]; ok {
			return v
		}
	}
	if fallback != "" {
		return fallback
	}
	return id
}

// FavoriteLabelForKindOnPlatform localizes built-in favorite kinds using OS-specific terminology
// (e.g. macOS "文稿" vs Windows/Linux "文档"), returning fallback verbatim for custom folders.
func (b *Bundle) FavoriteLabelForKindOnPlatform(kind, fallback, goos string) string {
	switch strings.ToLower(kind) {
	case "home":
		return b.T("fav.home")
	case "desktop":
		return b.T("fav.desktop")
	case "downloads":
		return b.T("fav.downloads")
	case "documents":
		if goos == "darwin" {
			return b.T("fav.documents_darwin")
		}
		return b.T("fav.documents")
	case "pictures":
		return b.T("fav.pictures")
	case "applications":
		return b.T("fav.applications")
	case "projects":
		return b.T("fav.projects")
	default:
		if fallback != "" {
			return fallback
		}
		return kind
	}
}

// FavoriteLabel localizes standard OS favorite folder labels while keeping custom names intact.
func (b *Bundle) FavoriteLabel(label string) string {
	return b.FavoriteLabelForKindOnPlatform(strings.ToLower(label), label, runtime.GOOS)
}

func isMissingTimestamp(t time.Time) bool {
	return t.IsZero() || t.Equal(time.Unix(0, 0))
}

// AbsTime formats a timestamp with the given layout, or "--" when it is missing.
func (b *Bundle) AbsTime(t time.Time, layout string) string {
	if isMissingTimestamp(t) {
		return "--"
	}
	return t.Format(layout)
}

// RelTime formats a timestamp as a concise localized relative time string.
func (b *Bundle) RelTime(t time.Time) string {
	if isMissingTimestamp(t) {
		return "--"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return b.T("time.just_now")
	case d < time.Hour:
		return b.Tf("time.mins_ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return b.Tf("time.hours_ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return b.Tf("time.days_ago", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}

var enMessages = map[string]string{
	"s3.r2_advanced":           "Advanced settings",
	"s3.r2_api_token_hint":     "Your API Token is not needed here.",
	"s3.r2_temporary":          "Use temporary S3 credentials",
	"s3.r2_session_token_hint": "Token issued with the temporary keys",
	"s3.r2_token_required":     "Enter the Session Token issued with your temporary keys.",

	"s3.r2_endpoint":       "Enter the HTTPS account endpoint ending in .r2.cloudflarestorage.com.",
	"s3.upload_new":        "Upload as new object",
	"s3.custom":            "Custom",
	"s3.bucket":            "Bucket",
	"s3.prefix":            "Starting prefix",
	"s3.region":            "Region",
	"s3.path_style":        "Path style",
	"s3.read_only":         "Read only",
	"s3.conditional":       "Conditional writes",
	"s3.manual":            "Access keys",
	"s3.session_only":      "Credential store unavailable. This S3 connection lasts for this session.",
	"s3.canceled":          "Transfer canceled",
	"s3.canceling":         "Canceling…",
	"s3.more":              "Load more",
	"s3.refresh":           "Refresh",
	"s3.upload":            "Upload files",
	"s3.download":          "Download",
	"s3.write_unavailable": "This connection does not support that write operation.",
	"s3.confirm_replace":   "Replace %s?",
	"s3.replace":           "Replace",
	"s3.uploaded":          "Uploaded %d files",
	"s3.uploaded_path":     "Uploaded %s",
	"s3.downloaded":        "Downloaded %s",
	"s3.delete":            "Delete",
	"s3.confirm_delete":    "Delete %d items from %s? Sonar cannot undo this operation.",
	"s3.delete_partial":    "%d deleted, %d failed.",
	"s3.retry_failed":      "Retry failed",
	"s3.deleted":           "Deleted %d items",
	"s3.busy":              "Another S3 operation is running.",

	"s3.searching_directory": "Searching this directory…",
	"s3.search_incomplete":   "Search incomplete",
	"s3.search_retry":        "Retry directory search",

	// Built-in categories & favorites
	"cat.work_docs":        "Work Docs",
	"cat.finance":          "Invoices",
	"cat.code":             "Code Projects",
	"cat.media":            "Media & Images",
	"cat.archives":         "Archives",
	"fav.home":             "Home",
	"fav.desktop":          "Desktop",
	"fav.downloads":        "Downloads",
	"fav.documents":        "Documents",
	"fav.documents_darwin": "Documents",
	"fav.pictures":         "Pictures",
	"fav.applications":     "Applications",
	"fav.projects":         "Projects",

	// Relative time
	"time.just_now":  "just now",
	"time.mins_ago":  "%dm ago",
	"time.hours_ago": "%dh ago",
	"time.days_ago":  "%dd ago",

	// Window chrome controls
	"window.minimize": "Minimize",
	"window.maximize": "Maximize",
	"window.restore":  "Restore",
	"window.close":    "Close",

	// Device selector (top-left)
	"device.this_machine":          "This Machine",
	"device.local_badge":           "Local",
	"device.daemon_badge":          "Daemon",
	"device.ssh_badge":             "SSH",
	"device.selector_tip":          "Switch device",
	"device.add_device":            "Add Device...",
	"device.sync_snapshot":         "Sync Offline Snapshot",
	"device.remove_host":           "Remove Device",
	"device.remove_confirm":        "Remove %s?",
	"device.remove_confirm_detail": "This deletes the host's offline snapshot and saved credentials. This action cannot be undone.",
	"device.remove_action":         "Remove Device",
	"device.opened_new_window":     "Opened %s in a new window",

	// Sidebar
	"sidebar.favorites":       "Favorites",
	"sidebar.favorites_empty": "No favorites",
	"sidebar.favorites_reset": "Reset Defaults",
	"sidebar.icloud":          "iCloud",
	"sidebar.icloud_drive":    "iCloud Drive",
	"sidebar.tags":            "Tags",
	"sidebar.ai_categories":   "AI Categories",
	"sidebar.devices":         "Devices",
	"sidebar.toggle_hide":     "Toggle sidebar (⌘B)",
	"sidebar.toggle_show":     "Show sidebar (⌘B)",
	"sidebar.quick_jump":      "Quick Jump (⌘K)",
	"sidebar.settings":        "Settings",
	"sidebar.settings_tip":    "Settings (⌘,)",
	"sidebar.new_version":     "New",
	"sidebar.new_version_tip": "New version available — click to update",
	"sidebar.ai_settings":     "AI Settings",
	"sidebar.add_host":        "Add Remote Host (Daemon / SSH)",
	"sidebar.browse_home":     "Browse Home",
	"sidebar.sync_snapshot":   "Sync Offline Snapshot",
	"sidebar.remove_host":     "Remove Host",

	// Top workspace toolbar
	"toolbar.new_tab":        "New Tab (⌘T)",
	"toolbar.list_view":      "List view (⌘1)",
	"toolbar.grid_view":      "Grid view (⌘2)",
	"toolbar.tree_view":      "Tree view (⌘3)",
	"toolbar.vim":            "Vim",
	"toolbar.theme_light":    "Light",
	"toolbar.theme_dark":     "Dark",
	"toolbar.lang_pill":      "中文",
	"toolbar.lang_tip":       "Switch language to 简体中文",
	"toolbar.toggle_preview": "Toggle Preview (Space)",

	// File pane & breadcrumbs
	"pane.back":                      "Back (⌘[)",
	"pane.forward":                   "Forward (⌘])",
	"pane.path_placeholder":          "Enter path (e.g. ~/Documents or /etc)...",
	"pane.go_path":                   "Go to path (Enter)",
	"pane.ai_category":               "AI Category",
	"pane.open_path":                 "Open %s",
	"pane.click_edit_path":           "Click to type path (⌘L)",
	"pane.click_edit_strip":          "Click to edit path (⌘L)",
	"pane.organize_ai":               "Organize Folder with AI",
	"pane.new_folder_tip":            "New Folder (⌘⇧N)",
	"pane.open_terminal_dir":         "Open folder in Terminal",
	"pane.filter_placeholder":        "Filter folder, or press ⌘K for fuzzy jump (/ # ? @)...",
	"pane.error_prefix":              "Error: %s",
	"pane.empty":                     "Empty directory or no matching files",
	"pane.loading":                   "Loading...",
	"pane.col_name":                  "Name",
	"pane.col_tag":                   "Tag",
	"native_tags.edit_hint":          "Edit Finder tags…",
	"native_tags.none":               "No Finder tags",
	"native_tags.unavailable":        "Finder tags unavailable for this item",
	"native_tags.picker_title":       "Finder Tags · %d items",
	"native_tags.picker_subtitle":    "Check to add, uncheck to remove. Other tags stay unchanged.",
	"native_tags.search_placeholder": "Search tags on this host",
	"native_tags.no_existing":        "No matching tags",
	"native_tags.new_tag":            "NEW TAG",
	"native_tags.new_placeholder":    "Tag name",
	"native_tags.color":              "Finder color %d",
	"native_tags.add":                "Add",
	"native_tags.selected":           "%d selected",
	"native_tags.apply":              "Apply",
	"native_tags.applying":           "Applying…",
	"native_tags.applied":            "Applied Finder tags to %d item(s)",
	"native_tags.apply_failed":       "Finder tag update failed: %s",
	"native_tags.index_failed":       "Tags were written, but the index refresh failed: %s",
	"native_tags.same_host_only":     "Finder tags can only be dragged within the same Mac host",
	"native_tags.name_empty":         "Enter a tag name",
	"pane.col_size":                  "Size",
	"pane.col_modified":              "Modified",
	"pane.col_added":                 "Date Added",

	"pane.find_directory":         "Search this directory",
	"pane.find_directory_tip":     "Search this directory (%s)",
	"pane.close_directory_search": "Close directory search (Esc)",
	"pane.no_directory_matches":   "No matches in this directory",

	"tree.loading":    "Loading...",
	"tree.load_error": "Failed to load: %s",

	// Preview pane & native image inspector
	"preview.title":                 "Preview",
	"preview.tab_preview":           "Preview",
	"preview.tab_edit":              "Edit",
	"preview.tab_inspector":         "Inspector",
	"preview.tab_zoom":              "Zoom",
	"preview.toggle_inspector":      "Toggle file details & permissions",
	"preview.more_actions":          "More actions",
	"preview.less_actions":          "Collapse actions",
	"preview.previous":              "Previous",
	"preview.next":                  "Next",
	"preview.find_placeholder":      "Find in preview...",
	"preview.find_prev":             "Previous match",
	"preview.find_next":             "Next match",
	"preview.find_close":            "Close find",
	"preview.incompatible_title":    "Preview plugin needs an update",
	"preview.incompatible_desc":     "%s cannot preview this file because its plugin does not support the preview toolbar protocol. Update the plugin to protocol v%d.",
	"preview.incompatible_protocol": "Required plugin toolbar protocol: v%d",
	"preview.extract_pick_title":    "Choose destination folder for %s",
	"note.extracted":                "Extracted %d files to %s",
	"preview.open_default_app":      "Open in default app",
	"preview.open_terminal":         "Open in Terminal",
	"preview.no_selection":          "Select a file to preview",
	"preview.dir_items":             "%d items inside",
	"preview.dir_inspect_err":       "Unable to inspect directory",
	"preview.locked":                "Locked",
	"preview.split_right_tip":       "Split Preview Right (⌘\\)",
	"preview.split_down_tip":        "Split Preview Down (⌘⇧\\)",
	"preview.close_tab":             "Close preview tab (⌘⇧W)",
	"preview.menu_pin":              "Pin Tab",
	"preview.menu_unpin":            "Unpin Tab",
	"preview.menu_split_right":      "Split Right",
	"preview.menu_split_down":       "Split Down",
	"preview.menu_close":            "Close",
	"preview.menu_close_others":     "Close Others",
	"preview.menu_close_right":      "Close to Right",
	"preview.menu_close_all":        "Close All",
	"preview.drop_split_left":       "Split Left",
	"preview.drop_split_right":      "Split Right",
	"preview.drop_split_top":        "Split Up",
	"preview.drop_split_bottom":     "Split Down",
	"preview.drop_new_tab":          "Open as New Tab",
	"preview.drop_move_tab":         "Move Tab Here",
	"preview.empty_title":           "No open preview tabs",
	"preview.empty_hint":            "Click a file or drag files here to preview or split",
	"inspector.zoom_tip":            "Click to open interactive Zoom / Pan view",
	"inspector.loading":             "Loading preview...",
	"inspector.general":             "General",
	"inspector.native_tags":         "Finder Tags",
	"inspector.path":                "Path",
	"inspector.dimensions":          "Dimensions",
	"inspector.size":                "Size",
	"inspector.size_bytes":          "%s (%s bytes)",
	"inspector.modified":            "Modified",
	"inspector.extension":           "Extension",
	"inspector.type":                "Type",
	"inspector.permissions":         "Permissions",
	"inspector.owner":               "Owner",
	"inspector.group":               "Group",
	"inspector.others":              "Others",
	"inspector.octal":               "Octal",
	"inspector.image_kind":          "Image",
	"inspector.image_kind_fmt":      "%s image",

	// Status bar
	"status.items":             "%d items",
	"status.items_loaded_of":   "Loaded %d / %d items",
	"status.items_loaded_more": "Loaded %d+ items",
	"status.selected":          "· %d selected (%s)",
	"status.index_ready":       "Index Ready · %d paths",
	"status.indexing":          "Indexing...",
	"status.vim_on":            "VIM: ON",
	"status.vim_off":           "VIM: OFF",
	"status.clip_copied":       "Copied",
	"status.clip_cut":          "Cut",
	"status.shortcuts_btn":     "Shortcuts",
	"status.shortcuts_tip":     "Keyboard Shortcuts (%s)",
	"status.quick_jump":        "⌘K Quick Jump",

	// Context menu
	"menu.open":                  "Open",
	"menu.show_package_contents": "Show Package Contents",
	"menu.expand_folder":         "Expand Folder",
	"menu.collapse_folder":       "Collapse Folder",
	"menu.enter_folder":          "Open as Root",
	"menu.collapse_all":          "Collapse All Folders",
	"menu.open_preview_tab":      "Open in New Preview Tab",
	"menu.reveal_in_folder":      "Show in Folder",
	"menu.split_preview_right":   "Split Preview Right",
	"menu.open_new_tab":          "Open in New Tab",
	"menu.open_terminal":         "Open in Terminal",
	"menu.add_favorite":          "Add to Favorites",
	"menu.remove_favorite":       "Remove from Favorites",
	"menu.move_up":               "Move Up",
	"menu.move_down":             "Move Down",
	"menu.reset_favorites":       "Reset Default Favorites",
	"menu.copy":                  "Copy",
	"menu.finder_tags":           "Finder Tags…",
	"menu.finder_tags_n":         "Edit Finder Tags for %d Items…",
	"menu.copy_n":                "Copy %d Items",
	"menu.cut":                   "Cut",
	"menu.cut_n":                 "Cut %d Items",
	"menu.paste":                 "Paste",
	"menu.move_to_tab":           "Move to Tab",
	"menu.move_to_tab_n":         "Move %d Items to Tab",
	"menu.copy_path":             "Copy Full Path",
	"menu.rename":                "Rename...",
	"menu.new_folder":            "New Folder...",
	"menu.new_file":              "New File...",
	"menu.ai_category":           "AI Category",
	"menu.ai_category_n":         "AI Category (%d Items)",
	"menu.reclassify_now":        "Re-classify Now",
	"menu.unlock_manual_lock":    "Unlock Manual Lock",
	"menu.organize_folder":       "Organize Folder...",
	"menu.trash":                 "Move to Trash",
	"menu.trash_n":               "Move %d Items to Trash",

	// Action dialogs
	"dialog.action":                 "Action",
	"dialog.enter_name":             "Enter name...",
	"dialog.confirm":                "Confirm",
	"dialog.cancel":                 "Cancel",
	"dialog.rename_title":           "Rename",
	"dialog.rename_placeholder":     "New name",
	"dialog.rename_confirm":         "Rename",
	"dialog.new_folder_title":       "New Folder",
	"dialog.new_folder_placeholder": "Folder name",
	"dialog.new_file_title":         "New File",
	"dialog.new_file_placeholder":   "File name (e.g. notes.md)",
	"dialog.create":                 "Create",
	"dialog.err_invalid_name":       "Please enter a valid name without path separators",
	"dialog.conflict_title":         "Name Conflict",
	"dialog.conflict_message":       "\"%s\" already exists in %s.",
	"dialog.conflict_folder_note":   "Overwriting moves the existing folder to Trash (⌘Z to undo).",
	"dialog.conflict_file_note":     "Overwriting moves the existing file to Trash (⌘Z to undo).",
	"dialog.conflict_remaining":     "%d of %d conflicts",
	"dialog.conflict_apply_all":     "Apply to all remaining conflicts",
	"dialog.conflict_overwrite":     "Overwrite",
	"dialog.conflict_rename":        "Keep Both (Rename)",
	"dialog.conflict_skip":          "Skip",

	// Quick Jump modal
	"quick.placeholder": "Fuzzy jump path (e.g. snr/int/pv)...",
	"quick.pill_dirs":   "/ Dirs",
	"quick.pill_ai":     "# AI",
	"quick.pill_text":   "? Content",
	"quick.pill_host":   "@ Host",
	"quick.header":      "BEST MATCHES · FRECENCY",
	"quick.hits":        "%d hits",
	"quick.empty":       "No matching paths in index",
	"quick.searching":   "Searching…",
	"quick.hint_nav":    "Select",
	"quick.hint_jump":   "Jump to Folder",
	"quick.hint_open":   "Open",
	"quick.hint_term":   "Terminal",
	"quick.hint_close":  "Close",

	// Organize Folder modal
	"organize.folder_default": "Folder",
	"organize.title":          "Organize %s",
	"organize.subtitle":       "%s · Non-destructive preview (⌘Z undoable)",
	"organize.all":            "All",
	"organize.empty":          "No top-level files need organizing in this folder.",
	"organize.col_original":   "ORIGINAL FILE",
	"organize.col_dest":       "PROPOSED DESTINATION",
	"organize.col_category":   "CATEGORY",
	"organize.selected_count": "%d of %d selected",
	"organize.move_files":     "Move %d Files",

	// Unified Settings modal
	"settings.title":                   "Settings",
	"settings.nav_title":               "Settings",
	"settings.close":                   "Close",
	"settings.cat_general":             "General",
	"settings.cat_appearance":          "Appearance",
	"settings.cat_devices":             "Devices",
	"settings.cat_shortcuts":           "Shortcuts",
	"settings.cat_ai":                  "AI",
	"settings.cat_about":               "About",
	"settings.general_desc":            "Language and window behavior.",
	"settings.appearance_desc":         "Customize color theme and visual appearance.",
	"settings.devices_desc":            "Manage local and remote hosts, credentials, and offline snapshots.",
	"settings.devices_manage_title":    "Managed Devices",
	"settings.devices_no_remote":       "No remote devices yet. Add one to browse across machines.",
	"settings.devices_session":         "This session",
	"settings.devices_credentials":     "Credentials needed",
	"settings.devices_offline":         "Offline",
	"settings.devices_edit":            "Edit device",
	"settings.shortcuts_desc":          "Rebind app commands and the global Quick Jump hotkey.",
	"settings.ai_desc":                 "Configure local or cloud models for smart file categorization.",
	"settings.about_desc":              "Version details and automatic software updates.",
	"settings.enabled":                 "Enabled",
	"settings.disabled":                "Disabled",
	"settings.paused":                  "Paused",
	"settings.language":                "Language",
	"settings.language_desc":           "Choose the display language for the interface.",
	"settings.lang_en":                 "English",
	"settings.lang_zh":                 "中文",
	"settings.device_switch":           "Device Switch",
	"settings.device_switch_auto":      "Smart (Default)",
	"settings.device_switch_current":   "Current Window",
	"settings.device_switch_new":       "New Window",
	"settings.device_switch_hint_auto": "Switches in current window if untouched at initial root; otherwise opens a new window.",
	"settings.device_switch_hint_cur":  "Always switch devices inside the current window.",
	"settings.device_switch_hint_new":  "Always open the selected device in a new window.",
	"settings.git_auto_tree":           "Git Repository Tree View",
	"settings.git_auto_tree_desc":      "Default to Tree Mode when opening a directory containing .git.",
	"settings.image_auto_grid":         "Image Folder Grid",
	"settings.image_auto_grid_desc":    "Open folders that are mostly images in Grid view.",
	"macos.fda.title":                  "Full Disk Access Required",
	"macos.fda.subtitle":               "One-time macOS permission",
	"macos.fda.body":                   "Sonar indexes your home folder for instant search. macOS protects Desktop, Documents, Downloads, and other locations, so without Full Disk Access every launch can trigger repeated folder permission prompts.",
	"macos.fda.steps":                  "Open System Settings → Privacy & Security → Full Disk Access, then add Sonar. Sonar will start indexing as soon as access is granted.",
	"macos.fda.later":                  "Later",
	"macos.fda.grant":                  "Open System Settings",
	"macos.fda.opening":                "Waiting for macOS…",
	"macos.fda.status_required":        "Required",
	"macos.fda.status_granted":         "Granted",
	"macos.fda.status_checking":        "Checking…",
	"macos.fda.settings_title":         "Full Disk Access",
	"macos.fda.settings_desc_required": "Automatic indexing is paused until Sonar can read protected folders.",
	"macos.fda.settings_desc_granted":  "Automatic indexing is active. macOS remembers this permission for this signed app identity.",
	"macos.fda.reindex_blocked":        "Grant Full Disk Access before rebuilding the index.",

	// iCloud Drive (macOS)
	"icloud.download_now":                "Download Now",
	"icloud.download_tip":                "Stored in iCloud — click to download",
	"icloud.downloading":                 "Downloading…",
	"icloud.downloading_status":          "Downloading from iCloud…",
	"icloud.menu_download":               "Download Now",
	"icloud.menu_evict":                  "Remove Download",
	"icloud.preview_title":               "This file is stored only in iCloud",
	"icloud.preview_desc":                "Download it to preview or open locally. Selecting it will not trigger an automatic download.",
	"icloud.delete_title":                "Delete from iCloud Drive?",
	"icloud.delete_body_one":             "\"%s\" will be moved to Trash and removed from all your iCloud devices.",
	"icloud.delete_body_many":            "%d selected items will be moved to Trash and removed from all your iCloud devices.",
	"icloud.delete_confirm":              "Move to Trash",
	"icloud.stub_guard_title":            "Download Required First",
	"icloud.stub_guard_rename":           "\"%s\" is an undownloaded legacy iCloud placeholder. Download it first before renaming to avoid breaking iCloud sync.",
	"icloud.stub_guard_copy":             "\"%s\" is an undownloaded legacy iCloud placeholder. Download it first before copying to avoid breaking iCloud sync.",
	"icloud.note_downloading":            "Downloading %s from iCloud…",
	"icloud.note_downloaded":             "Downloaded %s from iCloud",
	"icloud.note_download_failed":        "iCloud download failed for %s: %s",
	"icloud.note_evicted":                "Removed local download for %s",
	"icloud.note_evict_failed":           "Failed to remove download for %s: %s",
	"icloud.note_container_protected":    "Top-level iCloud app folders cannot be renamed, moved, or deleted",
	"icloud.note_permission_required":    "Grant macOS permission to access iCloud Drive",
	"icloud.note_download_before_action": "Download this iCloud file before renaming or copying",
	"settings.version":                   "Version",
	"settings.version_copy_tip":          "Click to copy version info",
	"settings.version_copied":            "Copied",
	"settings.theme":                     "Theme",
	"settings.theme_desc":                "Follow your system appearance or choose a fixed theme.",
	"settings.theme_system":              "System",
	"settings.theme_dark":                "Dark",
	"settings.theme_light":               "Light",
	"settings.ai_auto_cat":               "AI Auto-Categorization",
	"settings.ai_auto_cat_desc":          "Automatically classify indexed files in the background.",
	"settings.privacy_mode":              "Privacy Mode",
	"settings.privacy_mode_desc":         "Control whether file snippets may be sent to cloud endpoints.",
	"settings.local_only":                "Local Only",
	"settings.hybrid":                    "Hybrid (Local + Cloud)",
	"settings.api_endpoint":              "API Endpoint",
	"settings.api_endpoint_desc":         "OpenAI-compatible API base URL.",
	"settings.ollama_local":              "Ollama Local",
	"settings.openai_api":                "OpenAI API",
	"settings.model":                     "Model",
	"settings.model_desc":                "Model identifier used for classification.",
	"settings.never_upload":              "Never Upload",
	"settings.never_upload_desc":         "Comma-separated paths excluded from non-local endpoints.",
	"settings.queue_stats":               "Queue: %d done · %d pending · %d skipped · %d failed",
	"settings.scan_folder":               "Scan Current Folder",
	"settings.save":                      "Save Settings",
	"about.tagline":                      "Minimalist cross-platform smart file manager",
	"about.update_title":                 "Software Update",
	"about.update_idle_desc":             "Automatically checks official GitHub Releases.",
	"about.up_to_date":                   "You're running the latest version.",
	"about.checking":                     "Checking for updates…",
	"about.check_btn":                    "Check for Updates",
	"about.new_version_title":            "New version %s available",
	"about.new_version_desc":             "Verifies SHA256 and reloads automatically after update.",
	"about.update_btn":                   "Update",
	"about.downloading_title":            "Downloading %s…",
	"about.downloading_unknown":          "Downloading update package…",
	"about.installing_title":             "Installing update…",
	"about.installing_desc":              "Verifying SHA256 checksum and replacing app files.",
	"about.restarting_title":             "Update complete, reloading…",
	"about.restarting_desc":              "Sonar will restart into %s automatically.",
	"about.error_title":                  "Update failed",
	"about.retry_update":                 "Retry Update",
	"about.retry_check":                  "Retry",
	"about.local_signing_title":          "Updates disabled for local signing",
	"about.local_signing_desc":           "This build uses a local self-signed identity so macOS can retain privacy permissions. Update it manually with the same certificate.",

	// Add Remote Host modal
	"remote.title":              "Add Remote Host",
	"remote.edit_title":         "Edit Device",
	"remote.daemon":             "Sonar Daemon",
	"remote.ssh":                "SSH / SFTP",
	"remote.display_name":       "Display Name",
	"remote.display_name_ph":    "e.g. linux-nas or prod-box",
	"remote.endpoint":           "Endpoint",
	"remote.endpoint_ph":        "e.g. 192.168.1.20:9842 or tailscale-ip:9842",
	"remote.pairing_code":       "Pairing Code",
	"remote.pairing_code_ph":    "6-digit code from `sonar daemon --pair`",
	"remote.daemon_hint":        "Mutual TLS 1.3 with pinned Ed25519 certificate · Supports live @host federated search & offline snapshots.",
	"remote.daemon_edit_hint":   "The original pinned certificate identity is retained. Use delete and re-pair to connect a different daemon.",
	"remote.host_port":          "Host : Port",
	"remote.host_port_ph":       "e.g. 10.0.0.5:22",
	"remote.username":           "Username",
	"remote.username_ph":        "e.g. root or ubuntu",
	"remote.private_key":        "Private Key",
	"remote.private_key_ph":     "~/.ssh/id_ed25519 (optional if using password)",
	"remote.password":           "Password",
	"remote.password_ph":        "optional password auth",
	"remote.password_saved":     "Saved password — leave blank to keep it",
	"remote.clear_password":     "Clear saved password",
	"remote.keep_credentials":   "Saved credentials — leave blank to keep them",
	"remote.root_path":          "Root Path",
	"remote.root_path_ph":       "optional initial directory (defaults to home)",
	"remote.device_id":          "Device ID: %s",
	"remote.pair_connect":       "Pair & Connect",
	"remote.connect_ssh":        "Connect SSH",
	"remote.connect_s3":         "Connect S3",
	"remote.save_changes":       "Save Changes",
	"remote.saving":             "Saving...",
	"remote.connecting":         "Connecting...",
	"remote.err_endpoint":       "Endpoint / host address is required",
	"remote.err_pairing_code":   "6-digit pairing code from `sonar daemon --pair` is required",
	"remote.err_ssh_user":       "SSH username is required",
	"remote.err_s3_credentials": "Enter both the access key and secret key when replacing S3 credentials.",

	// Keyboard Shortcuts modal
	"shortcuts.title":                    "Keyboard Shortcuts",
	"shortcuts.filter_placeholder":       "Filter shortcuts...",
	"shortcuts.no_matches":               "No matching shortcuts",
	"shortcuts.group.nav":                "NAVIGATION & SEARCH",
	"shortcuts.group.ops":                "MULTI-SELECT, DRAG & FILE OPS",
	"shortcuts.group.file":               "FILE OPERATIONS",
	"shortcuts.group.views":              "VIEWS & WORKSPACE",
	"shortcuts.group.ai_vim":             "AI, QUICK JUMP & VIM",
	"shortcuts.group.global":             "GLOBAL",
	"shortcuts.group.system":             "SYSTEM & NAVIGATION (FIXED)",
	"shortcuts.item.quick_jump":          "Quick Jump fuzzy search",
	"shortcuts.item.global_quick_jump":   "Global Quick Jump hotkey",
	"shortcuts.item.edit_path":           "Edit path address bar",
	"shortcuts.item.history":             "History back / forward",
	"shortcuts.item.history_back":        "History back",
	"shortcuts.item.history_forward":     "History forward",
	"shortcuts.item.parent_dir":          "Parent directory",
	"shortcuts.item.toggle_preview":      "Toggle preview pane",
	"shortcuts.item.toggle_sidebar":      "Toggle sidebar",
	"shortcuts.item.open_settings":       "Open settings",
	"shortcuts.item.select_all":          "Select all items",
	"shortcuts.item.shift_arrows":        "Extend selection with keyboard",
	"shortcuts.item.multi_click":         "Range / toggle multi-select",
	"shortcuts.item.drag_drop":           "Move to folder, preview split, or AI",
	"shortcuts.item.clipboard":           "Copy / Cut / Paste (cross-host)",
	"shortcuts.item.copy_path":           "Copy full path",
	"shortcuts.item.rename":              "Rename selected",
	"shortcuts.item.new_item":            "New folder / New file",
	"shortcuts.item.new_folder":          "New folder",
	"shortcuts.item.new_file":            "New file",
	"shortcuts.item.trash":               "Move selected to Trash (undoable)",
	"shortcuts.item.undo":                "Undo last operation or batch",
	"shortcuts.item.view_mode":           "List / Grid / Tree view",
	"shortcuts.item.view_list":           "List view",
	"shortcuts.item.view_grid":           "Grid view",
	"shortcuts.item.view_tree":           "Tree view",
	"shortcuts.item.tree_nav":            "Expand / collapse tree folder",
	"shortcuts.item.split_pane":          "Split preview right / down",
	"shortcuts.item.split_right":         "Split preview right",
	"shortcuts.item.split_down":          "Split preview down",
	"shortcuts.item.close_preview_tab":   "Close active preview tab",
	"shortcuts.item.tabs":                "New tab / Close tab or window",
	"shortcuts.item.new_tab":             "New tab",
	"shortcuts.item.close_tab_or_window": "Close tab or window",
	"shortcuts.item.close_window":        "Close window",
	"shortcuts.item.hidden_files":        "Toggle hidden files",
	"shortcuts.item.ai_settings":         "Open settings",
	"shortcuts.item.prefixes":            "Dirs / AI / Content / Host",
	"shortcuts.item.vim_nav":             "Vim navigation (when enabled)",
	"shortcuts.item.cheat_sheet":         "Show / hide this cheat sheet",
	"shortcuts.item.copy":                "Copy",
	"shortcuts.item.cut":                 "Cut",
	"shortcuts.item.paste":               "Paste",
	"shortcuts.item.open_selected":       "Open selected",
	"shortcuts.item.clear_selection":     "Clear selection",
	"shortcuts.item.move_up":             "Move selection up",
	"shortcuts.item.move_down":           "Move selection down",
	"shortcuts.item.move_left":           "Collapse / move left",
	"shortcuts.item.move_right":          "Expand / move right",

	// Configurable shortcut settings
	"settings.shortcuts_filter_placeholder": "Filter shortcuts...",
	"settings.shortcuts_reset_all":          "Reset all",
	"settings.shortcuts_reset":              "Reset to default",
	"settings.shortcuts_clear":              "Clear binding",
	"settings.shortcuts_unassigned":         "Unassigned",
	"settings.shortcuts_press_keys":         "Press keys… Esc to cancel",
	"settings.shortcuts_conflict":           "Already used by %s",
	"settings.shortcuts_reserved":           "Reserved by the system",
	"settings.shortcuts_invalid":            "Use a modifier or a special key",
	"settings.shortcuts_unavailable":        "Shortcut unavailable",
	"settings.shortcuts_customize":          "Customize…",

	// Status notes & toast feedback
	"note.saved":                  "Saved %s",
	"note.host_unavailable":       "Host unavailable",
	"note.path_not_found":         "Path not found: %s",
	"note.selected_all":           "Selected all %d items",
	"note.copied_path":            "Copied path",
	"note.shortcut_saved":         "Shortcut updated",
	"note.shortcut_reset":         "Shortcut reset to default",
	"note.shortcut_cleared":       "Shortcut cleared",
	"note.shortcuts_reset":        "All shortcuts reset to defaults",
	"note.copied_version":         "Copied version info",
	"note.copied_one":             "Copied %s",
	"note.copied_many":            "Copied %d items",
	"note.cut_one":                "Cut %s",
	"note.cut_many":               "Cut %d items",
	"note.transfer_failed":        "Cross-host transfer failed: %s",
	"note.paste_failed":           "Paste failed: %s",
	"note.transferred_host":       "Transferred %d item(s) to @%s",
	"note.native_tags_not_copied": "Finder tags were not copied because @%s does not support them.",
	"note.moved_items":            "Moved %d item(s)",
	"note.pasted_items":           "Pasted %d item(s)",
	"note.trash_failed":           "Trash failed: %s",
	"note.trashed_one":            "Moved to Trash: %s",
	"note.trashed_many":           "Moved %d items to Trash (⌘Z to undo)",
	"note.drop_move_label":        "Move %d item(s) to %s",
	"note.drop_move_failed":       "Drop move failed: %s",
	"note.drop_moved":             "Moved %d item(s) into %s (⌘Z to undo)",
	"note.drop_moved_skipped":     "Moved %d item(s) into %s, skipped %d (⌘Z to undo)",
	"note.move_skipped_only":      "Skipped %d conflicting item(s)",
	"note.cross_host_drop_err":    "Cross-host drop failed: %s",
	"note.assigned_category":      "Assigned %d item(s) to '%s' (locked)",
	"note.import_failed":          "Import failed: %s",
	"note.remote_upload_failed":   "Remote upload failed: %s",
	"note.imported_external":      "Imported %d external item(s)",
	"note.undid":                  "Undid: %s",
	"note.renamed":                "Renamed to %s",
	"note.created_folder":         "Created folder %s",
	"note.created_file":           "Created file %s",
	"note.organize_scan_failed":   "Organize scan failed: %s",
	"note.organized_files":        "Organized %d files (⌘Z to undo)",
	"note.organize_none":          "No files selected to organize",
	"note.ai_settings_saved":      "AI settings saved",
	"note.ai_extracted":           "Extracted %d files, enqueued %d AI jobs",
	"note.ai_scanning":            "Scanning content & classifying...",
	"note.cat_update_failed":      "Category update failed: %s",
	"note.cat_set_locked":         "Set category '%s' (locked)",
	"note.unlock_failed":          "Unlock failed: %s",
	"note.unlocked_cat":           "Unlocked AI category for %s",
	"note.classified":             "Classified %s",
	"note.classifying":            "Classifying %s...",
	"note.chmod_failed":           "chmod failed: %s",
	"note.perms_updated":          "Permissions updated to %03o",
	"note.paired_host":            "Paired with @%s (%s)",
	"note.connected_ssh":          "Connected SSH host %s",
	"note.syncing_snapshot":       "Syncing offline snapshot from %s...",
	"note.snapshot_failed":        "Snapshot sync failed: %s",
	"note.snapshot_cached":        "Cached %d paths from %s for offline search",
	"note.remove_host_failed":     "Remove failed: %s",
	"note.removed_host":           "Removed remote host %s",
	"note.host_updated":           "Updated device %s",
	"note.lang_switched":          "Language switched to English",
	"note.preview_files_only":     "Only files can be opened in preview splits",
	"note.preview_max_splits":     "Maximum of 4 preview splits reached",
	"note.favorite_added":         "Added %s to Favorites",
	"note.favorite_exists":        "%s is already in Favorites",
	"note.favorite_removed":       "Removed %s from Favorites",
	"note.favorites_reset":        "Reset Favorites to defaults",

	// Application menu (macOS)
	"appmenu.file":         "File",
	"appmenu.new_window":   "New Window",
	"appmenu.new_tab":      "New Tab",
	"appmenu.close_tab":    "Close Tab",
	"appmenu.close_window": "Close Window",

	// System tray
	"tray.open":       "Open Sonar",
	"tray.quick_jump": "Quick Jump",
	"tray.reindex":    "Re-index Now",
	"tray.quit":       "Quit Sonar",
}

var zhMessages = map[string]string{
	"s3.r2_advanced":           "高级设置",
	"s3.r2_api_token_hint":     "无需填写 Your API Token。",
	"s3.r2_temporary":          "使用临时 S3 凭证",
	"s3.r2_session_token_hint": "填入与临时密钥一同签发的令牌",
	"s3.r2_token_required":     "请输入与临时密钥一同签发的 Session Token。",

	"s3.r2_endpoint":       "请输入以 .r2.cloudflarestorage.com 结尾的 HTTPS 账户端点。",
	"s3.upload_new":        "上传为新对象",
	"s3.custom":            "自定义",
	"s3.bucket":            "存储桶",
	"s3.prefix":            "起始前缀",
	"s3.region":            "签名区域",
	"s3.path_style":        "路径式寻址",
	"s3.read_only":         "只读",
	"s3.conditional":       "条件写入",
	"s3.manual":            "访问密钥",
	"s3.session_only":      "系统凭据库不可用。此 S3 连接仅在当前会话中有效。",
	"s3.canceled":          "已取消传输",
	"s3.canceling":         "正在取消…",
	"s3.more":              "加载更多",
	"s3.refresh":           "刷新",
	"s3.upload":            "上传文件",
	"s3.download":          "下载",
	"s3.write_unavailable": "此连接不支持该写入操作。",
	"s3.confirm_replace":   "要替换 %s 吗？",
	"s3.replace":           "替换",
	"s3.uploaded":          "已上传 %d 个文件",
	"s3.uploaded_path":     "已上传 %s",
	"s3.downloaded":        "已下载 %s",
	"s3.delete":            "删除",
	"s3.confirm_delete":    "要删除 %d 项（存储桶 %s）吗？此操作无法在 Sonar 中撤销。",
	"s3.delete_partial":    "已删除 %d 项，失败 %d 项。",
	"s3.retry_failed":      "重试失败项",
	"s3.deleted":           "已删除 %d 项",
	"s3.busy":              "另一个 S3 操作正在进行。",

	"s3.searching_directory": "正在搜索当前目录…",
	"s3.search_incomplete":   "搜索未完成",
	"s3.search_retry":        "重试目录搜索",

	// Built-in categories & favorites
	"cat.work_docs":        "工作文档",
	"cat.finance":          "财务票据",
	"cat.code":             "代码项目",
	"cat.media":            "图片媒体",
	"cat.archives":         "归档压缩",
	"fav.home":             "主目录",
	"fav.desktop":          "桌面",
	"fav.downloads":        "下载",
	"fav.documents":        "文档",
	"fav.documents_darwin": "文稿",
	"fav.pictures":         "图片",
	"fav.applications":     "应用程序",
	"fav.projects":         "项目",

	// Relative time
	"time.just_now":  "刚刚",
	"time.mins_ago":  "%d分钟前",
	"time.hours_ago": "%d小时前",
	"time.days_ago":  "%d天前",

	// Window chrome controls
	"window.minimize": "最小化",
	"window.maximize": "最大化",
	"window.restore":  "还原",
	"window.close":    "关闭",

	// Device selector (top-left)
	"device.this_machine":          "本机",
	"device.local_badge":           "本机",
	"device.daemon_badge":          "Daemon",
	"device.ssh_badge":             "SSH",
	"device.selector_tip":          "切换设备",
	"device.add_device":            "添加设备...",
	"device.sync_snapshot":         "同步离线索引快照",
	"device.remove_host":           "移除设备",
	"device.remove_confirm":        "要移除 %s 吗？",
	"device.remove_confirm_detail": "这将删除该主机的离线索引快照与已保存凭据，且无法撤销。",
	"device.remove_action":         "移除设备",
	"device.opened_new_window":     "已在新窗口中打开 %s",

	// Sidebar
	"sidebar.favorites":       "常用位置",
	"sidebar.favorites_empty": "暂无常用位置",
	"sidebar.favorites_reset": "恢复默认",
	"sidebar.icloud":          "iCloud",
	"sidebar.icloud_drive":    "iCloud 云盘",
	"sidebar.tags":            "标签",
	"sidebar.ai_categories":   "AI 智能分类",
	"sidebar.devices":         "设备与远程",
	"sidebar.toggle_hide":     "隐藏侧边栏 (⌘B)",
	"sidebar.toggle_show":     "显示侧边栏 (⌘B)",
	"sidebar.quick_jump":      "快速跳转 (⌘K)",
	"sidebar.settings":        "设置",
	"sidebar.settings_tip":    "设置 (⌘,)",
	"sidebar.new_version":     "新版本",
	"sidebar.new_version_tip": "发现新版本，点击前往更新",
	"sidebar.ai_settings":     "AI 设置",
	"sidebar.add_host":        "添加远程主机 (Daemon / SSH)",
	"sidebar.browse_home":     "浏览主目录",
	"sidebar.sync_snapshot":   "同步离线索引快照",
	"sidebar.remove_host":     "移除主机",

	// Top workspace toolbar
	"toolbar.new_tab":        "新建标签页 (⌘T)",
	"toolbar.list_view":      "列表视图 (⌘1)",
	"toolbar.grid_view":      "网格视图 (⌘2)",
	"toolbar.tree_view":      "树形视图 (⌘3)",
	"toolbar.vim":            "Vim",
	"toolbar.theme_light":    "浅色",
	"toolbar.theme_dark":     "深色",
	"toolbar.lang_pill":      "EN",
	"toolbar.lang_tip":       "Switch language to English",
	"toolbar.toggle_preview": "切换预览面板 (Space)",

	// File pane & breadcrumbs
	"pane.back":                      "后退 (⌘[)",
	"pane.forward":                   "前进 (⌘])",
	"pane.path_placeholder":          "输入路径（如 ~/Documents 或 /etc）...",
	"pane.go_path":                   "跳转到路径 (Enter)",
	"pane.ai_category":               "AI 分类",
	"pane.open_path":                 "打开 %s",
	"pane.click_edit_path":           "点击输入路径 (⌘L)",
	"pane.click_edit_strip":          "点击编辑路径 (⌘L)",
	"pane.organize_ai":               "AI 智能整理目录",
	"pane.new_folder_tip":            "新建文件夹 (⌘⇧N)",
	"pane.open_terminal_dir":         "在终端中打开目录",
	"pane.filter_placeholder":        "筛选当前目录，或按 ⌘K 全局模糊跳转 (/ # ? @)...",
	"pane.error_prefix":              "错误：%s",
	"pane.empty":                     "空目录或没有匹配的文件",
	"pane.loading":                   "正在加载...",
	"pane.col_name":                  "名称",
	"pane.col_tag":                   "标签",
	"native_tags.edit_hint":          "编辑 Finder 标签…",
	"native_tags.none":               "无 Finder 标签",
	"native_tags.unavailable":        "该项目无法读取 Finder 标签",
	"native_tags.picker_title":       "Finder 标签 · %d 项",
	"native_tags.picker_subtitle":    "勾选表示添加，取消表示移除，其他标签保持不变。",
	"native_tags.search_placeholder": "搜索当前主机标签",
	"native_tags.no_existing":        "没有匹配的标签",
	"native_tags.new_tag":            "新建标签",
	"native_tags.new_placeholder":    "标签名称",
	"native_tags.color":              "Finder 颜色 %d",
	"native_tags.add":                "添加",
	"native_tags.selected":           "已选择 %d 项",
	"native_tags.apply":              "应用",
	"native_tags.applying":           "正在应用…",
	"native_tags.applied":            "已将 Finder 标签应用到 %d 项",
	"native_tags.apply_failed":       "Finder 标签更新失败：%s",
	"native_tags.index_failed":       "标签已写入，但索引刷新失败：%s",
	"native_tags.same_host_only":     "Finder 标签只能在同一台 Mac 主机内拖放",
	"native_tags.name_empty":         "请输入标签名称",
	"pane.col_size":                  "大小",
	"pane.col_modified":              "修改时间",
	"pane.col_added":                 "添加时间",

	"pane.find_directory":         "搜索当前目录",
	"pane.find_directory_tip":     "搜索当前目录 (%s)",
	"pane.close_directory_search": "关闭目录搜索 (Esc)",
	"pane.no_directory_matches":   "当前目录中没有匹配项",

	"tree.loading":    "正在加载...",
	"tree.load_error": "加载失败：%s",

	// Preview pane & native image inspector
	"preview.title":                 "预览",
	"preview.tab_preview":           "预览",
	"preview.tab_edit":              "编辑",
	"preview.tab_inspector":         "信息",
	"preview.tab_zoom":              "缩放",
	"preview.toggle_inspector":      "切换文件详情与权限面板",
	"preview.more_actions":          "更多操作",
	"preview.less_actions":          "收起操作",
	"preview.previous":              "上一项",
	"preview.next":                  "下一项",
	"preview.find_placeholder":      "在预览中查找...",
	"preview.find_prev":             "上一个匹配",
	"preview.find_next":             "下一个匹配",
	"preview.find_close":            "关闭查找",
	"preview.incompatible_title":    "预览插件需要升级",
	"preview.incompatible_desc":     "%s 无法预览此文件：插件尚未支持预览工具栏协议。请将插件升级到协议 v%d。",
	"preview.incompatible_protocol": "所需插件工具栏协议：v%d",
	"preview.extract_pick_title":    "选择 %s 的解压目标目录",
	"note.extracted":                "已解压 %d 个文件至 %s",
	"preview.open_default_app":      "用默认应用打开",
	"preview.open_terminal":         "在终端中打开",
	"preview.no_selection":          "选择一个文件进行预览",
	"preview.dir_items":             "包含 %d 个项目",
	"preview.dir_inspect_err":       "无法读取目录内容",
	"preview.locked":                "已锁定",
	"preview.split_right_tip":       "向右分屏预览 (⌘\\)",
	"preview.split_down_tip":        "向下分屏预览 (⌘⇧\\)",
	"preview.close_tab":             "关闭预览标签 (⌘⇧W)",
	"preview.menu_pin":              "固定标签",
	"preview.menu_unpin":            "取消固定",
	"preview.menu_split_right":      "向右分屏",
	"preview.menu_split_down":       "向下分屏",
	"preview.menu_close":            "关闭",
	"preview.menu_close_others":     "关闭其他标签",
	"preview.menu_close_right":      "关闭右侧标签",
	"preview.menu_close_all":        "关闭全部标签",
	"preview.drop_split_left":       "向左分屏",
	"preview.drop_split_right":      "向右分屏",
	"preview.drop_split_top":        "向上分屏",
	"preview.drop_split_bottom":     "向下分屏",
	"preview.drop_new_tab":          "作为新标签打开",
	"preview.drop_move_tab":         "移入此窗格",
	"preview.empty_title":           "暂无打开的预览标签",
	"preview.empty_hint":            "点击文件或将文件拖拽至此处即可预览或分屏",
	"inspector.zoom_tip":            "点击进入交互式缩放 / 平移视图",
	"inspector.loading":             "正在加载预览...",
	"inspector.general":             "基本信息",
	"inspector.native_tags":         "Finder 标签",
	"inspector.path":                "路径",
	"inspector.dimensions":          "分辨率",
	"inspector.size":                "大小",
	"inspector.size_bytes":          "%s（%s 字节）",
	"inspector.modified":            "修改时间",
	"inspector.extension":           "扩展名",
	"inspector.type":                "类型",
	"inspector.permissions":         "文件权限",
	"inspector.owner":               "所有者",
	"inspector.group":               "用户组",
	"inspector.others":              "其他用户",
	"inspector.octal":               "八进制",
	"inspector.image_kind":          "图片",
	"inspector.image_kind_fmt":      "%s 图片",

	// Status bar
	"status.items":             "%d 项",
	"status.items_loaded_of":   "已加载 %d / %d 项",
	"status.items_loaded_more": "已加载 %d+ 项",
	"status.selected":          "· 已选 %d 项 (%s)",
	"status.index_ready":       "索引就绪 · %d 条路径",
	"status.indexing":          "正在索引...",
	"status.vim_on":            "VIM: 开",
	"status.vim_off":           "VIM: 关",
	"status.clip_copied":       "已复制",
	"status.clip_cut":          "已剪切",
	"status.shortcuts_btn":     "快捷键",
	"status.shortcuts_tip":     "键盘快捷键 (%s)",
	"status.quick_jump":        "⌘K 快速跳转",

	// Context menu
	"menu.open":                  "打开",
	"menu.show_package_contents": "打开应用内容",
	"menu.expand_folder":         "展开文件夹",
	"menu.collapse_folder":       "折叠文件夹",
	"menu.enter_folder":          "进入此目录",
	"menu.collapse_all":          "折叠全部文件夹",
	"menu.open_preview_tab":      "在新预览标签中打开",
	"menu.reveal_in_folder":      "在所在文件夹中显示",
	"menu.split_preview_right":   "向右分屏预览",
	"menu.open_new_tab":          "在新标签页中打开",
	"menu.open_terminal":         "在终端中打开",
	"menu.add_favorite":          "添加到常用位置",
	"menu.remove_favorite":       "从常用位置移除",
	"menu.move_up":               "上移",
	"menu.move_down":             "下移",
	"menu.reset_favorites":       "恢复默认常用位置",
	"menu.copy":                  "复制",
	"menu.finder_tags":           "Finder 标签…",
	"menu.finder_tags_n":         "编辑 %d 项的 Finder 标签…",
	"menu.copy_n":                "复制 %d 项",
	"menu.cut":                   "剪切",
	"menu.cut_n":                 "剪切 %d 项",
	"menu.paste":                 "粘贴",
	"menu.move_to_tab":           "移动到标签页",
	"menu.move_to_tab_n":         "移动 %d 项到标签页",
	"menu.copy_path":             "复制完整路径",
	"menu.rename":                "重命名...",
	"menu.new_folder":            "新建文件夹...",
	"menu.new_file":              "新建文件...",
	"menu.ai_category":           "AI 分类",
	"menu.ai_category_n":         "AI 分类 (%d 项)",
	"menu.reclassify_now":        "立即重新分类",
	"menu.unlock_manual_lock":    "解除手动锁定",
	"menu.organize_folder":       "AI 整理目录...",
	"menu.trash":                 "移至废纸篓",
	"menu.trash_n":               "将 %d 项移至废纸篓",

	// Action dialogs
	"dialog.action":                 "操作",
	"dialog.enter_name":             "请输入名称...",
	"dialog.confirm":                "确定",
	"dialog.cancel":                 "取消",
	"dialog.rename_title":           "重命名",
	"dialog.rename_placeholder":     "输入新名称",
	"dialog.rename_confirm":         "重命名",
	"dialog.new_folder_title":       "新建文件夹",
	"dialog.new_folder_placeholder": "文件夹名称",
	"dialog.new_file_title":         "新建文件",
	"dialog.new_file_placeholder":   "文件名（例如 notes.md）",
	"dialog.create":                 "创建",
	"dialog.err_invalid_name":       "请输入不含路径分隔符的有效名称",
	"dialog.conflict_title":         "文件名称冲突",
	"dialog.conflict_message":       "“%s”已存在于 %s 中。",
	"dialog.conflict_folder_note":   "覆盖将把原有文件夹移入废纸篓（支持 ⌘Z 撤销）。",
	"dialog.conflict_file_note":     "覆盖将把原有文件移入废纸篓（支持 ⌘Z 撤销）。",
	"dialog.conflict_remaining":     "第 %d / %d 个冲突",
	"dialog.conflict_apply_all":     "应用到全部剩余冲突",
	"dialog.conflict_overwrite":     "覆盖",
	"dialog.conflict_rename":        "重命名保留",
	"dialog.conflict_skip":          "跳过",

	// Quick Jump modal
	"quick.placeholder": "模糊跳转路径（例如 snr/int/pv）...",
	"quick.pill_dirs":   "/ 目录",
	"quick.pill_ai":     "# 分类",
	"quick.pill_text":   "? 内容",
	"quick.pill_host":   "@ 主机",
	"quick.header":      "最佳匹配 · 频次加权",
	"quick.hits":        "%d 条结果",
	"quick.empty":       "索引中没有匹配的路径",
	"quick.searching":   "正在搜索…",
	"quick.hint_nav":    "选择",
	"quick.hint_jump":   "跳转到目录",
	"quick.hint_open":   "打开",
	"quick.hint_term":   "终端",
	"quick.hint_close":  "关闭",

	// Organize Folder modal
	"organize.folder_default": "文件夹",
	"organize.title":          "整理 %s",
	"organize.subtitle":       "%s · 无损变更预览（支持 ⌘Z 撤销）",
	"organize.all":            "全选",
	"organize.empty":          "当前目录顶层没有需要整理的文件。",
	"organize.col_original":   "原文件",
	"organize.col_dest":       "建议目标位置",
	"organize.col_category":   "分类",
	"organize.selected_count": "已选择 %d / %d 项",
	"organize.move_files":     "移动 %d 个文件",

	// Unified Settings modal
	"settings.title":                   "设置",
	"settings.nav_title":               "设置",
	"settings.close":                   "关闭",
	"settings.cat_general":             "通用",
	"settings.cat_appearance":          "外观",
	"settings.cat_devices":             "设备",
	"settings.cat_shortcuts":           "快捷键",
	"settings.cat_ai":                  "AI",
	"settings.cat_about":               "关于",
	"settings.general_desc":            "配置界面语言与窗口行为。",
	"settings.appearance_desc":         "自定义应用主题与界面外观。",
	"settings.devices_desc":            "管理本机与远程主机、凭据及离线索引快照。",
	"settings.devices_manage_title":    "已添加的设备",
	"settings.devices_no_remote":       "还没有远程设备。添加后可跨机器浏览文件。",
	"settings.devices_session":         "仅本次会话",
	"settings.devices_credentials":     "需要更新凭据",
	"settings.devices_offline":         "离线",
	"settings.devices_edit":            "编辑设备",
	"settings.shortcuts_desc":          "自定义应用命令与全局 Quick Jump 热键。",
	"settings.ai_desc":                 "配置智能文件分类所用的本地或云端模型与隐私规则。",
	"settings.about_desc":              "查看版本信息与软件自动更新。",
	"settings.enabled":                 "已启用",
	"settings.disabled":                "已关闭",
	"settings.paused":                  "已暂停",
	"settings.language":                "语言",
	"settings.language_desc":           "选择应用界面的显示语言。",
	"settings.lang_en":                 "English",
	"settings.lang_zh":                 "中文",
	"settings.device_switch":           "设备切换",
	"settings.device_switch_auto":      "智能（默认）",
	"settings.device_switch_current":   "当前窗口",
	"settings.device_switch_new":       "新窗口",
	"settings.device_switch_hint_auto": "未操作且在初始路径时在当前窗口切换，已操作过则默认以新窗口打开。",
	"settings.device_switch_hint_cur":  "始终在当前窗口中切换设备。",
	"settings.device_switch_hint_new":  "始终以新窗口形式打开所选设备。",
	"settings.git_auto_tree":           "Git 仓库默认树形视图",
	"settings.git_auto_tree_desc":      "打开包含 .git 的目录时，默认以树形结构展示。",
	"settings.image_auto_grid":         "图片文件夹默认网格",
	"settings.image_auto_grid_desc":    "打开以图片为主的文件夹时，默认以网格展示。",
	"macos.fda.title":                  "需要完全磁盘访问权限",
	"macos.fda.subtitle":               "仅需授权一次的 macOS 权限",
	"macos.fda.body":                   "Sonar 会索引主目录以提供即时搜索。macOS 保护桌面、文稿、下载等位置；如果未授予完全磁盘访问权限，每次启动都可能重复触发文件夹权限提示。",
	"macos.fda.steps":                  "打开“系统设置”→“隐私与安全性”→“完全磁盘访问权限”，然后添加 Sonar。授权后 Sonar 会自动开始建立索引。",
	"macos.fda.later":                  "稍后",
	"macos.fda.grant":                  "打开系统设置",
	"macos.fda.opening":                "等待 macOS 授权…",
	"macos.fda.status_required":        "需要授权",
	"macos.fda.status_granted":         "已授权",
	"macos.fda.status_checking":        "正在检查…",
	"macos.fda.settings_title":         "完全磁盘访问权限",
	"macos.fda.settings_desc_required": "在 Sonar 获得受保护文件夹的读取权限前，自动索引会保持暂停。",
	"macos.fda.settings_desc_granted":  "自动索引已启用。macOS 会为当前签名应用身份保留此权限。",
	"macos.fda.reindex_blocked":        "请先授予完全磁盘访问权限，再重建索引。",

	// iCloud Drive (macOS)
	"icloud.download_now":                "立即下载",
	"icloud.download_tip":                "仅存储在 iCloud — 点击立即下载",
	"icloud.downloading":                 "下载中…",
	"icloud.downloading_status":          "正在从 iCloud 下载…",
	"icloud.menu_download":               "立即下载",
	"icloud.menu_evict":                  "移除下载项",
	"icloud.preview_title":               "此文件仅存储在 iCloud",
	"icloud.preview_desc":                "下载后即可在本地预览或打开；单击选中不会自动触发下载。",
	"icloud.delete_title":                "要从 iCloud 云盘中删除吗？",
	"icloud.delete_body_one":             "“%s”将移至废纸篓，并从所有 iCloud 设备中移除。",
	"icloud.delete_body_many":            "所选的 %d 个项目将移至废纸篓，并从所有 iCloud 设备中移除。",
	"icloud.delete_confirm":              "移至废纸篓",
	"icloud.stub_guard_title":            "需要先下载此文件",
	"icloud.stub_guard_rename":           "“%s”是尚未下载的旧版 iCloud 占位文件。请先下载后再重命名，避免破坏 CloudDocs 同步状态。",
	"icloud.stub_guard_copy":             "“%s”是尚未下载的旧版 iCloud 占位文件。请先下载后再复制，避免破坏 CloudDocs 同步状态。",
	"icloud.note_downloading":            "正在从 iCloud 下载 %s…",
	"icloud.note_downloaded":             "已从 iCloud 下载 %s",
	"icloud.note_download_failed":        "iCloud 下载 %s 失败：%s",
	"icloud.note_evicted":                "已移除 %s 的本地下载项",
	"icloud.note_evict_failed":           "移除 %s 的本地下载项失败：%s",
	"icloud.note_container_protected":    "iCloud 顶层应用容器文件夹不允许重命名、移动或删除",
	"icloud.note_permission_required":    "请先授予 macOS 权限以访问 iCloud 云盘",
	"icloud.note_download_before_action": "请先下载此 iCloud 文件后再重命名或复制",
	"settings.version":                   "版本",
	"settings.version_copy_tip":          "点击复制版本信息",
	"settings.version_copied":            "已复制",
	"settings.theme":                     "主题",
	"settings.theme_desc":                "跟随系统外观自动切换，或固定使用深色 / 浅色主题。",
	"settings.theme_system":              "跟随系统",
	"settings.theme_dark":                "深色",
	"settings.theme_light":               "浅色",
	"settings.ai_auto_cat":               "AI 自动分类",
	"settings.ai_auto_cat_desc":          "在后台自动为已索引文件进行智能归类。",
	"settings.privacy_mode":              "隐私模式",
	"settings.privacy_mode_desc":         "控制是否允许将文件内容摘要发送至云端接口。",
	"settings.local_only":                "仅限本地",
	"settings.hybrid":                    "混合（本地 + 云端）",
	"settings.api_endpoint":              "API 地址",
	"settings.api_endpoint_desc":         "兼容 OpenAI 协议的接口基础地址。",
	"settings.ollama_local":              "本地 Ollama",
	"settings.openai_api":                "OpenAI API",
	"settings.model":                     "模型名称",
	"settings.model_desc":                "用于文件分类的模型名称。",
	"settings.never_upload":              "禁止上传路径",
	"settings.never_upload_desc":         "禁止上传到非本地接口的路径列表（英文逗号分隔）。",
	"settings.queue_stats":               "队列：%d 完成 · %d 待处理 · %d 跳过 · %d 失败",
	"settings.scan_folder":               "扫描当前目录",
	"settings.save":                      "保存设置",
	"about.tagline":                      "极简黑白灰跨平台智能文件管理器",
	"about.update_title":                 "软件更新",
	"about.update_idle_desc":             "自动检查 GitHub Releases 最新正式版本。",
	"about.up_to_date":                   "当前已是最新版本。",
	"about.checking":                     "正在检查更新…",
	"about.check_btn":                    "检查更新",
	"about.new_version_title":            "发现新版本 %s",
	"about.new_version_desc":             "下载并校验 SHA256 后将自动替换并重启。",
	"about.update_btn":                   "立即更新",
	"about.downloading_title":            "正在下载 %s…",
	"about.downloading_unknown":          "正在下载更新包…",
	"about.installing_title":             "正在安装更新…",
	"about.installing_desc":              "正在校验 SHA256 并替换应用文件。",
	"about.restarting_title":             "更新完毕，正在重启…",
	"about.restarting_desc":              "Sonar 将自动重启至 %s。",
	"about.error_title":                  "更新失败",
	"about.retry_update":                 "重试更新",
	"about.retry_check":                  "重试",
	"about.local_signing_title":          "本地签名构建已停用更新",
	"about.local_signing_desc":           "当前构建使用本机自签名身份，以便 macOS 保留隐私权限。请使用同一证书手动更新。",

	// Add Remote Host modal
	"remote.title":              "添加远程主机",
	"remote.edit_title":         "编辑设备",
	"remote.daemon":             "Sonar Daemon",
	"remote.ssh":                "SSH / SFTP",
	"remote.display_name":       "显示名称",
	"remote.display_name_ph":    "例如 linux-nas 或 prod-box",
	"remote.endpoint":           "服务地址",
	"remote.endpoint_ph":        "例如 192.168.1.20:9842 或 tailscale-ip:9842",
	"remote.pairing_code":       "配对码",
	"remote.pairing_code_ph":    "运行 `sonar daemon --pair` 获取 6 位配对码",
	"remote.daemon_hint":        "基于 mTLS 1.3 与 Ed25519 证书固定 · 支持 @主机 实时联邦检索与离线快照。",
	"remote.daemon_edit_hint":   "将保留原证书固定身份。如需连接另一台 Daemon，请先移除后重新配对。",
	"remote.host_port":          "主机 : 端口",
	"remote.host_port_ph":       "例如 10.0.0.5:22",
	"remote.username":           "用户名",
	"remote.username_ph":        "例如 root 或 ubuntu",
	"remote.private_key":        "私钥路径",
	"remote.private_key_ph":     "~/.ssh/id_ed25519（使用密码时可留空）",
	"remote.password":           "密码",
	"remote.password_ph":        "可选密码认证",
	"remote.password_saved":     "已保存密码，留空保持不变",
	"remote.clear_password":     "清除已保存密码",
	"remote.keep_credentials":   "已保存凭据，留空保持不变",
	"remote.root_path":          "初始目录",
	"remote.root_path_ph":       "可选起始路径（默认为主目录）",
	"remote.device_id":          "本机 ID: %s",
	"remote.pair_connect":       "配对并连接",
	"remote.connect_ssh":        "连接 SSH",
	"remote.connect_s3":         "连接 S3",
	"remote.save_changes":       "保存更改",
	"remote.saving":             "正在保存...",
	"remote.connecting":         "正在连接...",
	"remote.err_endpoint":       "请填写服务地址或主机地址",
	"remote.err_pairing_code":   "请填写 `sonar daemon --pair` 生成的 6 位配对码",
	"remote.err_ssh_user":       "请填写 SSH 用户名",
	"remote.err_s3_credentials": "替换 S3 凭据时需同时填写 Access Key 与 Secret Key。",

	// Keyboard Shortcuts modal
	"shortcuts.title":                    "键盘快捷键",
	"shortcuts.filter_placeholder":       "搜索快捷键...",
	"shortcuts.no_matches":               "没有匹配的快捷键",
	"shortcuts.group.nav":                "导航与搜索",
	"shortcuts.group.ops":                "多选、拖拽与文件操作",
	"shortcuts.group.file":               "文件操作",
	"shortcuts.group.views":              "视图与工作区",
	"shortcuts.group.ai_vim":             "AI、快速跳转与 Vim",
	"shortcuts.group.global":             "全局",
	"shortcuts.group.system":             "系统与导航（固定）",
	"shortcuts.item.quick_jump":          "快速模糊跳转",
	"shortcuts.item.global_quick_jump":   "全局快速跳转热键",
	"shortcuts.item.edit_path":           "编辑路径地址栏",
	"shortcuts.item.history":             "历史记录后退 / 前进",
	"shortcuts.item.history_back":        "历史记录后退",
	"shortcuts.item.history_forward":     "历史记录前进",
	"shortcuts.item.parent_dir":          "返回上级目录",
	"shortcuts.item.toggle_preview":      "显示 / 隐藏预览面板",
	"shortcuts.item.toggle_sidebar":      "显示 / 隐藏侧边栏",
	"shortcuts.item.open_settings":       "打开设置",
	"shortcuts.item.select_all":          "全选当前列表",
	"shortcuts.item.shift_arrows":        "键盘连续扩展多选",
	"shortcuts.item.multi_click":         "范围多选 / 切换单选",
	"shortcuts.item.drag_drop":           "拖拽至目录、预览分屏或 AI 分类",
	"shortcuts.item.clipboard":           "复制 / 剪切 / 粘贴（支持跨主机）",
	"shortcuts.item.copy_path":           "复制完整路径",
	"shortcuts.item.rename":              "重命名选中项",
	"shortcuts.item.new_item":            "新建文件夹 / 新建文件",
	"shortcuts.item.new_folder":          "新建文件夹",
	"shortcuts.item.new_file":            "新建文件",
	"shortcuts.item.trash":               "移至废纸篓（支持批量撤销）",
	"shortcuts.item.undo":                "撤销上次或批量操作",
	"shortcuts.item.view_mode":           "列表 / 网格 / 树形视图",
	"shortcuts.item.view_list":           "列表视图",
	"shortcuts.item.view_grid":           "网格视图",
	"shortcuts.item.view_tree":           "树形视图",
	"shortcuts.item.tree_nav":            "树形视图展开 / 折叠目录",
	"shortcuts.item.split_pane":          "预览向右 / 向下分屏",
	"shortcuts.item.split_right":         "预览向右分屏",
	"shortcuts.item.split_down":          "预览向下分屏",
	"shortcuts.item.close_preview_tab":   "关闭当前预览标签",
	"shortcuts.item.tabs":                "新建标签页 / 关闭标签页或窗口",
	"shortcuts.item.new_tab":             "新建标签页",
	"shortcuts.item.close_tab_or_window": "关闭标签页或窗口",
	"shortcuts.item.close_window":        "关闭窗口",
	"shortcuts.item.hidden_files":        "显示 / 隐藏隐藏文件",
	"shortcuts.item.ai_settings":         "打开设置",
	"shortcuts.item.prefixes":            "目录 / 分类 / 内容 / 主机",
	"shortcuts.item.vim_nav":             "Vim 导航（开启时生效）",
	"shortcuts.item.cheat_sheet":         "打开 / 关闭快捷键面板",
	"shortcuts.item.copy":                "复制",
	"shortcuts.item.cut":                 "剪切",
	"shortcuts.item.paste":               "粘贴",
	"shortcuts.item.open_selected":       "打开选中项",
	"shortcuts.item.clear_selection":     "清除选择",
	"shortcuts.item.move_up":             "向上移动选择",
	"shortcuts.item.move_down":           "向下移动选择",
	"shortcuts.item.move_left":           "折叠 / 向左移动",
	"shortcuts.item.move_right":          "展开 / 向右移动",

	// Configurable shortcut settings
	"settings.shortcuts_filter_placeholder": "搜索快捷键...",
	"settings.shortcuts_reset_all":          "全部重置",
	"settings.shortcuts_reset":              "恢复默认",
	"settings.shortcuts_clear":              "清空绑定",
	"settings.shortcuts_unassigned":         "未绑定",
	"settings.shortcuts_press_keys":         "按下快捷键… Esc 取消",
	"settings.shortcuts_conflict":           "已被“%s”占用",
	"settings.shortcuts_reserved":           "该组合由系统保留",
	"settings.shortcuts_invalid":            "请使用修饰键或特殊键",
	"settings.shortcuts_unavailable":        "快捷键不可用",
	"settings.shortcuts_customize":          "自定义…",

	// Status notes & toast feedback
	"note.saved":                  "已保存 %s",
	"note.host_unavailable":       "主机不可用",
	"note.path_not_found":         "路径不存在：%s",
	"note.selected_all":           "已全选 %d 项",
	"note.copied_path":            "已复制路径",
	"note.shortcut_saved":         "快捷键已更新",
	"note.shortcut_reset":         "快捷键已恢复默认",
	"note.shortcut_cleared":       "快捷键已清空",
	"note.shortcuts_reset":        "所有快捷键已恢复默认",
	"note.copied_version":         "已复制版本信息",
	"note.copied_one":             "已复制 %s",
	"note.copied_many":            "已复制 %d 项",
	"note.cut_one":                "已剪切 %s",
	"note.cut_many":               "已剪切 %d 项",
	"note.transfer_failed":        "跨主机传输失败：%s",
	"note.paste_failed":           "粘贴失败：%s",
	"note.transferred_host":       "已传输 %d 项到 @%s",
	"note.native_tags_not_copied": "目标主机 @%s 不支持 Finder 标签，标签未复制。",
	"note.moved_items":            "已移动 %d 项",
	"note.pasted_items":           "已粘贴 %d 项",
	"note.trash_failed":           "移至废纸篓失败：%s",
	"note.trashed_one":            "已移至废纸篓：%s",
	"note.trashed_many":           "已将 %d 项移至废纸篓（⌘Z 撤销）",
	"note.drop_move_label":        "移动 %d 项到 %s",
	"note.drop_move_failed":       "拖拽移动失败：%s",
	"note.drop_moved":             "已将 %d 项移入 %s（⌘Z 撤销）",
	"note.drop_moved_skipped":     "已将 %d 项移入 %s，跳过 %d 项（⌘Z 撤销）",
	"note.move_skipped_only":      "已跳过 %d 个同名冲突项",
	"note.cross_host_drop_err":    "跨主机拖拽传输失败：%s",
	"note.assigned_category":      "已将 %d 项归类至“%s”（已锁定）",
	"note.import_failed":          "导入失败：%s",
	"note.remote_upload_failed":   "上传至远程主机失败：%s",
	"note.imported_external":      "已导入 %d 个外部项目",
	"note.undid":                  "已撤销：%s",
	"note.renamed":                "已重命名为 %s",
	"note.created_folder":         "已创建文件夹 %s",
	"note.created_file":           "已创建文件 %s",
	"note.organize_scan_failed":   "目录整理扫描失败：%s",
	"note.organized_files":        "已整理 %d 个文件（⌘Z 撤销）",
	"note.organize_none":          "未选择需要整理的文件",
	"note.ai_settings_saved":      "设置已保存",
	"note.ai_extracted":           "已提取 %d 个文件，入队 %d 个 AI 任务",
	"note.ai_scanning":            "正在扫描文件内容并分类...",
	"note.cat_update_failed":      "分类更新失败：%s",
	"note.cat_set_locked":         "已设为分类“%s”（已锁定）",
	"note.unlock_failed":          "解除锁定失败：%s",
	"note.unlocked_cat":           "已解除 %s 的 AI 分类锁定",
	"note.classified":             "已完成分类：%s",
	"note.classifying":            "正在分类 %s...",
	"note.chmod_failed":           "修改权限失败：%s",
	"note.perms_updated":          "权限已更新为 %03o",
	"note.paired_host":            "已与 @%s（%s）配对成功",
	"note.connected_ssh":          "已连接 SSH 主机 %s",
	"note.syncing_snapshot":       "正在同步 %s 的离线索引快照...",
	"note.snapshot_failed":        "离线快照同步失败：%s",
	"note.snapshot_cached":        "已缓存 %d 条离线搜索路径（来自 %s）",
	"note.remove_host_failed":     "移除主机失败：%s",
	"note.removed_host":           "已移除远程主机 %s",
	"note.host_updated":           "已更新设备 %s",
	"note.lang_switched":          "界面语言已切换为简体中文",
	"note.preview_files_only":     "仅支持将文件拖入预览区打开或分屏",
	"note.preview_max_splits":     "已达到最多 4 个预览分屏上限",
	"note.favorite_added":         "已将 %s 添加到常用位置",
	"note.favorite_exists":        "%s 已在常用位置中",
	"note.favorite_removed":       "已从常用位置移除 %s",
	"note.favorites_reset":        "已恢复默认常用位置",

	// Application menu (macOS)
	"appmenu.file":         "文件",
	"appmenu.new_window":   "新建窗口",
	"appmenu.new_tab":      "新建标签页",
	"appmenu.close_tab":    "关闭标签页",
	"appmenu.close_window": "关闭窗口",

	// System tray
	"tray.open":       "打开 Sonar",
	"tray.quick_jump": "快速跳转",
	"tray.reindex":    "立即重建索引",
	"tray.quit":       "退出 Sonar",
}
