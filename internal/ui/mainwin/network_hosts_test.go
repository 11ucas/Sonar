package mainwin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
	"github.com/zalando/go-keyring"
)

func TestAddDeviceModalSMBAndWebDAVFieldsValidationAndLocalization(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModal()
	tt := ui.NewTester(app.View, 1280, 920)
	tt.Frame()

	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.network_location"))
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.smb"))
	if app.addHostKind != "smb" {
		t.Fatalf("expected addHostKind=smb, got %q", app.addHostKind)
	}
	for _, label := range []string{app.t("remote.smb_address"), app.t("remote.port"), app.t("remote.smb_share"), app.t("remote.smb_domain"), app.t("remote.username"), app.t("remote.password")} {
		if !tt.HasText(label) {
			t.Fatalf("expected SMB field label %q", label)
		}
	}
	if !hasAccessTooltip(tt, app.t("remote.smb_root_tip")) {
		t.Fatalf("expected SMB root tooltip")
	}
	foundMaskedPassword := false
	for _, info := range tt.AccessAll() {
		if info.Password && info.Placeholder == app.t("remote.password_ph") {
			foundMaskedPassword = true
			break
		}
	}
	if !foundMaskedPassword {
		t.Fatalf("expected SMB password input to be masked")
	}

	// Localized SMB validation errors.
	app.addHostSMBAddr = ""
	app.addHostSMBShare = ""
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_smb_addr") {
		t.Fatalf("missing SMB address error = %q", app.addHostErr)
	}
	app.addHostSMBAddr = "nas.local"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_smb_share") {
		t.Fatalf("missing SMB share error = %q", app.addHostErr)
	}
	app.addHostSMBShare = "bad/share"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_smb_share_invalid") {
		t.Fatalf("invalid SMB share error = %q", app.addHostErr)
	}
	app.addHostSMBShare = "team"
	app.addHostSMBPort = "70000"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_port") {
		t.Fatalf("invalid port error = %q", app.addHostErr)
	}

	app.addHostSMBPort = "445"
	app.addHostSMBRoot = "/docs"
	app.addHostSMBUser = "bob"
	app.addHostSMBPass = "smb-pw"
	app.addHostSMBDomain = "CORP"
	host, creds, ok := app.prepareSMBHost()
	if !ok || host.Protocol != config.NetworkProtocolSMB || host.Address != "nas.local" ||
		host.Port != 445 || host.Share != "team" || host.RootDir != "/docs" ||
		host.Username != "bob" || creds.Password != "smb-pw" || creds.Domain != "CORP" {
		t.Fatalf("unexpected SMB prepare result: ok=%v host=%+v creds=%+v err=%q", ok, host, creds, app.addHostErr)
	}

	// Switch to WebDAV and check fields/auth toggle.
	app.addHostErr = ""
	tt.Frame()
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.webdav"))
	if app.addHostKind != "webdav" {
		t.Fatalf("expected addHostKind=webdav, got %q", app.addHostKind)
	}
	if app.addHostWebDAVAuth != config.NetworkAuthPassword {
		t.Fatalf("expected default WebDAV password auth, got %q", app.addHostWebDAVAuth)
	}
	if !tt.HasText(app.t("remote.webdav_url")) || !tt.HasText(app.t("remote.webdav_auth_group")) {
		t.Fatalf("expected WebDAV URL and auth fields")
	}
	if !hasAccessTooltip(tt, app.t("remote.webdav_url_tip")) || !hasAccessTooltip(tt, app.t("remote.webdav_root_tip")) {
		t.Fatalf("expected WebDAV URL and root tooltips")
	}
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.webdav_auth_token"))
	if app.addHostWebDAVAuth != config.NetworkAuthToken {
		t.Fatalf("expected WebDAV token auth, got %q", app.addHostWebDAVAuth)
	}
	tt.Frame()
	if !tt.HasText(app.t("remote.webdav_token")) {
		t.Fatalf("expected bearer token field after switching auth mode")
	}

	// Localized WebDAV validation errors.
	app.addHostWebDAVURL = ""
	app.addHostWebDAVToken = ""
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_webdav_url") {
		t.Fatalf("missing WebDAV URL error = %q", app.addHostErr)
	}
	app.addHostWebDAVURL = "ftp://dav.example/dav"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_webdav_url") {
		t.Fatalf("bad WebDAV scheme error = %q", app.addHostErr)
	}
	app.addHostWebDAVURL = "https://alice:secret@dav.example/dav"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_webdav_url_creds") {
		t.Fatalf("embedded WebDAV credentials error = %q", app.addHostErr)
	}
	app.addHostWebDAVURL = "https://dav.example/dav"
	app.addHostWebDAVToken = ""
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_webdav_token") {
		t.Fatalf("missing bearer token error = %q", app.addHostErr)
	}
	app.addHostWebDAVToken = "tok"
	app.addHostWebDAVRoot = "/a/../b"
	app.submitAddHost()
	if app.addHostErr != app.t("remote.err_root_invalid") {
		t.Fatalf("root traversal error = %q", app.addHostErr)
	}
	app.addHostWebDAVRoot = "/docs"
	app.addHostWebDAVUser = "alice"
	app.addHostName = "team-dav"
	host, creds, ok = app.prepareWebDAVHost()
	if !ok || host.Protocol != config.NetworkProtocolWebDAV || host.Address != "https://dav.example/dav" ||
		host.RootDir != "/docs" || host.AuthMethod != config.NetworkAuthToken || creds.BearerToken != "tok" || creds.Password != "" {
		t.Fatalf("unexpected WebDAV token prepare result: ok=%v host=%+v creds=%+v err=%q", ok, host, creds, app.addHostErr)
	}

	app.addHostWebDAVAuth = config.NetworkAuthPassword
	app.addHostWebDAVPass = "dav-pw"
	host, creds, ok = app.prepareWebDAVHost()
	if !ok || host.AuthMethod != config.NetworkAuthPassword || creds.Password != "dav-pw" || creds.BearerToken != "" {
		t.Fatalf("unexpected WebDAV password prepare result: ok=%v host=%+v creds=%+v", ok, host, creds)
	}

	// Chinese localization.
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("WebDAV 地址") || !tt.HasText("认证方式") || !tt.HasText("用户名和密码") {
		t.Fatalf("expected Chinese WebDAV modal copy")
	}
	clickAccessRole(t, tt, ui.RoleRadio, "SMB")
	tt.Frame()
	if !tt.HasText("共享名") || !tt.HasText("域") || !tt.HasText("主机地址") {
		t.Fatalf("expected Chinese SMB modal copy")
	}
}

