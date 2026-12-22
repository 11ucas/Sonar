package mainwin

import (
	"context"
	"path"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
)

type androidMediaTestProvider struct {
	stubRemoteProvider
	favorites []provider.Favorite
}

func (p *androidMediaTestProvider) Capabilities() provider.Capabilities {
	caps := p.stubRemoteProvider.Capabilities()
	caps.AndroidShare = true
	caps.SafeMutations = true
	return caps
}

func (p *androidMediaTestProvider) HostOS() string { return "" }

func (p *androidMediaTestProvider) HostFavorites() ([]provider.Favorite, bool) {
	return append([]provider.Favorite(nil), p.favorites...), true
}

func (p *androidMediaTestProvider) IsReadOnlyPath(raw string) bool {
	clean := path.Clean(raw)
	for _, fav := range p.favorites {
		if !fav.ReadOnly {
			continue
		}
		base := path.Clean(fav.Path)
		if clean == base || strings.HasPrefix(clean, base+"/") {
			return true
		}
	}
	return false
}

func (p *androidMediaTestProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return []provider.Entry{
		{HostID: p.id, Path: "/Photos", Name: "Photos", IsDir: true},
		{HostID: p.id, Path: "/Shared", Name: "Shared", IsDir: true},
	}, nil
}

func TestAndroidMediaFavoritesAreAdvertisedAndReadOnly(t *testing.T) {
	cfg := config.Default()
	cfg.Language = i18n.LangZH
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	phone := &androidMediaTestProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "phone-media",
			name:    "Phone",
			kind:    "daemon",
			homeDir: "/",
			online:  true,
		},
		favorites: []provider.Favorite{
			{Kind: "home", Path: "/"},
			{Kind: "photos", Path: "/Photos", ReadOnly: true},
			{Kind: "videos", Path: "/Videos", ReadOnly: true},
			{Kind: "audio", Path: "/Audio", ReadOnly: true},
		},
	}
	eng.Registry.Register(phone)

	app := NewApp(eng, t.TempDir())
	defer app.Close()

	favorites, _ := app.favoritesForHost(phone.id)
	if len(favorites) != 4 {
		t.Fatalf("favorites = %+v, want 4 entries", favorites)
	}
	for i, want := range []struct{ kind, label string }{
		{"home", "主目录"},
		{"photos", "照片"},
		{"videos", "视频"},
		{"audio", "音频"},
	} {
		if favorites[i].Kind != want.kind || favorites[i].ReadOnly != (i > 0) {
			t.Fatalf("favorite[%d] = %+v", i, favorites[i])
		}
		if got := app.favoriteDisplayLabelForHost(phone.id, favorites[i]); got != want.label {
			t.Fatalf("favorite[%d] label = %q, want %q", i, got, want.label)
		}
	}

	if !app.isReadOnlyPathForHost(phone.id, "/Photos") || !app.isReadOnlyPathForHost(phone.id, "/Photos/DCIM/Camera") {
		t.Fatal("media paths must be read-only")
	}
	if app.isReadOnlyPathForHost(phone.id, "/PhotosArchive") || app.isReadOnlyPathForHost(phone.id, "/Shared/a.jpg") {
		t.Fatal("non-media paths must stay writable")
	}
	if got := app.favoriteLabelForHostPath(phone.id, "/Photos"); got != "照片" {
		t.Fatalf("favoriteLabelForHostPath(/Photos) = %q, want 照片", got)
	}
	if got := app.entryDisplayName(provider.Entry{HostID: phone.id, Path: "/Photos", Name: "Photos", IsDir: true}); got != "照片" {
		t.Fatalf("entryDisplayName(/Photos) = %q, want 照片", got)
	}
	if got := app.tabDisplayTitle(&Tab{HostID: phone.id, Dir: "/Photos"}); got != "照片" {
		t.Fatalf("tabDisplayTitle(/Photos) = %q, want 照片", got)
	}
}
