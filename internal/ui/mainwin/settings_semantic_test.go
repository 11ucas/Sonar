package mainwin

import (
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/egoist/mygo/ui"
)

func TestSettingsSemanticPageShowsControlsStatusAndPrivacyNote(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.OpenSettingsModal(SettingsTabSemantic)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	if app.settingsTab != SettingsTabSemantic {
		t.Fatalf("settingsTab = %q, want %q", app.settingsTab, SettingsTabSemantic)
	}
	if eng.Config.Semantic.Enabled {
		t.Fatal("semantic search must render disabled by default")
	}
	for _, want := range []string{
		app.t("settings.cat_semantic"),
		app.t("settings.semantic_title"),
		app.t("settings.semantic_desc"),
		app.t("settings.semantic_privacy_note"),
		app.t("settings.semantic_status_disabled"),
		app.tf("settings.semantic_status_chunks", 0, 0),
		app.t("settings.semantic_field_provider"),
		app.t("settings.semantic_field_endpoint"),
		app.t("settings.semantic_field_model"),
		app.t("settings.semantic_field_api_key"),
		app.t("settings.semantic_save"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in semantic settings; texts=%q", want, tt.Texts())
		}
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.semantic_enable")); !ok {
		t.Fatal("missing semantic enable switch")
	}
	for _, field := range []string{
		app.t("settings.semantic_field_endpoint"),
		app.t("settings.semantic_field_model"),
		app.t("settings.semantic_field_api_key"),
	} {
		if _, ok := findAccessRole(tt, ui.RoleTextField, field); !ok {
			t.Fatalf("missing semantic text field %q", field)
		}
	}
	if _, ok := findAccessRole(tt, ui.RoleButton, app.t("settings.semantic_save")); !ok {
		t.Fatal("missing semantic save button")
	}
}

func TestSettingsSemanticToggleAndSaveUpdateEngineManagerAndConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = true
	var got []config.SemanticConfig
	app.SetOnSemanticConfigChanged(func(cfg config.SemanticConfig) {
		got = append(got, cfg)
	})
	app.OpenSettingsModal(SettingsTabSemantic)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	// Toggle enable through the switch.
	info, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.semantic_enable"))
	if !ok {
		t.Fatal("missing enable switch")
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if !eng.Config.Semantic.Enabled {
		t.Fatal("enable switch did not update config")
	}
	if len(got) != 1 || !got[0].Enabled {
		t.Fatalf("enable callback = %+v", got)
	}
	if !app.SemanticStatus().Enabled {
		t.Fatalf("engine semantic manager not enabled: %+v", app.SemanticStatus())
	}

	// Edit provider fields (via state inputs) and save through the UI button.
	app.settingsSemanticProvider = config.SemanticProviderOpenAICompatible
	app.settingsSemanticEndpoint = "http://127.0.0.1:9999/v1/"
	app.settingsSemanticModel = "bge-m3"
	app.settingsSemanticAPIKey = "sk-ui"
	tt.Frame()
	save, ok := findAccessRole(tt, ui.RoleButton, app.t("settings.semantic_save"))
	if !ok {
		t.Fatal("missing save button")
	}
	if save.Bounds.W <= 0 || save.Bounds.H <= 0 {
		tt.Scroll(640, 450, 0, 2000)
		tt.Frame()
		save, ok = findAccessRole(tt, ui.RoleButton, app.t("settings.semantic_save"))
		if !ok {
			t.Fatal("missing save button after scroll")
		}
	}
	tt.ClickAt(save.Bounds.X+save.Bounds.W/2, save.Bounds.Y+save.Bounds.H/2)
	tt.Frame()
	want := config.SemanticConfig{
		Enabled:         true,
		Provider:        config.SemanticProviderOpenAICompatible,
		Endpoint:        "http://127.0.0.1:9999/v1",
		Model:           "bge-m3",
		APIKey:          "sk-ui",
		TimeoutMs:       eng.Config.Semantic.TimeoutMs,
		ChunkSize:       eng.Config.Semantic.ChunkSize,
		ChunkOverlap:    eng.Config.Semantic.ChunkOverlap,
		MaxFilesPerRun:  eng.Config.Semantic.MaxFilesPerRun,
		MaxChunksPerRun: eng.Config.Semantic.MaxChunksPerRun,
		MaxBytesPerRun:  eng.Config.Semantic.MaxBytesPerRun,
		ThrottleMs:      eng.Config.Semantic.ThrottleMs,
	}
	if eng.Config.Semantic != want {
		t.Fatalf("engine config semantic = %+v, want %+v", eng.Config.Semantic, want)
	}
	if len(got) != 2 || got[1] != want {
		t.Fatalf("save callback = %+v", got)
	}
	if !tt.HasText(app.t("settings.semantic_saved")) {
		t.Fatalf("missing saved feedback; texts=%q", tt.Texts())
	}

	// Disable toggle stops and updates status.
	tt.Frame()
	info, ok = findAccessRole(tt, ui.RoleSwitch, app.t("settings.semantic_enable"))
	if !ok {
		t.Fatal("missing enable switch after save")
	}
	if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		tt.Scroll(640, 450, 0, -2000)
		tt.Frame()
		info, _ = findAccessRole(tt, ui.RoleSwitch, app.t("settings.semantic_enable"))
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if eng.Config.Semantic.Enabled {
		t.Fatal("switch did not disable semantic search")
	}
	if app.SemanticStatus().Enabled {
		t.Fatal("manager still enabled after toggle off")
	}

	// Config is persisted asynchronously; verify the saved semantic section.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		loaded, err := config.Load()
		if err == nil && !loaded.Semantic.Enabled && loaded.Semantic.Provider == config.SemanticProviderOpenAICompatible &&
			loaded.Semantic.Endpoint == "http://127.0.0.1:9999/v1" && loaded.Semantic.Model == "bge-m3" &&
			loaded.Semantic.APIKey == "sk-ui" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	loaded, _ := config.Load()
	if strings.TrimSpace(loaded.Semantic.Model) != "bge-m3" {
		t.Fatalf("semantic settings were not persisted: %+v", loaded.Semantic)
	}
}
