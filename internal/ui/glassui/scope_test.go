package glassui

import (
	"testing"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestScopeFollowsPaletteAndPreferences(t *testing.T) {
	prefs := ui.Preferences{ReduceMotion: true, ReduceTransparency: true}
	dark := Scope(theme.Dark, prefs)
	if !dark.Theme.Dark || dark.Theme.Accent != theme.Dark.TechBlue || dark.Theme.Text != theme.Dark.TextPrimary {
		t.Fatalf("dark scope does not follow Sonar's dark palette: %+v", dark.Theme)
	}
	if !dark.ReduceMotion || !dark.ReduceTransparency {
		t.Fatalf("preferences not forwarded: %+v", dark)
	}
	light := Scope(theme.Light, ui.Preferences{})
	if light.Theme.Dark || light.Theme.Accent != theme.Light.TechBlue {
		t.Fatalf("light scope does not follow Sonar's light palette: %+v", light.Theme)
	}
	if light.ReduceMotion || light.ReduceTransparency {
		t.Fatalf("unexpected preferences: %+v", light)
	}
}
