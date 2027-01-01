package mainwin

import (
	"fmt"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
)

func BenchmarkSortEntries10k(b *testing.B) {
	app := &App{
		chromePlatform: "darwin",
		tr:             i18n.New(i18n.LangZH),
		appNames:       newAppNameCache(defaultAppNameCacheCap, nil),
	}
	defer app.appNames.Close()
	base := make([]provider.Entry, 10000)
	for i := range base {
		base[i] = provider.Entry{
			HostID: provider.LocalHostID,
			Path:   fmt.Sprintf("/tmp/file_%05d.txt", 10000-i),
			Name:   fmt.Sprintf("File_%05d.txt", 10000-i),
		}
	}
	buf := make([]provider.Entry, len(base))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(buf, base)
		app.sortEntries(buf, SortName, false)
	}
}
