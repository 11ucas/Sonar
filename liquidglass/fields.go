package liquidglass

import (
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var (
	fieldSearchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="7" cy="7" r="4.2"/><path d="m10.2 10.2 3.3 3.3"/></svg>`))
	fieldCrossIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="m4 4 8 8M12 4l-8 8"/></svg>`))
	noticeInfoIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.8"/><path d="M8 7.2v3.6M8 4.9v.2"/></svg>`))
	fieldSendIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M8 13V3M4 7l4-4 4 4"/></svg>`))
)

// fieldFocusRing adds the glowing blue focus ring overlay to a glass field
// capsule while input is focused. It must be called last inside the field's
// Children so the ring paints above the field's content.
func fieldFocusRing(c *ui.Context, input ui.Element, scope GlassScope, focusColor ui.Color) {
	if focusColor.A == 0 {
		focusColor = ui.Hex("#007AFF")
	}
	glowTarget := float32(0)
	if input.Focused() {
		glowTarget = 1
	}
	ring := ui.Box(c).Absolute().Fill().PassThrough()
	glow := glowTarget
	if motionEnabled(scope) {
		glow = ring.AnimateTo("focus-ring", glowTarget, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
	}
	if glow <= 0.001 {
		return
	}
	ring.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Stroke(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2},
			focusColor.Alpha(0.20*glow), r.H/2+1, 7)
		p.Stroke(r, focusColor.Alpha(0.60*glow), r.H/2, 3.4)
		p.Stroke(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2},
			focusColor.Alpha(0.95*glow), r.H/2-1, 1.6)
	})
}

// SearchFieldOptions configures a SearchField.
type SearchFieldOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the field; zero uses "Search".
	Label string
	// Placeholder is shown while the field is empty.
	Placeholder string
	// Width sets the field width; zero lets the layout decide.
	Width float32
	// Disabled disables text entry and hides the clear button.
	Disabled bool
	// AutoFocus focuses the input on the first frame it is shown.
	AutoFocus bool
	// OnChange runs after the text changes.
	OnChange func(string)
	// OnSubmit runs when Return is pressed in the field.
	OnSubmit func(string)
	// FocusColor colors the glowing capsule ring shown while the input is
	// focused; zero uses #007AFF.
	FocusColor ui.Color
}

// SearchField returns a glass search pill: a magnifier icon, a search text
// input and a clear button that appears while there is text. Escape clears
// the field when it has focus.
func SearchField(c *ui.Context, value *string, options ...SearchFieldOptions) ui.Element {
	var opts SearchFieldOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	label := opts.Label
	if label == "" {
		label = "Search"
	}
	placeholder := opts.Placeholder
	if placeholder == "" {
		placeholder = label
	}
	focusColor := opts.FocusColor
	if focusColor.A == 0 {
		focusColor = ui.Hex("#007AFF")
	}
	root := ui.Row(c).Height(controlH).Radius(style.Radius).Padding(0, 10).Gap(6).
		AlignItems(ui.Center).Border(1, t.Border.Alpha(0.7)).
		Material(glassMaterial(scope, style, false))
	if opts.Width > 0 {
		root.Width(opts.Width)
	}
	autoFocused := ui.Local(root, "auto-focused", func() bool { return false })
	root.Children(func() {
		ui.Icon(c, fieldSearchIcon).Size(14, 14).TextColor(t.TextMuted)
		input := ui.TextInputBase(c, value).Grow(1).Height(22).
			Label(label).Placeholder(placeholder).FontSize(13).
			TextColor(t.Text).PlaceholderColor(t.TextMuted)
		if opts.Disabled {
			input.Disabled(true)
		}
		if opts.AutoFocus && !*autoFocused {
			input.Focus(ui.FocusOptions{PreventScroll: true})
			*autoFocused = true
		}
		input.OnChange(func() {
			if opts.OnChange != nil {
				opts.OnChange(*value)
			}
		})
		if input.Submitted() && opts.OnSubmit != nil {
			opts.OnSubmit(*value)
		}
		input.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape && *value != "" {
				*value = ""
				if opts.OnChange != nil {
					opts.OnChange("")
				}
				return true
			}
			return false
		})
		if *value != "" && !opts.Disabled {
			clear := ui.ButtonBase(c).Label("Clear search").Size(22, 22).Radius(11).
				AlignItems(ui.Center).Justify(ui.Center)
			clear.AnimatePose(poseFor(scope, clear.Pressed(), clear.Hovered(), 0.9, 1.06), spring(scope))
			clear.Children(func() {
				ui.Icon(c, fieldCrossIcon).Size(13, 13).TextColor(t.TextMuted)
				pointerGlow(c, clear, scope, 11)
			})
			if clear.Clicked() {
				*value = ""
				if opts.OnChange != nil {
					opts.OnChange("")
				}
			}
		}
		fieldFocusRing(c, input, scope, focusColor)
	})
	return root
}

