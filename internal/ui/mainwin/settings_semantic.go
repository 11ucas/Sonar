package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/semantic"
	"github.com/egoist/mygo/ui"
)

// SetOnSemanticConfigChanged registers a callback notified after semantic
// settings are saved/normalized (used by tests and host integrations).
func (a *App) SetOnSemanticConfigChanged(fn func(config.SemanticConfig)) {
	a.onSemanticConfigChanged = fn
}

func (a *App) initSemanticSettingsInput() {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := config.NormalizeSemanticConfig(a.eng.Config.Semantic)
	a.settingsSemanticProvider = cfg.Provider
	a.settingsSemanticEndpoint = cfg.Endpoint
	a.settingsSemanticModel = cfg.Model
	a.settingsSemanticAPIKey = cfg.APIKey
	a.settingsSemanticFeedback = ""
	a.settingsSemanticFeedbackErr = false
}

func (a *App) semanticConfigFromInputs() config.SemanticConfig {
	cfg := config.DefaultSemanticConfig()
	if a.eng != nil && a.eng.Config != nil {
		cfg = a.eng.Config.Semantic
	}
	cfg.Provider = a.settingsSemanticProvider
	cfg.Endpoint = a.settingsSemanticEndpoint
	cfg.Model = a.settingsSemanticModel
	cfg.APIKey = a.settingsSemanticAPIKey
	return config.NormalizeSemanticConfig(cfg)
}

func (a *App) saveSemanticConfig(cfg config.SemanticConfig) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg = config.NormalizeSemanticConfig(cfg)
	a.eng.SetSemanticConfig(cfg)
	a.settingsSemanticProvider = cfg.Provider
	a.settingsSemanticEndpoint = cfg.Endpoint
	a.settingsSemanticModel = cfg.Model
	a.settingsSemanticAPIKey = cfg.APIKey
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	if a.onSemanticConfigChanged != nil {
		a.onSemanticConfigChanged(cfg)
	}
}

// SaveSemanticConfigFromInputs persists the edited provider fields and applies
// them to the live semantic manager.
func (a *App) SaveSemanticConfigFromInputs() {
	cfg := a.semanticConfigFromInputs()
	a.saveSemanticConfig(cfg)
	a.settingsSemanticFeedback = a.t("settings.semantic_saved")
	a.settingsSemanticFeedbackErr = false
}

// SetSemanticEnabled toggles semantic search live, using current input fields.
func (a *App) SetSemanticEnabled(enabled bool) {
	cfg := a.semanticConfigFromInputs()
	cfg.Enabled = enabled
	a.saveSemanticConfig(cfg)
}

// SemanticStatus returns the engine semantic status snapshot.
func (a *App) SemanticStatus() semantic.Status {
	if a.eng == nil {
		return semantic.Status{}
	}
	return a.eng.SemanticStatus()
}

