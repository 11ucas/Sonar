package mainwin

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	sonarDragFormat    mygotransfer.Format = "application/x-sonar-entries"
	smallOSDragMaxSize int64               = 10 << 20 // 10 MiB threshold for Linux/Windows sync OS drag staging
)

// promisedDragEntry carries minimal entry metadata needed for macOS NSFilePromiseProvider.
type promisedDragEntry struct {
	HostID provider.HostID
	Path   string
	Name   string
	IsDir  bool
	Size   int64
}

func (a *App) dragEntriesFor(t *Tab, ent provider.Entry, idx int) []promisedDragEntry {
	if t.isPathSelected(ent.Path, idx) && len(t.SelectedSet) > 1 {
		ents := a.selectedEntries(t)
		out := make([]promisedDragEntry, 0, len(ents))
		for _, e := range ents {
			out = append(out, promisedDragEntry{
				HostID: e.HostID,
				Path:   e.Path,
				Name:   e.Name,
				IsDir:  e.IsDir,
				Size:   e.Size,
			})
		}
		return out
	}
	return []promisedDragEntry{{
		HostID: ent.HostID,
		Path:   ent.Path,
		Name:   ent.Name,
		IsDir:  ent.IsDir,
		Size:   ent.Size,
	}}
}

func encodeSonarDragPayload(p DragPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func decodeSonarDragData(d mygotransfer.Data) (DragPayload, bool) {
	b, err := d.Read(sonarDragFormat)
	if err != nil || len(b) == 0 {
		return DragPayload{}, false
	}
	var p DragPayload
	if err := json.Unmarshal(b, &p); err != nil || len(p.Paths) == 0 || p.HostID == "" {
		return DragPayload{}, false
	}
	return p, true
}

// attachEntryDrag attaches both in-window Drag and cross-window / OS native DragDataFrom.
func (a *App) attachEntryDrag(el ui.Element, t *Tab, ent provider.Entry, idx int) ui.Element {
	if t != nil && t.recentView() {
		return el
	}
	payload := a.dragPayloadFor(t, ent, idx)
	el.Drag(payload)

	// Native cross-window / OS drag requires a live OS window; skip in headless ui.NewTester frames
	// so pure-Go pointer-drag tests exercise ui.Drag[DragPayload] directly.
	if a.win == nil {
		return el
	}

	// On macOS, when dragging remote entries out of the window bounds, hand off to native
	// NSFilePromiseProvider so Finder/Desktop receives true async file promises.
	if runtime.GOOS == "darwin" && ent.HostID != provider.LocalHostID && el.Dragging() {
		entries := a.dragEntriesFor(t, ent, idx)
		if a.maybeStartMacOSPromiseDrag(payload, entries) {
			return el
		}
	}

	opts := mygotransfer.DragOptions{
		Operations: mygotransfer.Copy,
	}
	if ent.HostID != provider.LocalHostID {
		dragPayload := payload
		opts.Done = func(r mygotransfer.Result) {
			// On Linux/Windows (or when Finder did not accept a custom format), if the user
			// released outside the window without pressing Escape, prompt for a local folder.
			if r.Operation == mygotransfer.None && r.Canceled && !r.Escaped && r.Err == nil {
				if !a.pointInsideWindow(r.Point.X, r.Point.Y) {
					a.startDownloadToLocal(dragPayload.HostID, dragPayload.Paths)
				}
			}
		}
	}

	el.DragDataFrom(func() mygotransfer.Data {
		p := a.dragPayloadFor(t, ent, idx)
		if p.HostID == provider.LocalHostID {
			if fd, err := mygotransfer.FileData(p.Paths...); err == nil {
				// Combine Sonar payload item + native file URLs so both Sonar remote windows and OS apps work.
				items := fd.Items()
				sonarItem := mygotransfer.NewItem(mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(p)))
				return mygotransfer.New(append([]mygotransfer.Item{sonarItem}, items...)...)
			}
			return mygotransfer.New(mygotransfer.NewItem(mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(p))))
		}

		// Remote entries: always advertise sonarDragFormat for instant cross-window Sonar-to-Sonar drag.
		reps := []mygotransfer.Representation{
			mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(p)),
		}
		// On non-macOS platforms, allow lazy local staging for a single small remote file (<= 10 MiB).
		entries := a.dragEntriesFor(t, ent, idx)
		if runtime.GOOS != "darwin" && len(entries) == 1 && !entries[0].IsDir && entries[0].Size >= 0 && entries[0].Size <= smallOSDragMaxSize {
			single := entries[0]
			reps = append(reps, mygotransfer.Lazy(mygotransfer.FileList, func() ([]byte, error) {
				staged, err := a.stageSmallRemoteFileForOSDrag(single)
				if err != nil {
					return nil, err
				}
				fd, err := mygotransfer.FileData(staged)
				if err != nil {
					return nil, err
				}
				return fd.Read(mygotransfer.FileList)
			}))
		}
		return mygotransfer.New(mygotransfer.NewItem(reps...))
	}, opts)

	return el
}

func (a *App) pointInsideWindow(screenX, screenY int) bool {
	if a.win == nil {
		return false
	}
	wx, wy := a.win.Position()
	ww, wh := a.win.Size()
	if ww <= 0 || wh <= 0 {
		return false
	}
	return screenX >= wx && screenX <= wx+ww && screenY >= wy && screenY <= wy+wh
}

