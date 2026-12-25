//go:build !darwin || ios

package spacehud

import "github.com/egoist/mygo"

func hudSupported() bool                                        { return false }
func readScreenMetrics() screenMetrics                          { return screenMetrics{} }
func pollFileDragState(string, func([]byte) bool) dragPollState { return dragPollState{} }
func performHaptic(hapticKind)                                  {}
func reduceMotionEnabled() bool                                 { return false }
func configureHUDWindow(win *mygo.Window)                       {}
func setHUDFrame(win *mygo.Window, r hudFrame)                  {}
