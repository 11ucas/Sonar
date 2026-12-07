//go:build !darwin || ios

package mainwin

func (a *App) maybeStartMacOSPromiseDrag(payload DragPayload, entries []promisedDragEntry) bool {
	return false
}
