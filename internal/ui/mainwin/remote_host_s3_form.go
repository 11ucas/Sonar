package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"

	"strings"

	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) s3PresetDisplayMeta(id string) (label string, icon *ui.SVG, tint ui.Color) {
	p := a.palette
	switch id {
	case s3prov.ProviderAWS:
		return a.t("s3.provider.aws"), theme.IconDatabase, p.IconAmber
	case s3prov.ProviderR2:
		return a.t("s3.provider.r2"), theme.IconGlobe, p.IconAmber
	case s3prov.ProviderAliyunOSS:
		return a.t("s3.provider.aliyun_oss"), theme.IconCloud, p.IconAmber
	case s3prov.ProviderTencentCOS:
		return a.t("s3.provider.tencent_cos"), theme.IconCloud, p.IconBlue
	case s3prov.ProviderQiniuKodo:
		return a.t("s3.provider.qiniu_kodo"), theme.IconCloud, p.IconCyan
	case s3prov.ProviderVolcengineTOS:
		return a.t("s3.provider.volcengine_tos"), theme.IconCloud, p.IconIndigo
	default:
		return a.t("s3.custom"), theme.IconServer, p.IconBlue
	}
}

func (a *App) s3ProviderFieldHints(id string) (regionTip, bucketPh, bucketTip, accessLabel, secretLabel, accessTip string) {
	bucketPh = "my-bucket"
	accessLabel, secretLabel = "Access Key", "Secret Key"
	switch id {
	case s3prov.ProviderR2:
		accessLabel, secretLabel = "Access Key ID", "Secret Access Key"
		accessTip = a.t("s3.r2_access_key_tip")
	case s3prov.ProviderAliyunOSS:
		regionTip = a.t("s3.aliyun_region_tip")
		accessLabel, secretLabel = "AccessKey ID", "AccessKey Secret"
		accessTip = a.t("s3.aliyun_access_key_tip")
	case s3prov.ProviderTencentCOS:
		bucketPh = "my-bucket-1250000000"
		bucketTip = a.t("s3.tencent_bucket_tip")
		regionTip = a.t("s3.tencent_region_tip")
		accessLabel, secretLabel = "SecretId", "SecretKey"
		accessTip = a.t("s3.tencent_access_key_tip")
	case s3prov.ProviderQiniuKodo:
		regionTip = a.t("s3.qiniu_region_tip")
		accessLabel, secretLabel = "AccessKey", "SecretKey"
		accessTip = a.t("s3.qiniu_access_key_tip")
	case s3prov.ProviderVolcengineTOS:
		regionTip = a.t("s3.volcengine_region_tip")
		accessLabel, secretLabel = "Access Key ID", "Secret Access Key"
		accessTip = a.t("s3.volcengine_access_key_tip")
	}
	return
}

func (a *App) viewS3ProviderSelect(c *ui.Context) {
	allPresets := s3prov.Presets()
	curID := a.s3Preset
	selVal := curID
	options := make([]lg.SelectOption, 0, len(allPresets))
	for _, preset := range allPresets {
		optLabel, optIcon, _ := a.s3PresetDisplayMeta(preset.ID)
		options = append(options, lg.SelectOption{Value: preset.ID, Label: optLabel, Icon: optIcon})
	}

	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, "s3-provider", a.t("s3.provider_group"), false, "", "", nil, nil)
		scope := a.glassScope(c)
		lg.Select(c.Key("s3-provider-select"), &selVal, []lg.SelectGroup{{Options: options}}, lg.SelectOptions{
			Scope:    &scope,
			Label:    a.t("s3.provider_group"),
			Width:    520,
			Disabled: a.addHostBusy,
			OnOpenChange: func(open bool) {
				a.s3ProviderOpen = open
			},
			TriggerLeading: func(lc *ui.Context, value string) {
				_, icon, tint := a.s3PresetDisplayMeta(value)
				if icon != nil {
					ui.Icon(lc, icon).Size(18, 18).TextColor(tint)
				}
			},
		})
		if !a.addHostBusy && selVal != curID {
			a.selectS3Preset(selVal)
		}
	})
}

