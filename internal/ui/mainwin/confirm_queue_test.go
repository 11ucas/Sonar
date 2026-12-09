package mainwin

import (
	"context"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestConfirmQueueFIFOKeyboardDefaultsAndDestructiveFocus(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	var answers []string
	app.confirmThen(&confirmRequest{
		title:       "First confirmation",
		message:     "First body",
		action:      "Delete first",
		cancel:      "Cancel",
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			answers = append(answers, "first:yes")
		} else {
			answers = append(answers, "first:no")
		}
	})
	app.confirmThen(&confirmRequest{
		title:   "Second confirmation",
		message: "Second body",
		action:  "Continue",
		cancel:  "Cancel",
	}, func(confirmed bool) {
		if confirmed {
			answers = append(answers, "second:yes")
		} else {
			answers = append(answers, "second:no")
		}
	})

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("First confirmation") || tt.HasText("Second confirmation") {
		t.Fatalf("expected only the first request to render, texts=%v", tt.Texts())
	}
	if !tt.Focused("Cancel") {
		t.Fatal("confirmation should focus Cancel by default")
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if len(answers) != 1 || answers[0] != "first:no" {
		t.Fatalf("Enter on the default focus should cancel the first request, got %v", answers)
	}
	if !tt.HasText("Second confirmation") {
		t.Fatal("expected the second request to show after the first resolves")
	}
	if !tt.Focused("Cancel") {
		t.Fatal("the next confirmation should focus Cancel again")
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Continue") {
		t.Fatal("Tab should move focus to the action button")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(answers) != 2 || answers[1] != "second:yes" {
		t.Fatalf("Enter on the action button should confirm, got %v", answers)
	}
	if app.hasConfirmRequests() {
		t.Fatal("resolving both requests should empty the queue")
	}
}

func TestConfirmQueueBackdropEscapeAndContextCancel(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan bool, 1)
	go func() {
		result <- app.confirmWaitContext(ctx, &confirmRequest{
			title:   "Context request",
			message: "Context body",
			action:  "Continue",
			cancel:  "Cancel",
		})
	}()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Context request") {
		t.Fatal("expected the background confirmation to render")
	}

	tt.ClickAt(5, 5)
	tt.Frame()
	if !tt.HasText("Context request") {
		t.Fatal("clicking the backdrop must not dismiss a confirmation")
	}

	cancel()
	select {
	case confirmed := <-result:
		if confirmed {
			t.Fatal("context cancellation should cancel the confirmation")
		}
	case <-time.After(time.Second):
		t.Fatal("context cancellation did not unblock the waiting caller")
	}
	tt.Frame()
	if app.hasConfirmRequests() || tt.HasText("Context request") {
		t.Fatal("canceled request should be removed from the queue")
	}

	app.confirmThen(&confirmRequest{
		title:   "Escape request",
		message: "Escape body",
		action:  "Continue",
		cancel:  "Cancel",
	}, func(confirmed bool) {
		if confirmed {
			t.Fatal("Escape must cancel, not confirm")
		}
	})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.hasConfirmRequests() {
		t.Fatal("Escape should resolve the confirmation")
	}
}

func TestConfirmCancelAllUnblocksWaiters(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	result := make(chan bool, 1)
	go func() {
		result <- app.confirmWaitContext(context.Background(), &confirmRequest{
			title:   "Close request",
			message: "Close body",
			action:  "Continue",
			cancel:  "Cancel",
		})
	}()
	deadline := time.Now().Add(time.Second)
	for !app.hasConfirmRequests() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	app.cancelAllConfirmRequests()
	select {
	case confirmed := <-result:
		if confirmed {
			t.Fatal("closing the window should cancel pending confirmations")
		}
	case <-time.After(time.Second):
		t.Fatal("closing the window did not unblock the waiting caller")
	}
	if app.hasConfirmRequests() {
		t.Fatal("closing the window should clear the confirmation queue")
	}
}

func TestGlassTooltipKeepsAccessibleDescription(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(func(c *ui.Context) {
		anchor := ui.Box(c.Key("tip-anchor")).Size(80, 24).Role(ui.RoleButton).Label("Anchor")
		app.glassTooltip(c, anchor, "Shared tip")
	}, 200, 100)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleButton, "Anchor")
	if !ok {
		t.Fatal("expected the tooltip anchor to be accessible")
	}
	if info.Description != "Shared tip" {
		t.Fatalf("expected the tooltip text as the anchor description, got %q", info.Description)
	}
}

func TestPopupGlassClarity(t *testing.T) {
	if got := popupGlassMaterial().Clarity; got != 0.3 {
		t.Fatalf("popup glass clarity = %v, want 0.3", got)
	}
}

func TestICloudConfirmModalsDefaultToCancel(t *testing.T) {
	fx := newICloudTestFixture(t, true, i18n.LangEN)
	app := fx.app
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")
	tt := ui.NewTester(app.View, 1280, 800)

	app.selectPathInTab(tab, fx.localDoc)
	app.trashSelected(tab)
	tt.Frame()
	if !tt.Focused("Cancel") {
		t.Fatal("iCloud delete should focus Cancel by default")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.icloudDeleteOpen {
		t.Fatal("Enter on the default focus should cancel iCloud delete")
	}

	app.trashSelected(tab)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Move to Trash") {
		t.Fatal("Tab should move focus to the iCloud delete action")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.icloudDeleteOpen {
		t.Fatal("Enter on the action should confirm iCloud delete")
	}

	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")
	for _, ent := range tab.Entries {
		if ent.Name != "CloudNote.txt" {
			continue
		}
		app.openICloudStubGuardModal(tab, ent, "rename")
		tt.Frame()
		if !tt.Focused("Cancel") {
			t.Fatal("iCloud stub guard should focus Cancel by default")
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if app.icloudStubGuardOpen {
			t.Fatal("Enter on the default focus should cancel the stub guard")
		}

		app.openICloudStubGuardModal(tab, ent, "rename")
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !tt.Focused("Download Now") {
			t.Fatal("Tab should move focus to the stub guard action")
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if app.icloudStubGuardOpen {
			t.Fatal("Enter on the action should confirm the stub guard")
		}
		return
	}
	t.Fatal("expected the iCloud stub placeholder in reports")
}
