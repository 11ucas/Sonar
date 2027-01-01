package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/egoist/mygo/ui"
)

func TestSSHConfigImportBackfillsEditableFields(t *testing.T) {
	app, _, home := newSettingsDevicesTestApp(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := `Host prod-api
  HostName api.internal.example.com
  User deploys
  Port 2222
  IdentityFile ~/.ssh/prod_ed25519
  ProxyJump bastion
`
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	app.openAddHostModal()
	app.addHostKind = "ssh"
	app.resetSSHConfigCache()
	app.loadSSHConfigHosts()
	if len(app.sshConfigHosts) != 1 || app.sshConfigHosts[0].Alias != "prod-api" {
		t.Fatalf("expected parsed host, got %+v err=%q", app.sshConfigHosts, app.sshConfigLoadErr)
	}
	app.applySSHConfigHost("prod-api")

	if app.addHostName != "prod-api" ||
		app.addHostEndpoint != "api.internal.example.com:2222" ||
		app.addHostSSHUser != "deploys" ||
		filepath.Clean(app.addHostSSHKey) != filepath.Join(home, ".ssh", "prod_ed25519") ||
		app.addHostSSHProxyJump != "bastion" {
		t.Fatalf("import backfill mismatch: name=%q endpoint=%q user=%q key=%q jump=%q",
			app.addHostName, app.addHostEndpoint, app.addHostSSHUser, app.addHostSSHKey, app.addHostSSHProxyJump)
	}

	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	if !tt.HasText(app.t("remote.ssh_config_import")) {
		t.Fatalf("expected import control in SSH form")
	}
}

func TestSSHPassphrasePromptKeepsDialogUntilRetrySucceeds(t *testing.T) {
	app, _, _ := newTestAppForPreview(t)

	attempts := 0
	succeeded := false
	done := make(chan struct{})
	submit := func(passphrase string, persist bool) error {
		attempts++
		if passphrase == "wrong" {
			return &sshprov.KeyPassphraseInvalidError{KeyPath: "/tmp/id", Host: "host:22"}
		}
		succeeded = true
		return nil
	}
	app.openSSHPassphrasePrompt(&sshPassphrasePrompt{
		KeyPath:  "/tmp/id",
		Host:     "host:22",
		Focus:    true,
		onSubmit: submit,
		onSucceeded: func() {
			close(done)
		},
	})
	if len(app.confirmQueue) == 0 {
		t.Fatal("expected a passphrase confirmation")
	}
	// Pull the live prompt out of the queued request so the test can type
	// values exactly as the UI would.
	req := app.confirmQueue[len(app.confirmQueue)-1]
	if !req.manualResolve || req.field == nil || req.field.value == nil {
		t.Fatalf("passphrase confirmation must be manual-resolve with an input field: %+v", req)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.t("remote.key_passphrase_title")) {
		t.Fatal("expected passphrase dialog")
	}

	*req.field.value = "wrong"
	if !app.submitSSHPassphrasePromptForTest(req) {
		t.Fatal("invalid submit should be accepted for retry")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if req.field.error != nil && *req.field.error == app.t("remote.key_passphrase_invalid") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText(app.t("remote.key_passphrase_title")) || app.hasConfirmRequests() == false {
		t.Fatal("invalid passphrase must keep the dialog open for retry")
	}
	if *req.field.error != app.t("remote.key_passphrase_invalid") {
		t.Fatalf("expected inline retry error, got %q", *req.field.error)
	}

	*req.field.value = "correct"
	if !app.submitSSHPassphrasePromptForTest(req) {
		t.Fatal("valid submit should be accepted")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("successful retry did not run onSucceeded")
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && app.hasConfirmRequests() {
		time.Sleep(5 * time.Millisecond)
	}
	if app.hasConfirmRequests() {
		t.Fatal("dialog should resolve only after the retry succeeds")
	}
	if !succeeded || attempts != 2 {
		t.Fatalf("expected invalid then successful attempt, attempts=%d succeeded=%v", attempts, succeeded)
	}
}

// submitSSHPassphrasePromptForTest drives the live prompt behind req.
func (a *App) submitSSHPassphrasePromptForTest(req *confirmRequest) bool {
	if req == nil || req.onSubmitField == nil {
		return false
	}
	return req.onSubmitField()
}
