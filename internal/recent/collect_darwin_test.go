//go:build darwin

package recent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSpotlightQueryScopesExcludesIgnoredTopLevelDirectories(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"Documents", "Library", "node_modules", ".hidden", "Sonar.app", "projects"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "root.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Explicit iCloud-style root nested under Library must still be searchable.
	iCloudRoot := filepath.Join(root, "Library", "Mobile Documents", "com~apple~CloudDocs")
	if err := os.MkdirAll(filepath.Join(iCloudRoot, "CloudDocs"), 0o755); err != nil {
		t.Fatal(err)
	}

	ignore := map[string]struct{}{"Library": {}, "node_modules": {}}
	scopes := spotlightQueryScopes([]string{root, iCloudRoot}, ignore)
	want := map[string]bool{
		filepath.Join(root, "Documents"):       true,
		filepath.Join(root, "projects"):        true,
		filepath.Join(iCloudRoot, "CloudDocs"): true,
	}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %d allowed directories", scopes, len(want))
	}
	for _, scope := range scopes {
		if !want[scope] {
			t.Fatalf("unexpected scope %q (all scopes: %v)", scope, scopes)
		}
	}
}
