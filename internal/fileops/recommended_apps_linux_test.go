//go:build linux && !android

package fileops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxRecommendedAppsForMime(t *testing.T) {
	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "apps")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeDesktop := func(name, content string) {
		if err := os.WriteFile(filepath.Join(appDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeDesktop("org.gnome.eog.desktop", `[Desktop Entry]
Type=Application
Name=Image Viewer
MimeType=image/png;image/jpeg;
`)
	writeDesktop("gimp.desktop", `[Desktop Entry]
Type=Application
Name=GIMP
MimeType=image/png;image/webp;
`)
	writeDesktop("hidden.desktop", `[Desktop Entry]
Type=Application
Name=Hidden Viewer
NoDisplay=true
MimeType=image/png;
`)

	mimeApps := filepath.Join(tmp, "mimeapps.list")
	if err := os.WriteFile(mimeApps, []byte(`[Default Applications]
image/png=gimp.desktop;
`), 0o644); err != nil {
		t.Fatal(err)
	}

	apps := linuxRecommendedAppsForMime("image/png", []string{appDir}, []string{mimeApps})
	if len(apps) != 2 {
		t.Fatalf("expected 2 visible apps, got %+v", apps)
	}
	if apps[0].ID != "gimp.desktop" || apps[0].Name != "GIMP" {
		t.Fatalf("expected GIMP default first, got %+v", apps[0])
	}
	if apps[1].ID != "org.gnome.eog.desktop" || apps[1].Name != "Image Viewer" {
		t.Fatalf("expected Image Viewer second, got %+v", apps[1])
	}
}
