//go:build linux && !android

package fileops

import (
	"bufio"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func recommendedAppsForFile(path string) []RecommendedApp {
	mimeType := linuxMimeTypeForFile(path)
	if mimeType == "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	return linuxRecommendedAppsForMime(mimeType, linuxApplicationDirs(home), linuxMimeAppsPaths(home))
}

func linuxMimeTypeForFile(path string) string {
	if out, err := exec.Command("xdg-mime", "query", "filetype", path).Output(); err == nil {
		if mt := strings.TrimSpace(strings.Split(string(out), ";")[0]); mt != "" {
			return strings.ToLower(mt)
		}
	}
	if ext := filepath.Ext(path); ext != "" {
		if mt := mime.TypeByExtension(ext); mt != "" {
			mt = strings.TrimSpace(strings.Split(mt, ";")[0])
			if mt != "" {
				return strings.ToLower(mt)
			}
		}
	}
	return ""
}

func linuxApplicationDirs(home string) []string {
	var dirs []string
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		dirs = append(dirs, filepath.Join(dataHome, "applications"))
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "applications"))
	}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
	}
	if dataDirs := os.Getenv("XDG_DATA_DIRS"); dataDirs != "" {
		for _, d := range strings.Split(dataDirs, ":") {
			d = strings.TrimSpace(d)
			if d != "" {
				dirs = append(dirs, filepath.Join(d, "applications"))
			}
		}
	} else {
		dirs = append(dirs,
			"/usr/local/share/applications",
			"/usr/share/applications",
			"/var/lib/flatpak/exports/share/applications",
			"/var/lib/snapd/desktop/applications",
		)
	}
	return dirs
}

func linuxMimeAppsPaths(home string) []string {
	var paths []string
	cfgHome := os.Getenv("XDG_CONFIG_HOME")
	if cfgHome == "" && home != "" {
		cfgHome = filepath.Join(home, ".config")
	}
	if cfgHome != "" {
		paths = append(paths, filepath.Join(cfgHome, "mimeapps.list"))
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, ".local", "share", "applications", "mimeapps.list"))
	}
	paths = append(paths,
		"/etc/xdg/mimeapps.list",
		"/usr/local/share/applications/mimeapps.list",
		"/usr/share/applications/mimeapps.list",
	)
	return paths
}

func linuxRecommendedAppsForMime(mimeType string, appDirs, mimeAppsFiles []string) []RecommendedApp {
	mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	if mimeType == "" {
		return nil
	}

	desktopByID := make(map[string]RecommendedApp)
	appsByMime := make(map[string][]string)

	for _, dir := range appDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".desktop") {
				continue
			}
			id := e.Name()
			if _, exists := desktopByID[id]; exists {
				continue
			}
			fullPath := filepath.Join(dir, e.Name())
			name, mimes, visible := parseDesktopEntryForMime(fullPath)
			if !visible || name == "" {
				continue
			}
			desktopByID[id] = RecommendedApp{Name: name, ID: id, Path: fullPath}
			for _, m := range mimes {
				appsByMime[m] = append(appsByMime[m], id)
			}
		}
	}

	var orderedIDs []string
	seenIDs := make(map[string]bool)
	removedIDs := make(map[string]bool)
	addID := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seenIDs[id] || removedIDs[id] {
			return
		}
		if _, ok := desktopByID[id]; !ok {
			return
		}
		seenIDs[id] = true
		orderedIDs = append(orderedIDs, id)
	}

	// Respect mimeapps.list Default Applications and Added Associations first.
	for _, p := range mimeAppsFiles {
		defaults, added, removed := parseMimeAppsList(p, mimeType)
		for _, r := range removed {
			removedIDs[r] = true
		}
		for _, d := range defaults {
			addID(d)
		}
		for _, a := range added {
			addID(a)
		}
	}

	var rest []string
	for _, id := range appsByMime[mimeType] {
		if !seenIDs[id] && !removedIDs[id] {
			seenIDs[id] = true
			rest = append(rest, id)
		}
	}
	slices.SortFunc(rest, func(a, b string) int {
		return strings.Compare(strings.ToLower(desktopByID[a].Name), strings.ToLower(desktopByID[b].Name))
	})
	orderedIDs = append(orderedIDs, rest...)

	out := make([]RecommendedApp, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		if app, ok := desktopByID[id]; ok {
			out = append(out, app)
		}
	}
	return out
}

func parseDesktopEntryForMime(path string) (name string, mimes []string, visible bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, false
	}
	defer f.Close()

	visible = true
	inEntry := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Type":
			if v != "Application" {
				return "", nil, false
			}
		case "Name":
			if name == "" {
				name = v
			}
		case "NoDisplay", "Hidden":
			if strings.EqualFold(v, "true") {
				visible = false
			}
		case "MimeType":
			for _, m := range strings.Split(v, ";") {
				m = strings.ToLower(strings.TrimSpace(m))
				if m != "" {
					mimes = append(mimes, m)
				}
			}
		}
	}
	return name, mimes, visible
}

func parseMimeAppsList(path, mimeType string) (defaults, added, removed []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, nil
	}
	defer f.Close()

	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), mimeType) {
			continue
		}
		vals := strings.Split(v, ";")
		switch section {
		case "[Default Applications]":
			for _, item := range vals {
				if s := strings.TrimSpace(item); s != "" {
					defaults = append(defaults, s)
				}
			}
		case "[Added Associations]":
			for _, item := range vals {
				if s := strings.TrimSpace(item); s != "" {
					added = append(added, s)
				}
			}
		case "[Removed Associations]":
			for _, item := range vals {
				if s := strings.TrimSpace(item); s != "" {
					removed = append(removed, s)
				}
			}
		}
	}
	return defaults, added, removed
}
