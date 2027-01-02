package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

// The directory tab strip moved from the top bar into the sidebar as vertically
// stacked rows. The old top-bar capsule open/close motion tests were tied to the
// removed horizontal strip and its top-bar tab snapshots.
func TestSidebarTabRowsStackVertically(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	second := app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(second, provider.LocalHostID, dirB, "")

	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()

	alpha, ok := tt.AccessByRole(ui.RoleButton, "alpha")
	if !ok {
		t.Fatal("expected alpha sidebar tab row")
	}
	beta, ok := tt.AccessByRole(ui.RoleButton, "beta")
	if !ok {
		t.Fatal("expected beta sidebar tab row")
	}
	if beta.Bounds.Y <= alpha.Bounds.Y+alpha.Bounds.H-1 {
		t.Fatalf("expected sidebar tabs stacked vertically: alpha=%+v beta=%+v", alpha.Bounds, beta.Bounds)
	}
	if diff := beta.Bounds.X - alpha.Bounds.X; diff < -1 || diff > 1 {
		t.Fatalf("expected aligned sidebar tab rows, x diff=%.1f", diff)
	}
}
