package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/mcp/clientcfg"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func newMCPSettingsTestApp(t *testing.T) (*App, *engine.Engine, string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"Documents", "Downloads"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		UserPluginsDir:     t.TempDir(),
		DisableWatcher:     true,
		DeferIndexing:      true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	app := NewApp(eng, root)
	app.homeDir = root
	app.persistCfg = false
	app.mcpClientOptsFn = func() clientcfg.Options {
		return clientcfg.Options{
			BinaryPath: "/Applications/Sonar.app/Contents/MacOS/sonar",
			HomeDir:    root,
			AppDataDir: filepath.Join(root, "AppData", "Roaming"),
			GOOS:       "darwin",
		}
	}
	app.SetMCPStatusProvider(func() MCPGatewayStatus {
		return MCPGatewayStatus{
			Running:          true,
			IPCAddr:          "ipc:///tmp/sonar-mcp.sock",
			HTTPAddr:         "http://127.0.0.1:19842",
			ConnectedClients: 2,
		}
	})
	t.Cleanup(func() { app.Close() })
	return app, eng, root
}

func findAccessRole(tt *ui.Tester, role ui.Role, name string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == role && (info.Name == name || strings.TrimSpace(info.Name) == name) {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func clickAccessInfo(t *testing.T, tt *ui.Tester, info ui.AccessInfo) {
	t.Helper()
	if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("target %q is offscreen or clipped: bounds=%+v", info.Name, info.Bounds)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

func clickMCPAccessRole(t *testing.T, tt *ui.Tester, role ui.Role, name string) {
	t.Helper()
	info, ok := findAccessRole(tt, role, name)
	if !ok {
		t.Fatalf("expected role=%v accessible name %q; access=%+v", role, name, tt.AccessAll())
	}
	clickAccessInfo(t, tt, info)
}

func clickMCPAccessRoleIndex(t *testing.T, tt *ui.Tester, role ui.Role, name string, index int) {
	t.Helper()
	found := 0
	for _, info := range tt.AccessAll() {
		if info.Role != role || info.Name != name {
			continue
		}
		if found == index {
			// Accessible nodes below the fold have zero bounds until scrolled into
			// view; scroll before resolving the clickable bounds.
			if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
				tt.Scroll(640, 450, 0, 2000)
				tt.Frame()
				for _, refreshed := range tt.AccessAll() {
					if refreshed.Role == role && refreshed.Name == name && refreshed.Bounds.W > 0 && refreshed.Bounds.H > 0 {
						clickAccessInfo(t, tt, refreshed)
						return
					}
				}
			}
			clickAccessInfo(t, tt, info)
			return
		}
		found++
	}
	t.Fatalf("expected role=%v accessible name %q at index %d; access=%+v", role, name, index, tt.AccessAll())
}

func clickMCPTab(t *testing.T, tt *ui.Tester, app *App, key string) {
	t.Helper()
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t(key))
	tt.Frame()
}

func TestSettingsMCPTabShowsAllFourSections(t *testing.T) {
	app, _, root := newMCPSettingsTestApp(t)
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	if app.settingsTab != SettingsTabMCP || app.settingsMCPSubTab != mcpSettingsTabGateway {
		t.Fatalf("settingsTab=%q subTab=%q, want MCP/gateway", app.settingsTab, app.settingsMCPSubTab)
	}
	for _, want := range []string{
		app.t("settings.cat_mcp"),
		app.t("settings.mcp_title"),
		app.t("settings.mcp_status_running"),
		"ipc:///tmp/sonar-mcp.sock",
		"http://127.0.0.1:19842",
		app.t("settings.mcp_tab_gateway"),
		app.t("settings.mcp_tab_permissions"),
		app.t("settings.mcp_tab_clients"),
		app.t("settings.mcp_tab_audit"),
		app.t("settings.mcp_http"),
		app.t("settings.mcp_manual_title"),
		"sonar mcp --when-closed=launch",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in the gateway tab; texts=%q", want, tt.Texts())
		}
	}
	for _, hidden := range []string{
		app.t("settings.mcp_devices_title"),
		app.t("settings.mcp_clients_title"),
		app.t("settings.mcp_audit_title"),
	} {
		if tt.HasText(hidden) {
			t.Fatalf("gateway tab must not render %q; texts=%q", hidden, tt.Texts())
		}
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.mcp_enable")); !ok {
		t.Fatal("expected the master MCP switch in the fixed header")
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.mcp_http")); !ok {
		t.Fatal("expected the HTTP switch in the gateway tab")
	}

	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")
	if app.settingsMCPSubTab != mcpSettingsTabPermissions {
		t.Fatalf("subTab=%q, want permissions", app.settingsMCPSubTab)
	}
	for _, want := range []string{
		app.t("settings.mcp_devices_title"),
		app.t("device.this_machine"),
		app.t("settings.mcp_wechat"),
		app.t("settings.mcp_guard_title"),
		"SSH private keys & known_hosts",
		app.t("settings.mcp_title"), // fixed header stays visible
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in permissions tab; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText(app.t("settings.mcp_clients_title")) || tt.HasText(app.t("settings.mcp_audit_title")) {
		t.Fatalf("permissions tab rendered another tab's content: %q", tt.Texts())
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.mcp_wechat")); !ok {
		t.Fatal("expected the WeChat switch in permissions tab")
	}

	clickMCPTab(t, tt, app, "settings.mcp_tab_clients")
	if app.settingsMCPSubTab != mcpSettingsTabClients {
		t.Fatalf("subTab=%q, want clients", app.settingsMCPSubTab)
	}
	if !tt.HasText(app.t("settings.mcp_clients_title")) {
		t.Fatalf("expected client setup in clients tab; texts=%q", tt.Texts())
	}
	for _, name := range []string{"Claude Code", "Codex CLI", "Cursor", "Claude Desktop"} {
		if !tt.HasText(name) {
			t.Fatalf("expected client card %q; texts=%q", name, tt.Texts())
		}
	}
	for _, wantPath := range []string{
		filepath.Join(root, ".claude.json"),
		filepath.Join(root, ".codex", "config.toml"),
		filepath.Join(root, ".cursor", "mcp.json"),
	} {
		if !tt.HasText(wantPath) {
			t.Fatalf("expected client config path %q", wantPath)
		}
	}
	if tt.HasText(app.t("settings.mcp_devices_title")) || tt.HasText(app.t("settings.mcp_audit_title")) {
		t.Fatalf("clients tab rendered another tab's content: %q", tt.Texts())
	}

	if app.settingsMCPAuditLoaded || len(app.settingsMCPAudit) != 0 {
		t.Fatal("audit must not load before its tab is opened")
	}
	clickMCPTab(t, tt, app, "settings.mcp_tab_audit")
	if !app.settingsMCPAuditLoaded {
		t.Fatal("audit should load when its tab opens")
	}
	for _, want := range []string{app.t("settings.mcp_audit_title"), app.t("settings.mcp_audit_empty")} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in audit tab; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText(app.t("settings.mcp_devices_title")) || tt.HasText(app.t("settings.mcp_clients_title")) {
		t.Fatalf("audit tab rendered another tab's content: %q", tt.Texts())
	}
}

func TestSettingsMCPTogglesPersistAndNotify(t *testing.T) {
	app, eng, root := newMCPSettingsTestApp(t)
	var got []config.MCPConfig
	app.SetOnMCPConfigChanged(func(cfg config.MCPConfig) {
		got = append(got, cfg)
	})
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mcp_enable"))
	if !eng.Config.MCP.Enabled {
		t.Fatal("master switch did not enable config.MCP.Enabled")
	}
	if len(got) != 1 || !got[0].Enabled {
		t.Fatalf("master switch callback = %+v", got)
	}

	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mcp_http"))
	if !eng.Config.MCP.HTTPEnabled || eng.Config.MCP.EffectiveHTTPPort() != config.DefaultMCPHTTPPort {
		t.Fatalf("HTTP switch did not persist port: %+v", eng.Config.MCP)
	}
	if len(got) != 2 || !got[1].HTTPEnabled {
		t.Fatalf("HTTP switch callback = %+v", got)
	}

	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mcp_wechat"))
	if !eng.Config.MCP.WeChatEnabled {
		t.Fatal("WeChat switch did not persist")
	}
	if len(got) != 3 || !got[2].WeChatEnabled {
		t.Fatalf("WeChat switch callback = %+v", got)
	}

	clickMCPAccessRole(t, tt, ui.RoleRadio, app.t("settings.mcp_permission_read"))
	tt.Frame()
	rule, ok := eng.Config.MCP.HostRule("local")
	if !ok || rule.Permission != config.MCPHostPermRead {
		t.Fatalf("local permission not persisted: %+v ok=%v", rule, ok)
	}
	wantDocs := filepath.Join(root, "Documents")
	wantDownloads := filepath.Join(root, "Downloads")
	if len(rule.AllowedRoots) != 2 || rule.AllowedRoots[0] != wantDocs || rule.AllowedRoots[1] != wantDownloads {
		t.Fatalf("safe default roots = %#v, want [%q %q]", rule.AllowedRoots, wantDocs, wantDownloads)
	}
	if len(got) != 4 || !sameStrings(got[3].Hosts[0].AllowedRoots, rule.AllowedRoots) {
		t.Fatalf("permission change callback = %+v", got)
	}
	if filepath.Clean(root) == filepath.Clean(app.homeDir) && containsString(rule.AllowedRoots, root) {
		t.Fatal("must not default to the entire home directory")
	}
	if !tt.HasText(app.t("settings.mcp_local_roots")) {
		t.Fatal("expected local allowed-folder chips after enabling local read")
	}
}

func TestSettingsMCPCustomRootsAndRemoval(t *testing.T) {
	app, eng, root := newMCPSettingsTestApp(t)
	custom := filepath.Join(root, "Projects")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	eng.Config.MCP.SetHostRule(config.MCPHostRule{
		HostID:       "local",
		Permission:   config.MCPHostPermRead,
		AllowedRoots: []string{filepath.Join(root, "Documents")},
	})
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")

	app.settingsMCPRootInput = custom
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_path"))
	rule, _ := eng.Config.MCP.HostRule("local")
	if !containsString(rule.AllowedRoots, custom) {
		t.Fatalf("custom root wasn't added: %#v", rule.AllowedRoots)
	}
	if app.settingsMCPRootInput != "" {
		t.Fatalf("input should clear after add, got %q", app.settingsMCPRootInput)
	}

	removeLabel := app.tf("settings.mcp_remove_root", filepath.Base(custom))
	clickMCPAccessRole(t, tt, ui.RoleButton, removeLabel)
	rule, _ = eng.Config.MCP.HostRule("local")
	if containsString(rule.AllowedRoots, custom) {
		t.Fatalf("custom root wasn't removed: %#v", rule.AllowedRoots)
	}

	app.settingsMCPRootInput = custom
	tt.Frame()
	docsRemove := app.tf("settings.mcp_remove_root", "Documents")
	clickMCPAccessRole(t, tt, ui.RoleButton, docsRemove)
	rule, _ = eng.Config.MCP.HostRule("local")
	if containsString(rule.AllowedRoots, filepath.Join(root, "Documents")) {
		t.Fatalf("standard root wasn't removed: %#v", rule.AllowedRoots)
	}
}

func TestSettingsMCPClientInstallAndUninstall(t *testing.T) {
	app, _, root := newMCPSettingsTestApp(t)
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPTab(t, tt, app, "settings.mcp_tab_clients")

	claudeCodeCfg := filepath.Join(root, ".claude.json")
	cursorCfg := filepath.Join(root, ".cursor", "mcp.json")
	codexCfg := filepath.Join(root, ".codex", "config.toml")
	codexBackup := filepath.Join(root, ".codex", "config.toml.bak")

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_configure"), 0)
	tt.Frame()
	if _, err := os.Stat(claudeCodeCfg); err != nil {
		t.Fatalf("Claude Code config not installed: %v", err)
	}
	claudeCodeSpec := mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientClaudeCode)
	if !claudeCodeSpec.Configured {
		t.Fatalf("Claude Code status was not refreshed: %+v", claudeCodeSpec)
	}
	if !tt.HasText(app.t("settings.mcp_client_configured")) {
		t.Fatal("expected Configured badge after install")
	}

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_configure"), 0)
	if _, err := os.Stat(codexCfg); err != nil {
		t.Fatalf("Codex config not installed: %v", err)
	}
	if _, err := os.Stat(codexBackup); !os.IsNotExist(err) {
		t.Fatalf("fresh Codex install should not create a backup, stat err=%v", err)
	}
	codexSpec := mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientCodexCLI)
	if !codexSpec.Configured {
		t.Fatalf("Codex status was not refreshed: %+v", codexSpec)
	}
	if _, _, err := clientcfg.Install(clientcfg.ClientCursor, app.effectiveMCPClientOpts()); err != nil {
		t.Fatalf("seed Cursor install: %v", err)
	}
	app.refreshMCPClients()
	tt.Frame()
	if _, err := os.Stat(cursorCfg); err != nil {
		t.Fatalf("Cursor config not installed: %v", err)
	}
	if spec := mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientCursor); !spec.Configured {
		t.Fatalf("Cursor status was not configured: %+v", spec)
	}

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_remove"), 0)
	data, err := os.ReadFile(claudeCodeCfg)
	if err != nil {
		t.Fatalf("Claude Code config read: %v", err)
	}
	if strings.Contains(string(data), `"sonar"`) {
		t.Fatalf("Claude Code sonar entry should be removed, file=%s", data)
	}
	claudeCodeSpec = mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientClaudeCode)
	if claudeCodeSpec.Configured {
		t.Fatal("Claude Code status stayed configured after removal")
	}
	if !tt.HasText(app.t("settings.mcp_client_not_configured")) {
		t.Fatal("expected Not configured badge after removal")
	}

	tt.Scroll(640, 450, 0, 800)
	tt.Frame()
	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_copy_json"), 0)
	if got := tt.Clipboard(); !strings.Contains(got, "mcpServers") || !strings.Contains(got, "sonar") {
		t.Fatalf("Copy JSON clipboard after scroll = %q", got)
	}
	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_copy_command"), 0)
	if got := tt.Clipboard(); !strings.Contains(got, "claude mcp add") {
		t.Fatalf("Copy Command clipboard = %q", got)
	}
}

