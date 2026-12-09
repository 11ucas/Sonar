package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
)

func TestPopupGlassMaterialAndInteractiveColors(t *testing.T) {
	for _, p := range []theme.Palette{theme.Light, theme.Dark} {
		t.Run(p.Name, func(t *testing.T) {
			mat := popupGlassMaterial(p)
			if mat.Style != glass.Regular {
				t.Fatalf("popup glass style = %v, want regular", mat.Style)
			}
			if mat.Clarity != 0.3 {
				t.Fatalf("popup glass clarity = %v, want 0.3", mat.Clarity)
			}
			if mat.Tint.A == 0 || mat.Tint.A == 255 {
				t.Fatalf("popup glass tint alpha = %d, want translucent tint", mat.Tint.A)
			}

			hover := popupHoverBackground(p)
			selected := popupSelectedBackground(p)
			if hover.A == 0 || hover.A == 255 {
				t.Fatalf("popup hover alpha = %d, want translucent", hover.A)
			}
			if selected.A == 0 || selected.A == 255 {
				t.Fatalf("popup selected alpha = %d, want translucent", selected.A)
			}
			if hover.A >= selected.A {
				t.Fatalf("popup hover alpha %d should be lighter than selected alpha %d", hover.A, selected.A)
			}
			if border := popupGlassBorder(p); border.A == 0 || border.A == 255 {
				t.Fatalf("popup border alpha = %d, want translucent", border.A)
			}
		})
	}
}
