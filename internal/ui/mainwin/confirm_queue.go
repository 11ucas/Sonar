package mainwin

import (
	"context"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// confirmRequest is one in-app confirmation. Background callers wait on
// result through confirmWaitContext; UI callers register onDone instead so
// the UI thread never blocks on itself.
type confirmRequest struct {
	title         string
	message       string
	detail        string
	fields        []confirmField
	action        string
	middle        string
	onMiddle      func()
	cancel        string
	destructive   bool
	hostKey       bool
	hostKeyKey    string
	illustration  func(*ui.Context)
	field         *confirmFieldSpec
	onSubmitField func() bool
	// manualResolve means onSubmitField drives the dialog lifetime (for
	// example an async SSH retry) and viewConfirmPanel must not resolve it.
	manualResolve bool

	result chan bool
	onDone func(bool)

	resolved bool // guarded by App.confirmMu
	focused  bool // UI thread only
}

// confirmField is a labelled value rendered in a monospace detail block.
type confirmField struct {
	Label string
	Value string
}

// confirmFieldSpec renders an interactive input inside a confirmation, used
// by the SSH private-key passphrase prompt.
type confirmFieldSpec struct {
	label       string
	placeholder string
	password    bool
	checkbox    string
	value       *string
	persist     *bool
	error       *string
	focus       *bool
	busy        *bool
}

// confirmWaitContext queues req and blocks the calling goroutine until the
// user answers or ctx is canceled. It must not be called on the UI thread.
func (a *App) confirmWaitContext(ctx context.Context, req *confirmRequest) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil || ctx.Err() != nil {
		return false
	}
	req.result = make(chan bool, 1)
	if !a.enqueueConfirm(req) {
		return false
	}
	select {
	case confirmed := <-req.result:
		return confirmed
	case <-ctx.Done():
		a.dropConfirm(req)
		return false
	}
}

// confirmThen queues req and calls onDone on the UI thread with the answer.
func (a *App) confirmThen(req *confirmRequest, onDone func(bool)) {
	if req == nil {
		if onDone != nil {
			onDone(false)
		}
		return
	}
	req.onDone = onDone
	if !a.enqueueConfirm(req) && onDone != nil {
		onDone(false)
	}
}

// showNotice queues an informational dialog with a single OK action. It never
// blocks and is used for clear degradation messages (for example pasting OS
// files into a remote/object-storage view).
func (a *App) showNotice(title, message string) {
	a.confirmThen(&confirmRequest{
		title:   title,
		message: message,
		action:  a.t("dialog.ok"),
	}, nil)
}

func (a *App) enqueueConfirm(req *confirmRequest) bool {
	a.confirmMu.Lock()
	if a.confirmClosed {
		a.confirmMu.Unlock()
		return false
	}
	a.confirmQueue = append(a.confirmQueue, req)
	win := a.win
	a.confirmMu.Unlock()
	if win != nil {
		win.Invalidate()
	}
	return true
}

func (a *App) currentConfirm() *confirmRequest {
	a.confirmMu.Lock()
	defer a.confirmMu.Unlock()
	if len(a.confirmQueue) == 0 {
		return nil
	}
	return a.confirmQueue[0]
}

func (a *App) hasConfirmRequests() bool {
	a.confirmMu.Lock()
	defer a.confirmMu.Unlock()
	return len(a.confirmQueue) > 0
}

func (a *App) hasHostKeyConfirmRequest() bool {
	a.confirmMu.Lock()
	defer a.confirmMu.Unlock()
	for _, req := range a.confirmQueue {
		if req != nil && req.hostKey {
			return true
		}
	}
	return false
}

// reuseHostKeyConfirm returns the pending confirmation for the same host-key
// challenge, if one exists. Reconnect paths can race while a dialog is open;
// attaching to the existing request avoids duplicate prompts.
func (a *App) reuseHostKeyConfirm(req *confirmRequest) bool {
	if req == nil || req.hostKeyKey == "" {
		return false
	}
	a.confirmMu.Lock()
	defer a.confirmMu.Unlock()
	if a.confirmClosed {
		return false
	}
	for _, pending := range a.confirmQueue {
		if pending == nil || pending.resolved || pending.hostKeyKey != req.hostKeyKey {
			continue
		}
		prev := pending.onDone
		pending.onDone = func(confirmed bool) {
			if prev != nil {
				prev(confirmed)
			}
			if confirmed && req.onDone != nil {
				req.onDone(true)
			}
		}
		return true
	}
	return false
}

func (a *App) resolveConfirm(req *confirmRequest, confirmed bool) {
	if req == nil {
		return
	}
	a.confirmMu.Lock()
	if req.resolved {
		a.confirmMu.Unlock()
		return
	}
	req.resolved = true
	a.removeConfirmLocked(req)
	closed := a.confirmClosed
	win := a.win
	a.confirmMu.Unlock()
	if closed {
		return
	}
	if req.result != nil {
		req.result <- confirmed
	}
	if req.onDone != nil {
		req.onDone(confirmed)
	}
	if win != nil {
		win.Invalidate()
	}
}

func (a *App) dropConfirm(req *confirmRequest) {
	if req == nil {
		return
	}
	a.confirmMu.Lock()
	if req.resolved {
		a.confirmMu.Unlock()
		return
	}
	req.resolved = true
	a.removeConfirmLocked(req)
	win := a.win
	a.confirmMu.Unlock()
	if win != nil {
		win.Invalidate()
	}
}

