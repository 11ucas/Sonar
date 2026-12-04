package mainwin

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

// SetShortcutCaptureHandler installs the host hook used to suspend app-menu and
// global-hotkey handling while a shortcut is being recorded.
func (a *App) SetShortcutCaptureHandler(fn func(bool)) {
	a.onShortcutCapture = fn
}

// SetGlobalShortcutHandler installs the host hook that re-registers the OS-wide
// Quick Jump hotkey. Returning an error rolls the change back.
func (a *App) SetGlobalShortcutHandler(fn func(string) error) {
	a.onGlobalShortcutChange = fn
}

// ShortcutAccelerator returns the portable accelerator of an action's primary
// binding, for native menus and tray items.
func (a *App) ShortcutAccelerator(actionID string) string {
	if a.keymap == nil {
		return ""
	}
	return a.keymap.Accelerator(actionID)
}

// ShortcutDisplay returns the platform-formatted key text of an action.
func (a *App) ShortcutDisplay(actionID string) string {
	if a.keymap == nil {
		return ""
	}
	return a.keymap.Display(actionID, runtime.GOOS)
}

func (a *App) shortcut(c *ui.Context, actionID string) bool {
	return a.shortcutFiltered(c, actionID, nil)
}

func (a *App) shortcutFiltered(c *ui.Context, actionID string, match func(shortcut.Binding) bool) bool {
	if a.keymap == nil {
		return false
	}
	handled := false
	for _, b := range a.keymap.Bindings(actionID) {
		if b.IsZero() {
			continue
		}
		if match != nil && !match(b) {
			continue
		}
		if c.Shortcut(b.UIMods(), b.Key) {
			handled = true
		}
	}
	return handled
}

func (a *App) shortcutWithoutPlainSpace(c *ui.Context, actionID string) bool {
	return a.shortcutFiltered(c, actionID, func(b shortcut.Binding) bool {
		return !(b.UIMods() == 0 && b.Key == ui.KeySpace)
	})
}

func (a *App) shortcutPlainSpace(c *ui.Context, actionID string) bool {
	return a.shortcutFiltered(c, actionID, func(b shortcut.Binding) bool {
		return b.UIMods() == 0 && b.Key == ui.KeySpace
	})
}

func (a *App) menuShortcut(item *ui.MenuItem, actionID string) *ui.MenuItem {
	if a.keymap == nil {
		return item
	}
	if b, ok := a.keymap.Primary(actionID); ok {
		return item.Shortcut(b.UIMods(), b.Key)
	}
	return item
}

func (a *App) refreshShortcutKeymap() {
	a.keymap = shortcut.NewKeymap(a.eng.Config.Shortcuts, a.eng.Config.GlobalShortcut)
}

