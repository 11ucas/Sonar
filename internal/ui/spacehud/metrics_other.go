//go:build !darwin || ios

package spacehud

import "github.com/egoist/mygo"

func hudSupported() bool                  { return false }
func readScreenMetrics() screenMetrics    { return screenMetrics{BarHeight: 36} }
func configureHUDWindow(win *mygo.Window) {}

func setHUDFrame(win *mygo.Window, r mygo.Rectangle, screenY, screenH float32) {
	if win != nil {
		win.SetBounds(r)
	}
}