func (a *App) stageSmallRemoteFileForOSDrag(ent promisedDragEntry) (string, error) {
	if a.eng == nil || a.eng.Registry == nil {
		return "", os.ErrNotExist
	}
	prov, ok := a.eng.Registry.Get(ent.HostID)
	if !ok {
		return "", os.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rc, _, err := prov.OpenRead(ctx, ent.Path, provider.ReadRange{})
	if err != nil {
		return "", err
	}
	defer rc.Close()

	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "sonar", "drag-stage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, ent.Name)
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, io.LimitReader(rc, smallOSDragMaxSize+1)); err != nil {
		_ = f.Close()
		_ = os.Remove(dst)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return dst, nil
}

// handleCrossWindowDataDrop processes a native DropData carrying sonarDragFormat or FileList.
func (a *App) handleCrossWindowDataDrop(drop mygotransfer.Drop, dstHost provider.HostID, dstDir string) bool {
	if payload, ok := decodeSonarDragData(drop.Data); ok {
		a.handleDropToDir(payload, dstHost, dstDir)
		return true
	}
	if files, err := drop.Data.Files(); err == nil && len(files) > 0 {
		a.handleExternalOSDropToDir(dstHost, dstDir, files)
		return true
	}
	return false
}

// attachDirDropWithSplit combines attachDirDrop with directory-pane edge-hover folder split support.
func (a *App) attachDirDropWithSplit(c *ui.Context, el ui.Element, dstHost provider.HostID, dstDir string, dragState *dirPaneDragState, setPending func(func())) bool {
	if dstDir == "" {
		return false
	}
	hovered := false
	if payload, over := ui.DragOver[DragPayload](el); over {
		a.observeFolderDragOver(c, dragState, payload)
		if dragState == nil || !dragState.folderReady {
			hovered = true
		}
	}
	if _, over := ui.DataDragOver(el, mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}); over {
		hovered = true
	}
	if el.FileDragOver() {
		hovered = true
	}
	if payload, ok := ui.Drop[DragPayload](el); ok {
		p := payload
		if dragState != nil {
			if splitZone, splitOK := a.consumeFolderSplitDrop(dragState.pane.ID, p); splitOK {
				paneID := dragState.pane.ID
				setPending(func() {
					a.handleDropFolderToSplitPane(p, paneID, splitZone)
				})
			} else {
				setPending(func() {
					a.handleDropToDir(p, dstHost, dstDir)
				})
			}
		} else {
			setPending(func() {
				a.handleDropToDir(p, dstHost, dstDir)
			})
		}
	}
	if drop, ok := ui.DropData(el, mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}); ok {
		d := drop
		setPending(func() {
			a.handleCrossWindowDataDrop(d, dstHost, dstDir)
		})
	}
	if extFiles := el.DroppedFiles(); len(extFiles) > 0 {
		files := append([]string(nil), extFiles...)
		setPending(func() {
			a.handleExternalOSDropToDir(dstHost, dstDir, files)
		})
	}
	return hovered
}

// attachDirDrop accepts in-window DragPayload, cross-window Sonar data drag, and external OS files.
// Returns true if hovered by any valid drag, and schedules pending drop via setPending.
func (a *App) attachDirDrop(el ui.Element, dstHost provider.HostID, dstDir string, setPending func(func())) bool {
	if dstDir == "" {
		return false
	}
	hovered := false
	if _, over := ui.DragOver[DragPayload](el); over {
		hovered = true
	}
	if _, over := ui.DataDragOver(el, mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}); over {
		hovered = true
	}
	if el.FileDragOver() {
		hovered = true
	}
	if payload, ok := ui.Drop[DragPayload](el); ok {
		p := payload
		setPending(func() {
			a.handleDropToDir(p, dstHost, dstDir)
		})
	}
	if drop, ok := ui.DropData(el, mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}); ok {
		d := drop
		setPending(func() {
			a.handleCrossWindowDataDrop(d, dstHost, dstDir)
		})
	}
	if extFiles := el.DroppedFiles(); len(extFiles) > 0 {
		files := append([]string(nil), extFiles...)
		setPending(func() {
			a.handleExternalOSDropToDir(dstHost, dstDir, files)
		})
	}
	return hovered
}

// handlePromiseSessionDrop is invoked by macOS NSFilePromiseProvider when Finder/Desktop
// accepts a promised remote drop into destDir.
func (a *App) handlePromiseSessionDrop(srcHost provider.HostID, srcPaths []string, destDir string, done func(error)) {
	if a.eng == nil || a.eng.Transfers == nil {
		if done != nil {
			done(os.ErrInvalid)
		}
		return
	}
	_, err := a.eng.Transfers.Enqueue(transfer.EnqueueRequest{
		SourceHostID:   srcHost,
		DestHostID:     provider.LocalHostID,
		SourcePaths:    srcPaths,
		DestDir:        destDir,
		ConflictPolicy: transfer.ConflictOverwrite, // Finder already handled destination name conflict
		OnComplete: func(tv transfer.TaskView) {
			if done == nil {
				return
			}
			if tv.Status == transfer.StatusCompleted {
				done(nil)
			} else if tv.ErrorMsg != "" {
				done(os.ErrInvalid)
			} else {
				done(context.Canceled)
			}
		},
	})
	if err != nil {
		if done != nil {
			done(err)
		}
		return
	}
	if srcHost != provider.LocalHostID {
		if a.win != nil {
			a.win.Update(func() {
				a.triggerTransferRipple(rippleDownload, ui.Point{}, false)
			})
		} else {
			a.triggerTransferRipple(rippleDownload, ui.Point{}, false)
		}
	}
}