func (a *App) removeConfirmLocked(req *confirmRequest) {
	for i, pending := range a.confirmQueue {
		if pending != req {
			continue
		}
		a.confirmQueue = append(a.confirmQueue[:i], a.confirmQueue[i+1:]...)
		return
	}
}

// cancelAllConfirmRequests unblocks every pending confirmation as canceled.
// Closing the window must never leave a worker waiting on UI that is gone.
func (a *App) cancelAllConfirmRequests() {
	a.confirmMu.Lock()
	a.confirmClosed = true
	pending := a.confirmQueue
	a.confirmQueue = nil
	for _, req := range pending {
		req.resolved = true
	}
	a.confirmMu.Unlock()
	for _, req := range pending {
		if req.result != nil {
			select {
			case req.result <- false:
			default:
			}
		}
		if req.onDone != nil {
			req.onDone(false)
		}
	}
}

func (a *App) viewConfirmModal(c *ui.Context) {
	req := a.currentConfirm()
	if req == nil {
		a.confirmDialogOpen = false
		return
	}
	a.confirmDialogOpen = true
	if a.viewModalWithOptions(c, "modal:confirm", &a.confirmDialogOpen, false, modalOptions{
		dismissOnBackdrop: false,
	}, func() {
		a.viewConfirmPanel(c, req)
	}) {
		a.resolveConfirm(req, false)
	}
}

func (a *App) viewConfirmPanel(c *ui.Context, req *confirmRequest) {
	p := a.palette
	accent := p.TechBlue
	actionKind := glassControlAccent
	icon := theme.IconInfo
	if req.destructive {
		accent = p.AccentDanger
		actionKind = glassControlDanger
		icon = theme.IconTrash
	}

	ui.Column(c).Width(460).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(accent.Alpha(0.14)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(17, 17).TextColor(accent)
			})
			ui.Text(c, req.title).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
		})

		if req.illustration != nil {
			req.illustration(c)
		}

		ui.Text(c, req.message).FontSize(12.5).TextColor(p.TextSecondary)
		a.viewConfirmField(c, req.field)

		if len(req.fields) > 0 || req.detail != "" {
			ui.Scroll(c).FillWidth().MaxHeight(180).Children(func() {
				ui.Box(c).FillWidth().Padding(8, 10).Radius(7).
					Background(p.BgInput).Border(1, p.BorderSubtle).Children(func() {
					if len(req.fields) == 0 {
						ui.Text(c, req.detail).Font("DejaVu Sans Mono").FontSize(11).
							TextColor(p.TextMuted)
						return
					}
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						for _, field := range req.fields {
							ui.Column(c).FillWidth().Gap(1).Children(func() {
								ui.Text(c, field.Label).FontSize(10).FontWeight(600).
									TextColor(p.TextMuted)
								ui.Text(c, field.Value).Font("DejaVu Sans Mono").FontSize(11).
									TextColor(accent).Selectable()
							})
						}
					})
				})
			})
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelClicked := false
			if req.cancel != "" {
				cancelBtn := a.glassActionButton(c, "confirm:cancel", req.cancel, glassControlNeutral)
				if !req.focused && req.field == nil {
					cancelBtn.AutoFocus()
				}
				cancelClicked = cancelBtn.Clicked()
			}
			middleClicked := false
			if req.middle != "" {
				middleClicked = a.glassActionButton(c, "confirm:middle", req.middle, glassControlNeutral).Clicked()
			}

			actionBtn := a.glassActionButton(c, "confirm:action", req.action, actionKind)

			switch {
			case actionBtn.Clicked():
				if req.manualResolve {
					_ = req.onSubmitField()
				} else if req.onSubmitField == nil || req.onSubmitField() {
					a.resolveConfirm(req, true)
				}
			case middleClicked:
				a.resolveConfirm(req, false)
				if req.onMiddle != nil {
					req.onMiddle()
				}
			case cancelClicked:
				a.resolveConfirm(req, false)
			case req.onSubmitField != nil && c.Shortcut(0, ui.KeyEnter):
				_ = req.onSubmitField()
			case req.onSubmitField == nil && c.Shortcut(0, ui.KeyEnter):
				a.resolveConfirm(req, false)
			}
		})
	})
	req.focused = true
}

func (a *App) viewConfirmField(c *ui.Context, field *confirmFieldSpec) {
	if field == nil || field.value == nil {
		return
	}
	p := a.palette
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, field.label).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted)
		inputRow := ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
		inputRow.Children(func() {
			inp := a.styledTextInput(c.Key("confirm-field-input"), field.value).
				Placeholder(field.placeholder).Disabled(field.busy != nil && *field.busy)
			if field.password {
				inp.Password()
			}
			if field.focus != nil && *field.focus {
				inp.AutoFocus()
				*field.focus = false
			}
		})
		a.highlightFocusedInputFrame(inputRow)
		if field.checkbox != "" && field.persist != nil {
			a.viewModalCheckbox(c, "confirm-field-persist", field.checkbox, "", field.persist)
		}
		if field.error != nil && *field.error != "" {
			ui.Text(c, *field.error).FontSize(11.5).TextColor(p.AccentDanger)
		}
	})
}
