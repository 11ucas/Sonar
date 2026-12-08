//go:build windows

package fileops

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func recommendedAppsForFile(path string) []RecommendedApp {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	if ext == "" {
		return nil
	}

	seen := make(map[string]bool)
	var out []RecommendedApp
	addExe := func(exe, displayName string) {
		exe = cleanWindowsCommandPath(exe)
		if exe == "" {
			return
		}
		lower := strings.ToLower(exe)
		if seen[lower] {
			return
		}
		if _, err := os.Stat(exe); err != nil {
			return
		}
		seen[lower] = true
		name := strings.TrimSpace(displayName)
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
		}
		out = append(out, RecommendedApp{Name: name, ID: exe, Path: exe})
	}

	// 1. UserChoice default ProgID first.
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`+ext+`\UserChoice`, registry.QUERY_VALUE); err == nil {
		if progID, _, err := k.GetStringValue("ProgId"); err == nil && progID != "" {
			exe, name := resolveWindowsProgID(progID)
			addExe(exe, name)
		}
		k.Close()
	}

	// 2. OpenWithProgids (HKCU then HKCR).
	for _, rootKey := range []struct {
		root registry.Key
		sub  string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\` + ext + `\OpenWithProgids`},
		{registry.CLASSES_ROOT, ext + `\OpenWithProgids`},
	} {
		if k, err := registry.OpenKey(rootKey.root, rootKey.sub, registry.QUERY_VALUE); err == nil {
			if names, err := k.ReadValueNames(64); err == nil {
				for _, progID := range names {
					if progID == "" {
						continue
					}
					exe, name := resolveWindowsProgID(progID)
					addExe(exe, name)
				}
			}
			k.Close()
		}
	}

	// 3. OpenWithList (HKCU then HKCR).
	for _, rootKey := range []struct {
		root registry.Key
		sub  string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\` + ext + `\OpenWithList`},
		{registry.CLASSES_ROOT, ext + `\OpenWithList`},
	} {
		if k, err := registry.OpenKey(rootKey.root, rootKey.sub, registry.QUERY_VALUE); err == nil {
			if names, err := k.ReadValueNames(64); err == nil {
				for _, valName := range names {
					if valName == "" || strings.EqualFold(valName, "MRUList") {
						continue
					}
					if appExe, _, err := k.GetStringValue(valName); err == nil && appExe != "" {
						exe, name := resolveWindowsApplicationExe(appExe)
						addExe(exe, name)
					}
				}
			}
			k.Close()
		}
	}

	return out
}

func resolveWindowsProgID(progID string) (exe, displayName string) {
	if k, err := registry.OpenKey(registry.CLASSES_ROOT, progID+`\Application`, registry.QUERY_VALUE); err == nil {
		if n, _, err := k.GetStringValue("ApplicationName"); err == nil && n != "" {
			displayName = n
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.CLASSES_ROOT, progID+`\shell\open\command`, registry.QUERY_VALUE); err == nil {
		if cmd, _, err := k.GetStringValue(""); err == nil {
			exe = cmd
		}
		k.Close()
	}
	return exe, displayName
}

func resolveWindowsApplicationExe(appExe string) (exe, displayName string) {
	if k, err := registry.OpenKey(registry.CLASSES_ROOT, `Applications\`+appExe, registry.QUERY_VALUE); err == nil {
		if n, _, err := k.GetStringValue("FriendlyAppName"); err == nil && n != "" {
			displayName = n
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.CLASSES_ROOT, `Applications\`+appExe+`\shell\open\command`, registry.QUERY_VALUE); err == nil {
		if cmd, _, err := k.GetStringValue(""); err == nil {
			exe = cmd
		}
		k.Close()
	}
	return exe, displayName
}

func cleanWindowsCommandPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if idx := strings.Index(s[1:], `"`); idx >= 0 {
			return os.ExpandEnv(s[1 : idx+1])
		}
	}
	if idx := strings.IndexAny(s, " \t"); idx >= 0 {
		s = s[:idx]
	}
	return os.ExpandEnv(s)
}