func (a *App) viewS3ConnectionFields(c *ui.Context) {
	p := a.palette
	cfg := &a.s3Config
	a.viewS3ProviderSelect(c)

	activePreset, _ := s3prov.PresetByID(a.s3Preset)
	r2 := a.s3Preset == s3prov.ProviderR2
	autoEP := activePreset.AutoEndpoint
	hasAdvanced := r2 || autoEP
	usesTempToggle := s3UsesTemporaryToggle(a.s3Preset)
	regionTip, bucketPh, bucketTip, accessLabel, secretLabel, accessTip := a.s3ProviderFieldHints(a.s3Preset)

	if a.s3Preset == s3prov.ProviderAWS || autoEP {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(2).MinWidth(0).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-name",
					label:       a.t("remote.display_name"),
					val:         &a.addHostName,
					placeholder: a.t("remote.display_name_ph"),
					optional:    true,
				})
			})
			ui.Box(c).Width(172).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-region",
					label:       a.t("s3.region"),
					val:         &cfg.Region,
					placeholder: activePreset.DefaultRegion,
					tip:         regionTip,
				})
			})
		})
		if autoEP && strings.TrimSpace(cfg.Endpoint) == "" {
			if derived := s3prov.DeriveEndpoint(a.s3Preset, cfg.Region); derived != "" {
				ui.Text(c, a.tf("s3.derived_endpoint", derived)).
					Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			}
		}
	} else {
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-name",
			label:       a.t("remote.display_name"),
			val:         &a.addHostName,
			placeholder: a.t("remote.display_name_ph"),
			optional:    true,
		})
	}

	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "s3-bucket",
			label:       a.t("s3.bucket"),
			val:         &cfg.Bucket,
			placeholder: bucketPh,
			tip:         bucketTip,
		},
		modalFieldSpec{
			key:         "s3-prefix",
			label:       a.t("s3.prefix"),
			val:         &cfg.Prefix,
			placeholder: "photos/",
			optional:    true,
			tip:         a.t("s3.prefix_tip"),
		},
	)

	a.viewModalField(c, modalFieldSpec{
		key:         "s3-external-url",
		label:       a.t("s3.external_url"),
		val:         &cfg.ExternalURL,
		placeholder: "https://cdn.example.com/files",
		optional:    true,
		tip:         a.t("s3.external_url_tip"),
	})

	switch a.s3Preset {
	case s3prov.ProviderR2:
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-r2-endpoint",
			label:       "S3 API Endpoint",
			val:         &cfg.Endpoint,
			placeholder: "https://<account-id>.r2.cloudflarestorage.com",
		})
	case s3prov.ProviderCustom:
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(2).MinWidth(0).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-endpoint",
					label:       "Endpoint",
					val:         &cfg.Endpoint,
					placeholder: "https://…",
				})
			})
			ui.Box(c).Width(152).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-region",
					label:       a.t("s3.region"),
					val:         &cfg.Region,
					placeholder: "us-east-1",
				})
			})
		})
	}

	ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
		a.viewModalCheckbox(c, "s3-read-only", a.t("s3.read_only"), a.t("s3.read_only_tip"), &cfg.ReadOnly)
		if !hasAdvanced {
			a.viewModalCheckbox(c, "s3-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
		}
		if a.s3Preset == s3prov.ProviderCustom {
			a.viewModalCheckbox(c, "s3-conditional", a.t("s3.conditional"), a.t("s3.conditional_tip"), &cfg.ConditionalWrites)
		}
		if hasAdvanced {
			ui.Spacer(c)
			advLabel := a.t("s3.advanced")
			if r2 {
				advLabel = a.t("s3.r2_advanced")
			}
			icon := theme.IconChevronRight
			if a.s3R2Advanced {
				icon = theme.IconChevronDown
			}
			adv := a.glassButton(c, "s3-r2-advanced", advLabel, glassControlNeutral, icon, true).
				Expanded(a.s3R2Advanced).Disabled(a.addHostBusy)
			if adv.Clicked() && !a.addHostBusy {
				a.s3R2Advanced = !a.s3R2Advanced
			}
		}
	})

	if hasAdvanced && a.s3R2Advanced {
		if r2 {
			ui.Row(c).FillWidth().Padding(10, 12).Gap(14).Radius(8).AlignItems(ui.End).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					a.viewModalField(c, modalFieldSpec{
						key:         "s3-r2-region",
						label:       a.t("s3.region"),
						val:         &cfg.Region,
						placeholder: "auto",
					})
				})
				ui.Box(c).PaddingBottom(4).Children(func() {
					a.viewModalCheckbox(c, "s3-r2-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
				})
			})
		} else {
			derivedPh := s3prov.DeriveEndpoint(a.s3Preset, cfg.Region)
			if derivedPh == "" {
				derivedPh = s3prov.DeriveEndpoint(a.s3Preset, activePreset.DefaultRegion)
			}
			ui.Column(c).FillWidth().Padding(10, 12).Gap(10).Radius(8).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-override-endpoint",
					label:       a.t("s3.custom_endpoint"),
					val:         &cfg.Endpoint,
					placeholder: derivedPh,
					optional:    true,
					tip:         a.t("s3.custom_endpoint_tip"),
				})
				ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
					a.viewModalCheckbox(c, "s3-adv-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
					a.viewModalCheckbox(c, "s3-adv-conditional", a.t("s3.conditional"), a.t("s3.conditional_tip"), &cfg.ConditionalWrites)
				})
			})
		}
	}

	ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

	if activePreset.ManualOnly {
		cfg.Manual = true
	} else {
		authMode := "profile"
		if cfg.Manual {
			authMode = "manual"
		}
		ui.RadioGroup(c, func() {
			curProfile := authMode
			if a.viewCompactRadioCard(c, "s3-auth:profile", &curProfile, "profile", theme.IconUser, "AWS Profile", p.IconIndigo) && !a.addHostBusy {
				cfg.Manual = false
			}
			curManual := authMode
			if a.viewCompactRadioCard(c, "s3-auth:manual", &curManual, "manual", theme.IconKey, a.t("s3.manual"), p.IconCyan) && !a.addHostBusy {
				cfg.Manual = true
			}
		}).Row().FillWidth().Gap(8).Label(a.t("s3.auth_group"))
	}

	if cfg.Manual {
		accessPlaceholder := ""
		secretPlaceholder := ""
		tokenPlaceholder := ""
		if a.addHostMode == "edit" && a.addHostS3HasCredentials {
			accessPlaceholder = a.t("remote.keep_credentials")
			secretPlaceholder = a.t("remote.keep_credentials")
			tokenPlaceholder = a.t("remote.keep_credentials")
		}
		if usesTempToggle && tokenPlaceholder == "" {
			tokenPlaceholder = a.t("s3.r2_session_token_hint")
		}
		a.viewModalFieldPair(c,
			modalFieldSpec{
				key:         "s3-access-key",
				label:       accessLabel,
				val:         &a.s3Credentials.AccessKey,
				placeholder: accessPlaceholder,
				tip:         accessTip,
			},
			modalFieldSpec{
				key:         "s3-secret-key",
				label:       secretLabel,
				val:         &a.s3Credentials.SecretKey,
				placeholder: secretPlaceholder,
				password:    true,
			},
		)
		if usesTempToggle {
			tempLabel := a.t("s3.temporary_credentials")
			tempTip := a.t("s3.temporary_tip")
			if r2 {
				tempLabel = a.t("s3.r2_temporary")
				tempTip = a.t("s3.r2_temporary_tip")
			}
			a.viewModalCheckbox(c, "s3-r2-temporary", tempLabel, tempTip, &a.s3R2Temporary)
		}
		if !usesTempToggle || a.s3R2Temporary {
			a.viewModalField(c, modalFieldSpec{
				key:         "s3-session-token",
				label:       "Session Token",
				val:         &a.s3Credentials.SessionToken,
				placeholder: tokenPlaceholder,
				optional:    !usesTempToggle,
				password:    true,
				tip:         a.t("s3.session_token_tip"),
			})
		}
	} else {
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-profile",
			label:       "AWS Profile",
			val:         &cfg.Profile,
			placeholder: "default",
			optional:    true,
			tip:         a.t("s3.profile_tip"),
		})
	}
}
