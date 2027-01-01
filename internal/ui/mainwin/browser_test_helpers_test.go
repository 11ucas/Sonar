package mainwin

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func openOnboardingForTest(t *testing.T, app *App, tt *ui.Tester) *Tab {
	t.Helper()
	app.openNewTab()
	if tt != nil {
		tt.Frame()
	}
	return app.curTab()
}
