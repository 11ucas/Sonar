package mainwin

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

func TestLargeDirectoryLoadNotifiesHandler(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	const entryCount = 25_000
	entries := make([]provider.Entry, entryCount)
	for i := range entries {
		name := fmt.Sprintf("file_%05d.txt", i)
		entries[i] = provider.Entry{
			HostID: "nas-big",
			Path:   "/big/" + name,
			Name:   name,
		}
	}
	eng.Registry.Register(&stubRemoteProvider{
		id:      "nas-big",
		name:    "nas-big",
		kind:    "daemon",
		homeDir: "/",
		online:  true,
		entries: entries,
	})

	app := NewApp(eng, tmp)
	defer app.Close()

	var notified []int
	app.SetLargeDirectoryLoadHandler(func(count int) {
		notified = append(notified, count)
	})

	tab := app.curTab()
	app.loadDirInternal(tab, "nas-big", "/big", "")

	if len(notified) == 0 || notified[len(notified)-1] != entryCount {
		t.Fatalf("large directory notification = %v, want last count %d", notified, entryCount)
	}
	if tab.DirLoading || len(tab.Entries) != entryCount || len(tab.Filtered) != entryCount {
		t.Fatalf("directory load changed: loading=%v entries=%d filtered=%d",
			tab.DirLoading, len(tab.Entries), len(tab.Filtered))
	}
}