func (a *App) viewSettingsSemantic(c *ui.Context) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.settingsSemanticProvider == "" && a.settingsSemanticEndpoint == "" && a.settingsSemanticModel == "" {
		a.initSemanticSettingsInput()
	}
	p := a.palette
	cfg := config.NormalizeSemanticConfig(a.eng.Config.Semantic)
	status := a.SemanticStatus()

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Overview + enable + privacy note
			ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
				ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, a.t("settings.semantic_title")).FontSize(13).FontWeight(600).
							TextColor(p.TextPrimary).Grow(1)
						a.viewSemanticStatusBadge(c, status)
					})
					ui.Text(c, a.t("settings.semantic_desc")).FontSize(11.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
						a.viewMCPMetaChip(c, a.tf("settings.semantic_status_chunks", status.IndexedChunks, status.IndexedFiles),
							p.TextSecondary, p.BgKbd)
						if !status.LastRun.IsZero() {
							a.viewMCPMetaChip(c, a.tf("settings.semantic_last_run", status.LastRun.Local().Format("2006-01-02 15:04")),
								p.TextMuted, p.BgKbd)
						}
					})
					if status.LastError != "" {
						ui.Text(c, a.tf("settings.semantic_last_error", status.LastError)).
							FontSize(11).TextColor(p.AccentDanger)
					}
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.semantic_enable")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.semantic_enable_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:semantic-enabled", a.t("settings.semantic_enable"), cfg.Enabled); changed {
							a.SetSemanticEnabled(next)
							a.settingsSemanticFeedback = a.t("settings.semantic_saved")
							a.settingsSemanticFeedbackErr = false
						}
					})
				})
				ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				ui.Row(c).FillWidth().Padding(11, 16).Gap(8).Children(func() {
					ui.Text(c, a.t("settings.semantic_privacy_note")).FontSize(11).TextColor(p.TextMuted)
				})
			})

			// Provider/endpoint/model configuration
			ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
				Padding(14, 16).Gap(12).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.semantic_field_provider")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					})
					providers := []string{config.SemanticProviderOllama, config.SemanticProviderOpenAICompatible}
					providerIdx := 0
					if config.NormalizeSemanticProvider(a.settingsSemanticProvider) == config.SemanticProviderOpenAICompatible {
						providerIdx = 1
					}
					if a.glassSegmented(c, "semantic-provider", &providerIdx, []string{
						a.t("settings.semantic_provider_ollama"),
						a.t("settings.semantic_provider_openai"),
					}, a.t("settings.semantic_field_provider")) {
						oldProvider := config.NormalizeSemanticProvider(a.settingsSemanticProvider)
						newProvider := providers[providerIdx]
						if oldProvider != newProvider {
							switch oldProvider {
							case config.SemanticProviderOllama:
								if a.settingsSemanticEndpoint == config.DefaultSemanticOllamaEndpoint {
									a.settingsSemanticEndpoint = config.DefaultSemanticOpenAIEndpoint
								}
								if a.settingsSemanticModel == config.DefaultSemanticOllamaModel {
									a.settingsSemanticModel = config.DefaultSemanticOpenAIModel
								}
							default:
								if a.settingsSemanticEndpoint == config.DefaultSemanticOpenAIEndpoint {
									a.settingsSemanticEndpoint = config.DefaultSemanticOllamaEndpoint
								}
								if a.settingsSemanticModel == config.DefaultSemanticOpenAIModel {
									a.settingsSemanticModel = config.DefaultSemanticOllamaModel
								}
							}
						}
						a.settingsSemanticProvider = newProvider
					}
				})

				a.viewSemanticField(c, "semantic-endpoint", a.t("settings.semantic_field_endpoint"),
					a.t("settings.semantic_field_endpoint_desc"), &a.settingsSemanticEndpoint,
					config.NormalizeSemanticEndpoint(a.settingsSemanticEndpoint, a.settingsSemanticProvider))
				a.viewSemanticField(c, "semantic-model", a.t("settings.semantic_field_model"),
					a.t("settings.semantic_field_model_desc"), &a.settingsSemanticModel,
					a.settingsSemanticModel)
				a.viewSemanticField(c, "semantic-api-key", a.t("settings.semantic_field_api_key"),
					a.t("settings.semantic_field_api_key_desc"), &a.settingsSemanticAPIKey,
					a.t("settings.semantic_field_api_key"))

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					if save := a.glassButton(c, "semantic-save", a.t("settings.semantic_save"), glassControlAccent, nil, true); save.Clicked() {
						a.SaveSemanticConfigFromInputs()
					}
					if strings.TrimSpace(a.settingsSemanticFeedback) != "" {
						color := p.AccentSuccess
						if a.settingsSemanticFeedbackErr {
							color = p.AccentDanger
						}
						ui.Text(c, a.settingsSemanticFeedback).FontSize(11.5).TextColor(color)
					}
				})
			})
		})
	})
}

func (a *App) viewSemanticField(c *ui.Context, key, label, desc string, value *string, placeholder string) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
		ui.Text(c, desc).FontSize(11).TextColor(p.TextMuted)
		a.glassTextField(c, key, value, label, placeholder).FillWidth()
	})
}

func (a *App) viewSemanticStatusBadge(c *ui.Context, status semantic.Status) {
	p := a.palette
	label := a.t("settings.semantic_status_disabled")
	fg := p.TextMuted
	bg := p.BgKbd
	dot := p.TextMuted
	switch {
	case !status.Enabled:
		label = a.t("settings.semantic_status_disabled")
	case status.Running:
		label = a.t("settings.semantic_status_indexing")
		fg = p.TechBlue
		bg = p.TechBlue.Alpha(0.12)
		dot = p.TechBlue
	case status.LastError != "" && !status.Available:
		label = a.t("settings.semantic_status_unavailable")
		fg = p.AccentDanger
		bg = p.AccentDanger.Alpha(0.12)
		dot = p.AccentDanger
	case status.Available:
		label = a.t("settings.semantic_status_ready")
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
		dot = p.AccentSuccess
	default:
		label = a.t("settings.semantic_status_starting")
	}
	badge := ui.Row(c).Padding(3, 8).Radius(99).Background(bg).AlignItems(ui.Center).Gap(5)
	badge.Children(func() {
		ui.Box(c).Size(5, 5).Radius(99).Background(dot)
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
	})
}