// TextFieldOptions configures a TextField.
type TextFieldOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the field; zero uses "Text".
	Label string
	// Placeholder is shown while the field is empty.
	Placeholder string
	// Width sets the field width; zero lets the layout decide.
	Width float32
	// Disabled disables text entry.
	Disabled bool
	// Password masks the input text.
	Password bool
	// OnChange runs after the text changes.
	OnChange func(string)
	// OnSubmit runs when Return is pressed in the field.
	OnSubmit func(string)
	// FocusColor colors the glowing capsule ring shown while the input is
	// focused; zero uses #007AFF.
	FocusColor ui.Color
}

// TextField returns a glass text input pill sharing the SearchField's frosted
// capsule and glowing focus ring, without the search icon or clear button.
func TextField(c *ui.Context, value *string, options ...TextFieldOptions) ui.Element {
	var opts TextFieldOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	label := opts.Label
	if label == "" {
		label = "Text"
	}
	root := ui.Row(c).Height(controlH).Radius(style.Radius).Padding(0, 10).Gap(6).
		AlignItems(ui.Center).Border(1, t.Border.Alpha(0.7)).
		Material(glassMaterial(scope, style, false))
	if opts.Width > 0 {
		root.Width(opts.Width)
	}
	root.Children(func() {
		input := ui.TextInputBase(c, value).Grow(1).Height(22).
			Label(label).Placeholder(opts.Placeholder).FontSize(13).
			TextColor(t.Text).PlaceholderColor(t.TextMuted)
		if opts.Disabled {
			input.Disabled(true)
		}
		if opts.Password {
			input.Password()
		}
		input.OnChange(func() {
			if opts.OnChange != nil {
				opts.OnChange(*value)
			}
		})
		if input.Submitted() && opts.OnSubmit != nil {
			opts.OnSubmit(*value)
		}
		fieldFocusRing(c, input, scope, opts.FocusColor)
	})
	return root
}

// NoticeOptions configures a Notice banner.
type NoticeOptions struct {
	Scope *GlassScope
	Style Style
	Icon  *ui.SVG
	// Accent colors the icon; zero uses the primary text color.
	Accent      ui.Color
	Title       string
	Message     string
	ActionLabel string
	OnAction    func()
	// OnDismiss, when set, shows a dismiss button labelled "Dismiss".
	OnDismiss func()
	// Width sets the banner width; zero fills the layout.
	Width float32
}

// Notice returns a glass notice banner with an optional icon, title,
// message, action button and dismiss button.
func Notice(c *ui.Context, options ...NoticeOptions) ui.Element {
	var opts NoticeOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, 20)
	icon := opts.Icon
	if icon == nil {
		icon = noticeInfoIcon
	}
	iconColor := opts.Accent
	if iconColor.A == 0 {
		iconColor = t.Text
	}
	root := ui.Row(c).Padding(9, 12).Radius(style.Radius).Gap(10).
		AlignItems(ui.Center).Border(1, t.Border.Alpha(0.7)).
		Material(glassMaterial(scope, style, false))
	if opts.Width > 0 {
		root.Width(opts.Width)
	}
	root.Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(iconColor)
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			if opts.Title != "" {
				ui.Text(c, opts.Title).FontSize(13).Bold().TextColor(t.Text).SingleLine()
			}
			if opts.Message != "" {
				ui.Text(c, opts.Message).FontSize(12).TextColor(t.TextMuted)
			}
		})
		if opts.ActionLabel != "" {
			btn := Button(c, opts.ActionLabel, ButtonOptions{Scope: &scope, Compact: true, Label: opts.ActionLabel})
			if btn.Clicked() && opts.OnAction != nil {
				opts.OnAction()
			}
		}
		if opts.OnDismiss != nil {
			dismiss := ui.ButtonBase(c).Label("Dismiss").Size(28, 28).Radius(14).
				AlignItems(ui.Center).Justify(ui.Center)
			dismiss.AnimatePose(poseFor(scope, dismiss.Pressed(), dismiss.Hovered(), 0.9, 1.06), spring(scope))
			dismiss.Children(func() {
				ui.Icon(c, fieldCrossIcon).Size(14, 14).TextColor(t.TextMuted)
				pointerGlow(c, dismiss, scope, 14)
			})
			if dismiss.Clicked() {
				opts.OnDismiss()
			}
		}
	})
	return root
}