func TestSettingsMCPAuditRowsRenderFromStore(t *testing.T) {
	app, eng, root := newMCPSettingsTestApp(t)
	ctx := context.Background()
	ts := time.Date(2026, 12, 24, 16, 30, 0, 0, time.Local)
	records := []store.MCPAuditRecord{
		{Timestamp: ts, ClientName: "Claude Code", ToolName: "read_file", HostID: "local", Path: filepath.Join(root, "Documents", "notes.txt"), Decision: "allowed"},
		{Timestamp: ts.Add(-time.Minute), ClientName: "Cursor", ToolName: "list_dir", HostID: "local", Path: "~/.ssh", Decision: "denied", Reason: "policy: blocked"},
		{Timestamp: ts.Add(-2 * time.Minute), ClientName: "Codex CLI", ToolName: "stat", HostID: "local", Path: "/tmp/missing", Decision: "error"},
	}
	for _, rec := range records {
		if _, err := eng.Store.InsertMCPAuditLog(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	if app.settingsMCPAuditLoaded || len(app.settingsMCPAudit) != 0 {
		t.Fatalf("audit loaded before Audit tab was opened: loaded=%v rows=%d", app.settingsMCPAuditLoaded, len(app.settingsMCPAudit))
	}
	clickMCPTab(t, tt, app, "settings.mcp_tab_audit")
	for _, want := range []string{
		"Claude Code", "read_file", "notes.txt", app.t("settings.mcp_audit_decision_allowed"),
		"Cursor", "list_dir", "~/.ssh", app.t("settings.mcp_audit_decision_denied"),
		"Codex CLI", "stat", "/tmp/missing", app.t("settings.mcp_audit_decision_error"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected audit text %q; texts=%q", want, tt.Texts())
		}
	}
	if len(app.settingsMCPAudit) != 3 {
		t.Fatalf("loaded %d audit rows, want 3", len(app.settingsMCPAudit))
	}
	if !tt.HasText(app.tf("settings.mcp_audit_reason", "policy: blocked")) {
		t.Fatalf("denied reason must be visible; texts=%q", tt.Texts())
	}
	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_audit_filter_result")+": "+app.t("settings.mcp_audit_decision_denied"), 0)
	if tt.HasText("read_file") || !tt.HasText("list_dir") {
		t.Fatalf("result filter did not isolate denied rows; texts=%q", tt.Texts())
	}
	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_audit_filter_result")+": "+app.t("settings.mcp_audit_filter_all"), 0)
	if !tt.HasText("read_file") {
		t.Fatalf("clearing result filter did not restore rows; texts=%q", tt.Texts())
	}
	tt.Scroll(640, 450, 0, 1600)
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_audit_refresh"))
	if len(app.settingsMCPAudit) != 3 {
		t.Fatalf("refresh lost audit rows: %d", len(app.settingsMCPAudit))
	}
}

func TestSettingsMCPChineseTranslationsAndTabNavigation(t *testing.T) {
	app, _, _ := newMCPSettingsTestApp(t)
	app.SetLanguage(i18n.LangZH)
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	for _, want := range []string{
		"AI 网关（MCP）",
		"Sonar 安全文件网关",
		"网关",
		"权限",
		"AI 客户端",
		"审计",
		app.t("settings.mcp_manual_title"),
		"sonar mcp --when-closed=launch",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected zh-CN text %q; texts=%q", want, tt.Texts())
		}
	}
	if countRoleButtons(tt, "AI 网关（MCP）") != 0 {
		t.Fatal("nav items should remain plain rows, not buttons")
	}

	clickMCPAccessRole(t, tt, ui.RoleButton, "权限")
	tt.Frame()
	if app.settingsMCPSubTab != mcpSettingsTabPermissions || !tt.HasText("权限") {
		t.Fatal("Chinese permissions tab did not open")
	}
	if !tt.HasText("始终受保护") || !tt.HasText("微信应用资源") {
		t.Fatalf("permissions tab missing zh-CN content; texts=%q", tt.Texts())
	}
	clickMCPAccessRole(t, tt, ui.RoleRadio, "只读")
	tt.Frame()
	if !tt.HasText("允许的文件夹") || countRoleButtons(tt, app.tf("settings.mcp_remove_root", "Documents")) != 1 {
		t.Fatalf("expected zh-CN local folder controls; texts=%q", tt.Texts())
	}

	clickMCPAccessRole(t, tt, ui.RoleButton, "AI 客户端")
	tt.Frame()
	if !tt.HasText("一键配置 AI 客户端") {
		t.Fatalf("clients tab missing zh-CN title; texts=%q", tt.Texts())
	}
	clickMCPAccessRole(t, tt, ui.RoleButton, "审计")
	tt.Frame()
	if !tt.HasText("最近的 AI 活动") {
		t.Fatalf("audit tab missing zh-CN title; texts=%q", tt.Texts())
	}
}

func mcpClientSpecByID(specs []clientcfg.ClientSpec, id clientcfg.ClientID) clientcfg.ClientSpec {
	for _, spec := range specs {
		if spec.ID == id {
			return spec
		}
	}
	return clientcfg.ClientSpec{}
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if filepath.Clean(value) == filepath.Clean(target) {
			return true
		}
	}
	return false
}