func TestSettingsEditPrefillsNetworkHostsAndUpdateModes(t *testing.T) {
	t.Run("smb", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		host := config.NetworkHost{
			HostID:        "smb-nas",
			Protocol:      config.NetworkProtocolSMB,
			Name:          "nas",
			Address:       "192.168.1.10",
			Port:          445,
			RootDir:       "/docs",
			Share:         "team",
			Username:      "bob",
			AuthMethod:    config.NetworkAuthPassword,
			CredentialRef: "smb-nas",
		}.Normalize()
		rawHost, _ := json.Marshal(host)
		if err := eng.Store.UpsertHost(context.Background(), store.HostRecord{
			ID: "smb-nas", Name: "nas", Kind: "smb", Endpoint: "192.168.1.10", ConfigJSON: string(rawHost),
		}); err != nil {
			t.Fatal(err)
		}
		rawCreds, _ := json.Marshal(config.NetworkCredentials{Password: "pw", Domain: "CORP"})
		if err := keyring.Set(engine.NetworkCredentialService, "smb-nas", string(rawCreds)); err != nil {
			t.Fatal(err)
		}

		app.OpenSettingsModal(SettingsTabDevices)
		tt := ui.NewTester(app.View, 1280, 900)
		tt.Frame()
		if !tt.HasText("nas") || !tt.HasText(app.t("device.smb_badge")) {
			t.Fatalf("expected SMB device row with badge")
		}
		clickRoleButton(t, tt, app.t("settings.devices_edit"))
		if !app.addHostOpen || app.addHostMode != "edit" || app.addHostKind != "smb" || app.addHostEditID != "smb-nas" {
			t.Fatalf("unexpected edit state: open=%v mode=%q kind=%q id=%q", app.addHostOpen, app.addHostMode, app.addHostKind, app.addHostEditID)
		}
		if app.addHostName != "nas" || app.addHostSMBAddr != "192.168.1.10" || app.addHostSMBPort != "445" ||
			app.addHostSMBShare != "team" || app.addHostSMBRoot != "/docs" || app.addHostSMBUser != "bob" ||
			app.addHostSMBDomain != "CORP" || app.addHostSMBPass != "" || !app.addHostSMBHasPassword {
			t.Fatalf("unexpected SMB edit prefill: name=%q addr=%q port=%q share=%q root=%q user=%q domain=%q pass=%q has=%v",
				app.addHostName, app.addHostSMBAddr, app.addHostSMBPort, app.addHostSMBShare, app.addHostSMBRoot,
				app.addHostSMBUser, app.addHostSMBDomain, app.addHostSMBPass, app.addHostSMBHasPassword)
		}
		tt.Frame()
		if !tt.HasText(app.t("remote.clear_password")) {
			t.Fatalf("expected clear saved password control in SMB edit")
		}

		// Keep mode preserves password while updating domain.
		app.addHostName = "nas-renamed"
		app.addHostSMBDomain = "NEWDOM"
		next, update, ok := app.prepareSMBUpdate()
		if !ok || update.Mode != engine.SecretKeep || update.Credentials.Domain != "NEWDOM" || update.Credentials.Password != "" {
			t.Fatalf("unexpected SMB keep update: ok=%v update=%+v err=%q", ok, update, app.addHostErr)
		}
		if next.HostID != "smb-nas" || next.Name != "nas-renamed" || next.Port != 445 {
			t.Fatalf("unexpected SMB update host: %+v", next)
		}

		// Replacing password uses SecretReplace.
		app.addHostSMBPass = "new-pw"
		_, update, ok = app.prepareSMBUpdate()
		if !ok || update.Mode != engine.SecretReplace || update.Credentials.Password != "new-pw" || update.Credentials.Domain != "NEWDOM" {
			t.Fatalf("unexpected SMB replace update: ok=%v update=%+v", ok, update)
		}

		// Explicit clear uses SecretClear while retaining the typed domain.
		app.addHostSMBPass = ""
		app.addHostSMBClearPass = true
		_, update, ok = app.prepareSMBUpdate()
		if !ok || update.Mode != engine.SecretClear || update.Credentials.Domain != "NEWDOM" || update.Credentials.Password != "" {
			t.Fatalf("unexpected SMB clear update: ok=%v update=%+v", ok, update)
		}
	})

	t.Run("webdav bearer token", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		host := config.NetworkHost{
			HostID:        "webdav-team",
			Protocol:      config.NetworkProtocolWebDAV,
			Name:          "dav-team",
			Address:       "https://dav.example.com/files",
			RootDir:       "/team",
			Username:      "alice",
			AuthMethod:    config.NetworkAuthToken,
			CredentialRef: "webdav-team",
		}.Normalize()
		rawHost, _ := json.Marshal(host)
		if err := eng.Store.UpsertHost(context.Background(), store.HostRecord{
			ID: "webdav-team", Name: "dav-team", Kind: "webdav", Endpoint: host.Address, ConfigJSON: string(rawHost),
		}); err != nil {
			t.Fatal(err)
		}
		rawCreds, _ := json.Marshal(config.NetworkCredentials{BearerToken: "tok"})
		if err := keyring.Set(engine.NetworkCredentialService, "webdav-team", string(rawCreds)); err != nil {
			t.Fatal(err)
		}

		app.OpenSettingsModal(SettingsTabDevices)
		tt := ui.NewTester(app.View, 1280, 900)
		tt.Frame()
		if !tt.HasText("dav-team") || !tt.HasText(app.t("device.webdav_badge")) {
			t.Fatalf("expected WebDAV device row with badge")
		}
		clickRoleButton(t, tt, app.t("settings.devices_edit"))
		if !app.addHostOpen || app.addHostMode != "edit" || app.addHostKind != "webdav" {
			t.Fatalf("unexpected WebDAV edit state: open=%v mode=%q kind=%q", app.addHostOpen, app.addHostMode, app.addHostKind)
		}
		if app.addHostWebDAVURL != "https://dav.example.com/files" || app.addHostWebDAVRoot != "/team" ||
			app.addHostWebDAVUser != "alice" || app.addHostWebDAVAuth != config.NetworkAuthToken ||
			app.addHostWebDAVToken != "" || app.addHostWebDAVPass != "" ||
			!app.addHostWebDAVHasToken || app.addHostWebDAVHasPassword {
			t.Fatalf("unexpected WebDAV edit prefill: url=%q root=%q user=%q auth=%q token=%q pass=%q hasToken=%v hasPass=%v",
				app.addHostWebDAVURL, app.addHostWebDAVRoot, app.addHostWebDAVUser, app.addHostWebDAVAuth,
				app.addHostWebDAVToken, app.addHostWebDAVPass, app.addHostWebDAVHasToken, app.addHostWebDAVHasPassword)
		}
		tt.Frame()
		if !tt.HasText(app.t("remote.webdav_token")) || !tt.HasText(app.t("remote.clear_password")) {
			t.Fatalf("expected bearer token field and clear control in WebDAV edit")
		}

		// Rename with blank token keeps the saved bearer token.
		app.addHostName = "dav-renamed"
		next, update, ok := app.prepareWebDAVUpdate()
		if !ok || update.Mode != engine.SecretKeep || next.AuthMethod != config.NetworkAuthToken || next.Name != "dav-renamed" {
			t.Fatalf("unexpected WebDAV keep update: ok=%v host=%+v update=%+v err=%q", ok, next, update, app.addHostErr)
		}

		// Replacing the token uses SecretReplace.
		app.addHostWebDAVToken = "new-tok"
		_, update, ok = app.prepareWebDAVUpdate()
		if !ok || update.Mode != engine.SecretReplace || update.Credentials.BearerToken != "new-tok" {
			t.Fatalf("unexpected WebDAV token replace: ok=%v update=%+v", ok, update)
		}

		// Clearing a saved token falls back to anonymous/basic mode without a token error.
		app.addHostWebDAVToken = ""
		app.addHostWebDAVClearCred = true
		next, update, ok = app.prepareWebDAVUpdate()
		if !ok || update.Mode != engine.SecretClear || next.AuthMethod != config.NetworkAuthPassword {
			t.Fatalf("unexpected WebDAV clear update: ok=%v host=%+v update=%+v err=%q", ok, next, update, app.addHostErr)
		}

		// Switching to password auth with a new password replaces credentials.
		app.addHostWebDAVClearCred = false
		app.addHostWebDAVAuth = config.NetworkAuthPassword
		app.addHostWebDAVPass = "dav-pw"
		_, update, ok = app.prepareWebDAVUpdate()
		if !ok || update.Mode != engine.SecretReplace || update.Credentials.Password != "dav-pw" || update.Credentials.BearerToken != "" {
			t.Fatalf("unexpected WebDAV password replace: ok=%v update=%+v", ok, update)
		}
	})
}