// ComposerOptions configures a Composer.
type ComposerOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the input; zero uses "Message".
	Label string
	// Placeholder is shown while the composer is empty.
	Placeholder string
	// SendLabel is the accessible label of the send button; zero uses
	// "Send".
	SendLabel string
	// Width sets the composer width; zero lets the layout decide.
	Width float32
	// Disabled disables the input and the send button.
	Disabled bool
	// FocusColor colors the glowing capsule ring while the input is focused.
	FocusColor ui.Color
	// OnChange runs after the text changes.
	OnChange func(string)
	// OnSend runs with the trimmed message when sent; the composer clears
	// its text before calling it.
	OnSend func(string)
}

// Composer is a glass message pill with a text input and a round send
// button. Return sends when the trimmed message is not empty; the send
// button is tinted with the accent color when available. It shares the
// SearchField's glowing focus ring and clears on send.
func Composer(c *ui.Context, value *string, options ...ComposerOptions) ui.Element {
	var opts ComposerOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	label := opts.Label
	if label == "" {
		label = "Message"
	}
	placeholder := opts.Placeholder
	if placeholder == "" {
		placeholder = label
	}
	sendLabel := opts.SendLabel
	if sendLabel == "" {
		sendLabel = "Send"
	}
	sendNow := func() {
		msg := strings.TrimSpace(*value)
		if msg == "" || opts.Disabled {
			return
		}
		*value = ""
		if opts.OnChange != nil {
			opts.OnChange("")
		}
		if opts.OnSend != nil {
			opts.OnSend(msg)
		}
	}
	root := ui.Row(c).Height(controlH).Radius(style.Radius).Padding(0, 3, 0, 12).Gap(6).
		AlignItems(ui.Center).Border(1, t.Border.Alpha(0.7)).
		Material(glassMaterial(scope, style, false))
	if opts.Width > 0 {
		root.Width(opts.Width)
	}
	root.Children(func() {
		input := ui.TextInputBase(c, value).Grow(1).Height(22).
			Label(label).Placeholder(placeholder).FontSize(13).
			TextColor(t.Text).PlaceholderColor(t.TextMuted)
		if opts.Disabled {
			input.Disabled(true)
		}
		input.OnChange(func() {
			if opts.OnChange != nil {
				opts.OnChange(*value)
			}
		})
		submitted := input.Submitted()
		canSend := strings.TrimSpace(*value) != "" && !opts.Disabled
		send := ui.ButtonBase(c).Label(sendLabel).Size(26, 26).Radius(13).
			AlignItems(ui.Center).Justify(ui.Center).Disabled(!canSend)
		iconColor := t.AccentText
		if canSend {
			send.Material(glass.Glass{Style: glass.Regular, Tint: t.Accent.Alpha(0.86), Interactive: true})
			send.AnimatePose(poseFor(scope, send.Pressed(), send.Hovered(), 0.92, 1.06), spring(scope))
		} else {
			send.Material(glassMaterial(scope, Style{Material: Clear}, false))
			iconColor = t.TextMuted.Alpha(0.65)
		}
		send.Children(func() {
			ui.Icon(c, fieldSendIcon).Size(14, 14).TextColor(iconColor)
		})
		if send.Clicked() && canSend {
			sendNow()
		}
		if submitted && canSend {
			sendNow()
		}
		fieldFocusRing(c, input, scope, opts.FocusColor)
	})
	return root
}