func cloneShortcuts(in map[string][]string) map[string][]string {
	if in == nil {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func (a *App) shortcutSlots(actionID string) []string {
	if a.keymap == nil {
		return nil
	}
	bindings := a.keymap.Bindings(actionID)
	out := make([]string, len(bindings))
	for i, b := range bindings {
		out[i] = b.String()
	}
	return out
}

func (a *App) setShortcutSlot(actionID string, slot int, binding shortcut.Binding) error {
	if a.keymap == nil {
		return shortcut.ErrInvalidChord
	}
	if err := a.keymap.Validate(actionID, slot, binding); err != nil {
		return err
	}
	slots := a.shortcutSlots(actionID)
	if slot < 0 || slot >= len(slots) {
		return shortcut.ErrInvalidChord
	}
	slots[slot] = binding.String()

	if actionID == shortcut.ActionGlobalQuickJump {
		next := binding.String()
		if a.onGlobalShortcutChange != nil {
			if err := a.onGlobalShortcutChange(next); err != nil {
				return fmt.Errorf("%w: %v", errShortcutUnavailable, err)
			}
		}
		a.eng.Config.GlobalShortcut = next
	}
	a.storeShortcutSlots(actionID, slots)
	a.refreshShortcutKeymap()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return nil
}

func (a *App) clearShortcutSlot(actionID string, slot int) error {
	return a.setShortcutSlot(actionID, slot, shortcut.Binding{})
}

func (a *App) storeShortcutSlots(actionID string, slots []string) {
	if a.eng.Config.Shortcuts == nil {
		a.eng.Config.Shortcuts = map[string][]string{}
	}
	defaults := shortcut.DefaultSlots(actionID)
	if sameSlots(slots, defaults) {
		delete(a.eng.Config.Shortcuts, actionID)
		return
	}
	a.eng.Config.Shortcuts[actionID] = append([]string(nil), slots...)
}

func sameSlots(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		left, leftErr := shortcut.Parse(a[i])
		right, rightErr := shortcut.Parse(b[i])
		if leftErr == nil && rightErr == nil {
			if !left.Equal(right) {
				return false
			}
			continue
		}
		if strings.TrimSpace(a[i]) != strings.TrimSpace(b[i]) {
			return false
		}
	}
	return true
}

func (a *App) resetShortcutAction(actionID string) error {
	a.stopShortcutCapture()
	if actionID == shortcut.ActionGlobalQuickJump {
		def := shortcut.DefaultGlobalShortcut()
		if a.onGlobalShortcutChange != nil {
			if err := a.onGlobalShortcutChange(def); err != nil {
				return fmt.Errorf("%w: %v", errShortcutUnavailable, err)
			}
		}
		a.eng.Config.GlobalShortcut = def
	}
	if a.eng.Config.Shortcuts != nil {
		delete(a.eng.Config.Shortcuts, actionID)
	}
	a.refreshShortcutKeymap()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return nil
}

func (a *App) resetAllShortcuts() error {
	a.stopShortcutCapture()
	def := shortcut.DefaultGlobalShortcut()
	if a.onGlobalShortcutChange != nil {
		if err := a.onGlobalShortcutChange(def); err != nil {
			return fmt.Errorf("%w: %v", errShortcutUnavailable, err)
		}
	}
	if a.eng.Config.Shortcuts != nil {
		for _, action := range shortcut.Actions {
			delete(a.eng.Config.Shortcuts, action.ID)
		}
	}
	a.eng.Config.GlobalShortcut = def
	a.refreshShortcutKeymap()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return nil
}

func (a *App) beginShortcutRecording(actionID string, slot int) {
	if a.shortcutRecordingAction != "" {
		a.stopShortcutCapture()
	}
	a.shortcutRecordingAction = actionID
	a.shortcutRecordingSlot = slot
	a.shortcutErr = nil
	a.shortcutErrAction = ""
	a.shortcutErrSlot = -1
	a.shortcutPageErr = nil
	if a.onShortcutCapture != nil {
		a.onShortcutCapture(true)
	}
}

func (a *App) stopShortcutCapture() {
	if a.shortcutRecordingAction == "" {
		return
	}
	a.shortcutRecordingAction = ""
	a.shortcutRecordingSlot = -1
	if a.onShortcutCapture != nil {
		a.onShortcutCapture(false)
	}
}

func (a *App) cancelShortcutRecording() {
	a.stopShortcutCapture()
}

func (a *App) handleShortcutCaptureInput(ev ui.InputEvent) bool {
	if a.shortcutRecordingAction == "" {
		return false
	}
	if ev.Kind != ui.InputKeyDown {
		return true
	}
	if ev.Key == ui.KeyUnknown {
		return true
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 {
		a.cancelShortcutRecording()
		return true
	}

	actionID, slot := a.shortcutRecordingAction, a.shortcutRecordingSlot
	a.stopShortcutCapture()
	binding := shortcut.FromUI(ev.Mods, ev.Key)
	if err := a.setShortcutSlot(actionID, slot, binding); err != nil {
		a.shortcutErr = err
		a.shortcutErrAction = actionID
		a.shortcutErrSlot = slot
		return true
	}
	a.shortcutErr = nil
	a.shortcutErrAction = ""
	a.shortcutErrSlot = -1
	a.statusNote = a.t("note.shortcut_saved")
	return true
}

var errShortcutUnavailable = errors.New("shortcut unavailable")

func (a *App) shortcutErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	var conflict *shortcut.ConflictError
	switch {
	case errors.Is(err, shortcut.ErrReservedShortcut):
		return a.t("settings.shortcuts_reserved")
	case errors.Is(err, shortcut.ErrInvalidChord):
		return a.t("settings.shortcuts_invalid")
	case errors.As(err, &conflict):
		label := conflict.ActionID
		if action, ok := shortcut.ActionByID(conflict.ActionID); ok {
			label = a.t(action.LabelKey)
		}
		return a.tf("settings.shortcuts_conflict", label)
	case errors.Is(err, errShortcutUnavailable):
		return a.t("settings.shortcuts_unavailable")
	default:
		return a.t("settings.shortcuts_unavailable")
	}
}

func (a *App) shortcutHasCustomizations() bool {
	for _, action := range shortcut.Actions {
		if a.shortcutActionCustomized(action.ID) {
			return true
		}
	}
	return false
}

func (a *App) shortcutActionCustomized(actionID string) bool {
	if shortcut.IsCustomized(a.eng.Config.Shortcuts, actionID) {
		return true
	}
	if actionID != shortcut.ActionGlobalQuickJump {
		return false
	}
	effective := strings.TrimSpace(a.eng.Config.GlobalShortcut)
	if a.keymap != nil {
		effective = a.keymap.Accelerator(actionID)
	}
	return !sameSlots([]string{effective}, []string{shortcut.DefaultGlobalShortcut()})
}
