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
	"github.com/11ucas/sonar/internal/provider"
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
		app.t("settings.mcp_heading"),
		"MCP",
		app.t("settings.mcp_status_running"),
		app.t("settings.mcp_status_read_only"),
		app.tf("settings.mcp_clients_connected", 2),
		app.t("settings.mcp_tab_gateway"),
		app.t("settings.mcp_tab_permissions"),
		app.t("settings.mcp_tab_clients"),
		app.t("settings.mcp_tab_audit"),
		app.t("settings.mcp_endpoints_title"),
		app.t("settings.mcp_ipc_name"),
		app.t("settings.mcp_default_badge"),
		"/tmp/sonar-mcp.sock",
		app.t("settings.mcp_ready"),
		"Streamable HTTP",
		app.t("settings.mcp_local_only_token"),
		"http://127.0.0.1:19842",
		app.t("settings.mcp_stdio_title"),
		"sonar mcp --when-closed=launch",
		app.t("settings.mcp_readonly_desc"),
		app.tf("settings.mcp_guard_short_fmt", 8),
		app.t("settings.mcp_guard_short_desc"),
		app.t("settings.mcp_audit_short_title"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in the gateway tab; texts=%q", want, tt.Texts())
		}
	}
	for _, hidden := range []string{
		app.t("settings.mcp_title"),
		app.t("settings.mcp_permissions_title"),
		app.t("settings.mcp_clients_section"),
		app.t("settings.mcp_audit_title"),
		app.t("settings.mcp_audit_hint"),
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
		app.t("settings.mcp_permissions_title"),
		app.t("settings.mcp_permissions_hint"),
		app.t("device.this_machine"),
		app.tf("settings.mcp_authorized_roots_fmt", 0),
		app.t("settings.mcp_app_sources_title"),
		app.t("settings.mcp_wechat"),
		app.t("settings.mcp_wechat_badge"),
		app.t("settings.mcp_wechat_row_desc"),
		app.t("settings.mcp_guard_title"),
		app.tf("settings.mcp_guard_summary_fmt", 8),
		app.t("settings.mcp_view_rules"),
		app.t("settings.mcp_heading"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in permissions tab; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText(app.t("settings.mcp_clients_section")) || tt.HasText(app.t("settings.mcp_audit_hint")) {
		t.Fatalf("permissions tab rendered another tab's content: %q", tt.Texts())
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.mcp_wechat")); !ok {
		t.Fatal("expected the WeChat switch in permissions tab")
	}
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_guard_title"))
	tt.Frame()
	if !tt.HasText("SSH private keys & known_hosts") || !tt.HasText(app.t("settings.mcp_hide_rules")) {
		t.Fatalf("expanded guardrail rules missing; texts=%q", tt.Texts())
	}

	clickMCPTab(t, tt, app, "settings.mcp_tab_clients")
	if app.settingsMCPSubTab != mcpSettingsTabClients {
		t.Fatalf("subTab=%q, want clients", app.settingsMCPSubTab)
	}
	for _, want := range []string{
		app.t("settings.mcp_clients_section"),
		app.tf("settings.mcp_clients_summary_fmt", 0, 4),
		app.t("settings.mcp_clients_footer"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in clients tab; texts=%q", want, tt.Texts())
		}
	}
	for _, name := range []string{"Claude Code", "Codex CLI", "Cursor", "Claude Desktop"} {
		if !tt.HasText(name) {
			t.Fatalf("expected client card %q; texts=%q", name, tt.Texts())
		}
	}
	for _, wantPath := range []string{
		"~/.claude.json",
		"~/.codex/config.toml",
		"~/.cursor/mcp.json",
	} {
		if !tt.HasText(wantPath) {
			t.Fatalf("expected abbreviated client config path %q; texts=%q", wantPath, tt.Texts())
		}
	}
	if tt.HasText(app.t("settings.mcp_permissions_title")) || tt.HasText(app.t("settings.mcp_audit_hint")) {
		t.Fatalf("clients tab rendered another tab's content: %q", tt.Texts())
	}

	if app.settingsMCPAuditLoaded || len(app.settingsMCPAudit) != 0 {
		t.Fatal("audit must not load before its tab is opened")
	}
	clickMCPTab(t, tt, app, "settings.mcp_tab_audit")
	if !app.settingsMCPAuditLoaded {
		t.Fatal("audit should load when its tab opens")
	}
	if !tt.HasText(app.t("settings.mcp_audit_empty")) || !tt.HasText(app.t("settings.mcp_audit_filter_all_clients")) {
		t.Fatalf("expected audit empty state and compact filters; texts=%q", tt.Texts())
	}
	if tt.HasText(app.t("settings.mcp_permissions_title")) || tt.HasText(app.t("settings.mcp_clients_section")) {
		t.Fatalf("audit tab rendered another tab's content: %q", tt.Texts())
	}
	_ = root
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
	if !tt.HasText(app.t("settings.mcp_add_documents")) || !tt.HasText("~/Documents") {
		t.Fatalf("expected local allowed-folder rows after enabling local read; texts=%q", tt.Texts())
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
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_manual_path"))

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

	docsLabel := app.t("settings.mcp_add_documents")
	docsRemove := app.tf("settings.mcp_remove_root", docsLabel)
	clickMCPAccessRole(t, tt, ui.RoleButton, docsRemove)
	rule, _ = eng.Config.MCP.HostRule("local")
	if containsString(rule.AllowedRoots, filepath.Join(root, "Documents")) {
		t.Fatalf("standard root wasn't removed: %#v", rule.AllowedRoots)
	}
	if !tt.HasText(app.tf("settings.mcp_authorized_roots_fmt", 0)) {
		t.Fatalf("remaining roots count not updated; texts=%q", tt.Texts())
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

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_configure"), 0)
	tt.Frame()
	if _, err := os.Stat(claudeCodeCfg); err != nil {
		t.Fatalf("Claude Code config not installed: %v", err)
	}
	claudeCodeSpec := mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientClaudeCode)
	if !claudeCodeSpec.Configured {
		t.Fatalf("Claude Code status was not refreshed: %+v", claudeCodeSpec)
	}
	if !tt.HasText(app.t("settings.mcp_client_configured")) || !tt.HasText(app.t("settings.mcp_client_reconfigure")) {
		t.Fatalf("expected Connected badge and Reconfigure action after install; texts=%q", tt.Texts())
	}

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_configure"), 1)
	if _, err := os.Stat(codexCfg); err != nil {
		t.Fatalf("Codex config not installed: %v", err)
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
	if !tt.HasText(app.tf("settings.mcp_clients_summary_fmt", 3, 4)) {
		t.Fatalf("configured summary not updated; texts=%q", tt.Texts())
	}

	app.applyMCPClient(claudeCodeSpec, false)
	tt.Frame()
	data, err := os.ReadFile(claudeCodeCfg)
	if err != nil {
		t.Fatalf("Claude Code config read: %v", err)
	}
	if strings.Contains(string(data), "sonar") {
		t.Fatalf("Claude Code sonar entry should be removed, file=%s", data)
	}
	claudeCodeSpec = mcpClientSpecByID(app.settingsMCPClients, clientcfg.ClientClaudeCode)
	if claudeCodeSpec.Configured {
		t.Fatal("Claude Code status stayed configured after removal")
	}
	if !tt.HasText(app.t("settings.mcp_client_not_configured")) {
		t.Fatal("expected Not configured badge after removal")
	}

	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_copy_json"), 0)
	if got := tt.Clipboard(); !strings.Contains(got, "mcpServers") || !strings.Contains(got, "sonar") {
		t.Fatalf("Copy JSON clipboard = %q", got)
	}
	clickMCPAccessRoleIndex(t, tt, ui.RoleButton, app.t("settings.mcp_client_copy_command"), 0)
	if got := tt.Clipboard(); !strings.Contains(got, "claude mcp add") {
		t.Fatalf("Copy Command clipboard = %q", got)
	}
}

func TestSettingsMCPAuditRowsRenderFromStore(t *testing.T) {
	app, eng, root := newMCPSettingsTestApp(t)
	ctx := context.Background()
	now := time.Now()
	records := []store.MCPAuditRecord{
		{Timestamp: now.Add(-20 * time.Second), ClientName: "Claude Code", ToolName: "sonar_read_file", HostID: "local", Path: filepath.Join(root, "Documents", "notes.txt"), Decision: "allowed"},
		{Timestamp: now.Add(-2 * time.Minute), ClientName: "Cursor", ToolName: "sonar_list_dir", HostID: "local", Path: filepath.Join(root, "Documents", ".env"), Decision: "denied", Reason: "policy: path is blocked by the sensitive path denylist"},
		{Timestamp: now.Add(-8 * time.Minute), ClientName: "Codex CLI", ToolName: "sonar_search", HostID: "local", Path: filepath.Join(root, "Documents", "private"), Decision: "error", Reason: "policy: path is outside the allowed roots"},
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
	if app.settingsMCPAuditCount != 3 {
		t.Fatalf("audit count = %d, want 3", app.settingsMCPAuditCount)
	}
	clickMCPTab(t, tt, app, "settings.mcp_tab_audit")
	for _, want := range []string{
		"Claude Code", app.t("settings.mcp_tool_read_file"), "notes.txt", app.t("settings.mcp_audit_decision_allowed"),
		"Cursor", app.t("settings.mcp_tool_list_dir"), ".env", app.t("settings.mcp_audit_decision_denied"),
		"Codex CLI", app.t("settings.mcp_tool_search"), "private", app.t("settings.mcp_audit_decision_error"),
		app.t("settings.mcp_reason_sensitive"), app.t("settings.mcp_reason_outside_roots"),
		app.t("settings.mcp_audit_detail_policy"), "policy: path is blocked by the sensitive path denylist",
		app.t("settings.mcp_audit_time_24h_label"), app.t("settings.mcp_audit_hint"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected audit text %q; texts=%q", want, tt.Texts())
		}
	}
	if len(app.settingsMCPAudit) != 3 {
		t.Fatalf("loaded %d audit rows, want 3", len(app.settingsMCPAudit))
	}
	clickMCPAccessRole(t, tt, ui.RoleRadio, app.t("settings.mcp_audit_decision_denied"))
	tt.Frame()
	if tt.HasText("notes.txt") || tt.HasText("private") || !tt.HasText(".env") {
		t.Fatalf("denied result filter did not isolate rows; texts=%q", tt.Texts())
	}
	clickMCPAccessRole(t, tt, ui.RoleRadio, app.t("settings.mcp_audit_filter_all"))
	tt.Frame()
	if !tt.HasText("notes.txt") || !tt.HasText("private") {
		t.Fatalf("clearing result filter did not restore rows; texts=%q", tt.Texts())
	}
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
		"AI 网关",
		"MCP",
		"运行中",
		"只读模式",
		"2 个客户端已接入",
		"网关",
		"权限",
		"AI 客户端",
		"审计",
		"监听端点",
		"本机 IPC",
		"stdio 桥接命令",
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
	if app.settingsMCPSubTab != mcpSettingsTabPermissions {
		t.Fatal("Chinese permissions tab did not open")
	}
	for _, want := range []string{"授权设备与目录", "默认仅开放指定目录", "本机", "应用数据源", "微信应用资源", "始终拦截敏感路径", "查看规则"} {
		if !tt.HasText(want) {
			t.Fatalf("permissions tab missing zh-CN content %q; texts=%q", want, tt.Texts())
		}
	}
	clickMCPAccessRole(t, tt, ui.RoleRadio, "只读")
	tt.Frame()
	if !tt.HasText("已授权 2 个文件夹") || !tt.HasText("~/Documents") || !tt.HasText("文稿") {
		t.Fatalf("expected zh-CN local folder rows; texts=%q", tt.Texts())
	}
	if countRoleButtons(tt, app.tf("settings.mcp_remove_root", app.t("settings.mcp_add_documents"))) != 1 {
		t.Fatal("expected zh-CN remove control for Documents root")
	}

	clickMCPAccessRole(t, tt, ui.RoleButton, "AI 客户端")
	tt.Frame()
	for _, want := range []string{"支持的客户端", "已接入 0 / 4", "一键配置", "~/.claude.json"} {
		if !tt.HasText(want) {
			t.Fatalf("clients tab missing zh-CN content %q; texts=%q", want, tt.Texts())
		}
	}
	clickMCPAccessRole(t, tt, ui.RoleButton, "审计")
	tt.Frame()
	if !app.settingsMCPAuditLoaded || !tt.HasText(app.t("settings.mcp_audit_empty")) {
		t.Fatalf("audit tab did not load empty state; texts=%q", tt.Texts())
	}
}

func TestSettingsMCPLocalFolderPickerAddsMultiple(t *testing.T) {
	app, eng, root := newMCPSettingsTestApp(t)
	customA := filepath.Join(root, "Projects")
	customB := filepath.Join(root, "Design")
	for _, dir := range []string{customA, customB} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	eng.Config.MCP.SetHostRule(config.MCPHostRule{HostID: "local", Permission: config.MCPHostPermRead})
	picks := 0
	app.pickMCPRootsFn = func(string) []string {
		picks++
		return []string{customA, customB, customA}
	}
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_custom"))
	tt.Frame()
	if picks != 1 {
		t.Fatalf("local root picker called %d times, want 1", picks)
	}
	if app.mcpRootPickerOpen {
		t.Fatal("local device must not open the remote root picker")
	}
	rule, _ := eng.Config.MCP.HostRule("local")
	if rule.Permission != config.MCPHostPermRead {
		t.Fatalf("local permission = %q, want read", rule.Permission)
	}
	if len(rule.AllowedRoots) != 2 || !containsString(rule.AllowedRoots, customA) || !containsString(rule.AllowedRoots, customB) {
		t.Fatalf("local allowed roots = %#v, want [%q %q]", rule.AllowedRoots, customA, customB)
	}
	if !tt.HasText(app.tf("settings.mcp_roots_added_fmt", 2)) || !tt.HasText(app.tf("settings.mcp_authorized_roots_fmt", 2)) {
		t.Fatalf("expected batch-added feedback and folder count; texts=%q", tt.Texts())
	}

	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_custom"))
	tt.Frame()
	rule, _ = eng.Config.MCP.HostRule("local")
	if len(rule.AllowedRoots) != 2 {
		t.Fatalf("duplicate picks changed roots: %#v", rule.AllowedRoots)
	}
	if !tt.HasText(app.t("settings.mcp_roots_already_added")) {
		t.Fatalf("expected already-added feedback; texts=%q", tt.Texts())
	}
}

func TestSettingsMCPRemoteDeviceFolderPicker(t *testing.T) {
	app, eng, _ := newMCPSettingsTestApp(t)
	remote := &stubRemoteProvider{
		id:      "remote-cf",
		name:    "cf",
		kind:    "ssh",
		homeDir: "/home/cf",
		online:  true,
		entries: []provider.Entry{
			{HostID: "remote-cf", Path: "/home/cf/Docs", Name: "Docs", IsDir: true},
			{HostID: "remote-cf", Path: "/home/cf/Pics", Name: "Pics", IsDir: true},
			{HostID: "remote-cf", Path: "/home/cf/notes.txt", Name: "notes.txt"},
		},
	}
	eng.Registry.Register(remote)
	eng.Config.MCP.SetHostRule(config.MCPHostRule{HostID: "remote-cf", Permission: config.MCPHostPermRead})
	app.pickMCPRootsFn = func(string) []string {
		t.Fatal("local folder picker must not open for a remote device")
		return nil
	}
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")

	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_custom"))
	if !app.mcpRootPickerOpen || app.mcpRootPicker == nil || app.mcpRootPicker.HostID != "remote-cf" {
		t.Fatalf("expected remote root picker for remote-cf, open=%v picker=%+v", app.mcpRootPickerOpen, app.mcpRootPicker)
	}
	waitSyncCondition(t, 3*time.Second, "remote MCP picker entries loaded", func() bool {
		return app.mcpRootPicker != nil && !app.mcpRootPicker.Loading && app.mcpRootPicker.Err == ""
	})
	tt.Frame()
	for _, want := range []string{app.tf("settings.mcp_root_picker_title", "cf"), "Docs", "Pics"} {
		if !tt.HasText(want) {
			t.Fatalf("remote picker missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("notes.txt") {
		t.Fatalf("remote picker should only list folders; texts=%q", tt.Texts())
	}

	clickMCPAccessRole(t, tt, ui.RoleCheckBox, "Docs")
	clickMCPAccessRole(t, tt, ui.RoleCheckBox, "Pics")
	tt.Frame()
	if got := app.mcpRootPicker.selectedPaths(); !sameStrings(got, []string{"/home/cf/Docs", "/home/cf/Pics"}) {
		t.Fatalf("selected remote paths = %#v", got)
	}
	clickMCPAccessRole(t, tt, ui.RoleButton, app.tf("settings.mcp_root_picker_add_selected", 2))
	tt.Frame()
	if app.mcpRootPickerOpen {
		t.Fatal("remote picker stayed open after confirm")
	}
	rule, _ := eng.Config.MCP.HostRule("remote-cf")
	if !sameStrings(rule.AllowedRoots, []string{"/home/cf/Docs", "/home/cf/Pics"}) {
		t.Fatalf("remote allowed roots = %#v", rule.AllowedRoots)
	}
	localRule, _ := eng.Config.MCP.HostRule("local")
	if len(localRule.AllowedRoots) != 0 {
		t.Fatalf("remote picker modified local roots: %#v", localRule.AllowedRoots)
	}
	if !tt.HasText(app.tf("settings.mcp_roots_added_fmt", 2)) {
		t.Fatalf("expected remote add feedback; texts=%q", tt.Texts())
	}

	// Opening again and confirming without checking any row adds the current directory.
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_custom"))
	waitSyncCondition(t, 3*time.Second, "remote MCP picker reopened", func() bool {
		return app.mcpRootPicker != nil && !app.mcpRootPicker.Loading && app.mcpRootPicker.Err == ""
	})
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_root_picker_add_current"))
	tt.Frame()
	rule, _ = eng.Config.MCP.HostRule("remote-cf")
	if len(rule.AllowedRoots) != 3 || !containsString(rule.AllowedRoots, "/home/cf") {
		t.Fatalf("remote current-folder add = %#v, want /home/cf", rule.AllowedRoots)
	}

	// Manual paths on a remote device are validated and stored on that remote host.
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_manual_path"))
	app.settingsMCPRootInput = "/home/cf/Projects"
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_path"))
	tt.Frame()
	rule, _ = eng.Config.MCP.HostRule("remote-cf")
	if len(rule.AllowedRoots) != 4 || !containsString(rule.AllowedRoots, "/home/cf/Projects") {
		t.Fatalf("remote manual root = %#v, want /home/cf/Projects", rule.AllowedRoots)
	}
	localRule, _ = eng.Config.MCP.HostRule("local")
	if len(localRule.AllowedRoots) != 0 {
		t.Fatalf("remote manual path modified local roots: %#v", localRule.AllowedRoots)
	}
}

func TestSettingsMCPRemoteDeviceOfflinePicker(t *testing.T) {
	app, eng, _ := newMCPSettingsTestApp(t)
	eng.Registry.Register(&stubRemoteProvider{
		id: "remote-off", name: "linux", kind: "daemon", homeDir: "/home/ops", online: false,
	})
	eng.Config.MCP.SetHostRule(config.MCPHostRule{HostID: "remote-off", Permission: config.MCPHostPermRead})
	app.OpenSettingsModal(SettingsTabMCP)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPTab(t, tt, app, "settings.mcp_tab_permissions")
	clickMCPAccessRole(t, tt, ui.RoleButton, app.t("settings.mcp_add_custom"))
	tt.Frame()
	if !app.mcpRootPickerOpen || app.mcpRootPicker == nil || !app.mcpRootPicker.Offline {
		t.Fatalf("offline remote picker state = open:%v picker:%+v", app.mcpRootPickerOpen, app.mcpRootPicker)
	}
	for _, want := range []string{
		app.tf("settings.mcp_root_picker_title", "linux"),
		app.t("settings.mcp_root_picker_offline"),
		app.t("settings.mcp_root_picker_reconnect"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("offline remote picker missing %q; texts=%q", want, tt.Texts())
		}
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
