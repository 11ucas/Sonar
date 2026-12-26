package mainwin

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func clickAccessRole(t *testing.T, tt *ui.Tester, role ui.Role, label string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, label)
	if !ok {
		t.Fatalf("expected role=%v label=%q", role, label)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

func selectS3ProviderOption(t *testing.T, app *App, tt *ui.Tester, optionLabel string) {
	t.Helper()
	if !app.s3ProviderOpen {
		curLabel, _, _ := app.s3PresetDisplayMeta(app.s3Preset)
		if err := tt.Click(curLabel); err != nil {
			t.Fatalf("click S3 provider dropdown trigger %q: %v", curLabel, err)
		}
		tt.Frame()
		if !app.s3ProviderOpen {
			t.Fatalf("expected clicking provider trigger %q to open dropdown", curLabel)
		}
		tt.Advance(450 * time.Millisecond)
	}
	if err := tt.Click(optionLabel); err != nil {
		t.Fatalf("click S3 provider option %q: %v", optionLabel, err)
	}
	tt.Frame()
	if app.s3ProviderOpen {
		t.Fatalf("expected selecting %q to close provider dropdown", optionLabel)
	}
	tt.Advance(450 * time.Millisecond)
}

func TestAddDeviceModalIconsAreMyGoCompatible(t *testing.T) {
	icons := []struct {
		name string
		svg  *ui.SVG
	}{
		{"IconDatabase", theme.IconDatabase},
		{"IconGlobe", theme.IconGlobe},
		{"IconServer", theme.IconServer},
		{"IconUser", theme.IconUser},
		{"IconKey", theme.IconKey},
		{"IconCheck", theme.IconCheck},
	}
	for _, ic := range icons {
		if unsup := ic.svg.Unsupported(); len(unsup) > 0 {
			t.Fatalf("%s uses SVG features unsupported by MyGo: %v", ic.name, unsup)
		}
		if img := ic.svg.Image(24, 24, color.White); img == nil || img.Bounds().Empty() {
			t.Fatalf("%s failed to rasterize", ic.name)
		}
	}
}

func TestAddDeviceModalRadioCardsOptionalityCheckboxesAndTooltips(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModal()
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	// Clean header title, close button, and no Device ID clutter in footer.
	if !tt.HasText(app.t("remote.title")) || tt.HasText("Device ID:") {
		t.Fatalf("expected unified Add Device title without Device ID footer clutter")
	}

	// Tier-1 device kind radio cards.
	daemonRadio, ok := tt.AccessByRole(ui.RoleRadio, app.t("remote.daemon"))
	if !ok || !daemonRadio.Checked {
		t.Fatalf("expected Sonar Connect radio card to be checked initially: ok=%v checked=%v", ok, daemonRadio.Checked)
	}
	if !hasAccessTooltip(tt, app.t("remote.connect_hint")) {
		t.Fatalf("expected Sonar Connect URL tooltip")
	}

	// Switch to Object Storage via radio card.
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.object_storage"))
	if app.addHostKind != "s3" {
		t.Fatalf("expected addHostKind=s3, got %q", app.addHostKind)
	}
	s3Radio, ok := tt.AccessByRole(ui.RoleRadio, app.t("remote.object_storage"))
	if !ok || !s3Radio.Checked {
		t.Fatalf("expected Object Storage radio card checked")
	}

	// Tier-2 provider dropdown + Tier-3 auth radio cards + optional badges + checkbox tooltips.
	if app.s3Preset != "aws" || !tt.HasText("AWS S3") {
		t.Fatalf("expected AWS S3 provider selected initially, got %q", app.s3Preset)
	}
	profileCard, ok := tt.AccessByRole(ui.RoleRadio, "AWS Profile")
	if !ok || !profileCard.Checked {
		t.Fatalf("expected AWS Profile auth card checked")
	}
	if !tt.HasText(app.t("remote.optional")) {
		t.Fatalf("expected Optional indicator on optional S3 fields")
	}
	if !hasAccessTooltip(tt, app.t("s3.prefix_tip")) || !hasAccessTooltip(tt, app.t("s3.profile_tip")) {
		t.Fatalf("expected S3 prefix and profile tooltips")
	}
	if !tt.HasText(app.t("s3.external_url")) || !hasAccessTooltip(tt, app.t("s3.external_url_tip")) {
		t.Fatalf("expected S3 external link base URL field and tooltip in the main form")
	}

	readOnlyCB, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.read_only"))
	if !ok || readOnlyCB.Checked || readOnlyCB.Description != app.t("s3.read_only_tip") {
		t.Fatalf("unexpected Read only checkbox: ok=%v checked=%v desc=%q", ok, readOnlyCB.Checked, readOnlyCB.Description)
	}
	pathStyleCB, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.path_style"))
	if !ok || pathStyleCB.Checked || pathStyleCB.Description != app.t("s3.path_style_tip") {
		t.Fatalf("unexpected Path style checkbox: ok=%v checked=%v desc=%q", ok, pathStyleCB.Checked, pathStyleCB.Description)
	}
	clickAccessRole(t, tt, ui.RoleCheckBox, app.t("s3.read_only"))
	if !app.s3Config.ReadOnly {
		t.Fatalf("expected clicking Read only checkbox to toggle state")
	}

	// Switch to Cloudflare R2: auto-selects manual keys, hides Region/Path style behind disclosure,
	// moves API Token note to tooltip, and shows temporary credentials checkbox with tooltip.
	selectS3ProviderOption(t, app, tt, "Cloudflare R2")
	if app.s3Preset != "r2" || !app.s3Config.Manual {
		t.Fatalf("expected R2 preset with manual keys, got preset=%q manual=%v", app.s3Preset, app.s3Config.Manual)
	}
	if tt.HasText(app.t("s3.r2_api_token_hint")) {
		t.Fatalf("R2 API token note should be in tooltip, not inline prose")
	}
	if !hasAccessTooltip(tt, app.t("s3.r2_access_key_tip")) {
		t.Fatalf("expected R2 Access Key ID tooltip")
	}
	advBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("s3.r2_advanced"))
	if !ok || advBtn.Expanded {
		t.Fatalf("expected collapsed R2 Advanced settings disclosure button: ok=%v expanded=%v", ok, advBtn.Expanded)
	}
	if tt.HasText(app.t("s3.region")) {
		t.Fatalf("expected R2 Region to be hidden while Advanced settings is collapsed")
	}
	clickAccessRole(t, tt, ui.RoleButton, app.t("s3.r2_advanced"))
	advBtn, ok = tt.AccessByRole(ui.RoleButton, app.t("s3.r2_advanced"))
	if !ok || !advBtn.Expanded || !tt.HasText(app.t("s3.region")) {
		t.Fatalf("expected R2 Advanced settings disclosure to expand Region")
	}
	tempCB, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.r2_temporary"))
	if !ok || tempCB.Checked || tempCB.Description != app.t("s3.r2_temporary_tip") {
		t.Fatalf("unexpected R2 temporary credentials checkbox: ok=%v desc=%q", ok, tempCB.Description)
	}
	clickAccessRole(t, tt, ui.RoleCheckBox, app.t("s3.r2_temporary"))
	if !app.s3R2Temporary {
		t.Fatalf("expected enabling temporary credentials checkbox to flip s3R2Temporary")
	}
	if !tt.HasText("Session Token") {
		t.Logf("s3R2Temporary=%v texts=%v", app.s3R2Temporary, tt.Texts())
		t.Fatalf("expected enabling temporary credentials to reveal Session Token")
	}

	// Switch to Custom S3: shows Conditional writes checkbox with tooltip.
	selectS3ProviderOption(t, app, tt, app.t("s3.custom"))
	if app.s3Preset != "custom" {
		t.Fatalf("expected custom S3 preset")
	}
	condCB, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.conditional"))
	if !ok || condCB.Description != app.t("s3.conditional_tip") {
		t.Fatalf("expected Conditional writes checkbox with tooltip: ok=%v desc=%q", ok, condCB.Description)
	}

	// Switch to Network Location -> SSH / SFTP: optional indicators, tooltips, and masked password input.
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.network_location"))
	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.ssh"))
	if app.addHostKind != "ssh" {
		t.Fatalf("expected addHostKind=ssh, got %q", app.addHostKind)
	}
	if !hasAccessTooltip(tt, app.t("remote.private_key_tip")) || !hasAccessTooltip(tt, app.t("remote.root_path_tip")) {
		t.Fatalf("expected SSH Private Key and Root Path tooltips")
	}
	foundPassword := false
	for _, info := range tt.AccessAll() {
		if info.Password && info.Placeholder == app.t("remote.password_ph") {
			foundPassword = true
			break
		}
	}
	if !foundPassword {
		t.Fatalf("expected SSH password field to be masked as a password input")
	}

	// Chinese localization check.
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("添加位置或设备") || !tt.HasText("可选") {
		t.Fatalf("expected Chinese Add Device title and Optional label")
	}

	// Close button dismisses modal.
	clickAccessRole(t, tt, ui.RoleButton, app.t("settings.close"))
	if app.addHostOpen {
		t.Fatalf("expected header close button to dismiss Add Device modal")
	}
}

func TestAddDeviceModalImportSSHPrivateKey(t *testing.T) {
	app, _, home := newSettingsDevicesTestApp(t)
	app.homeDir = home
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	chosenKey := filepath.Join(sshDir, "prod_ed25519")
	if err := os.WriteFile(chosenKey, []byte("dummy-key"), 0o600); err != nil {
		t.Fatal(err)
	}

	app.openAddHostModal()
	app.addHostKind = "ssh"
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	var gotDefault string
	var pickResult string
	var pickErr error
	app.pickSSHKeyFn = func(defaultPath string) (string, error) {
		gotDefault = defaultPath
		return pickResult, pickErr
	}

	// Selecting a key file updates the private key path and resolves ~/.ssh as default dir.
	pickResult = chosenKey
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.import_private_key"))
	if gotDefault != sshDir {
		t.Fatalf("expected default picker dir %q, got %q", sshDir, gotDefault)
	}
	if app.addHostSSHKey != chosenKey {
		t.Fatalf("expected addHostSSHKey=%q, got %q", chosenKey, app.addHostSSHKey)
	}

	// Canceling the dialog (empty result) keeps the existing key path intact.
	pickResult = ""
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.import_private_key"))
	if app.addHostSSHKey != chosenKey || app.addHostErr != "" {
		t.Fatalf("expected cancel to keep key=%q and no error, got key=%q err=%q", chosenKey, app.addHostSSHKey, app.addHostErr)
	}

	// Dialog errors surface cleanly in the modal error banner.
	pickErr = errors.New("dialog unavailable")
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.import_private_key"))
	if app.addHostErr != "dialog unavailable" || !tt.HasText("dialog unavailable") {
		t.Fatalf("expected picker error to surface, got %q", app.addHostErr)
	}

	// Chinese copy shows 导入私钥 button.
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "导入私钥"); !ok {
		t.Fatalf("expected Chinese 导入私钥 button")
	}
}

func TestAddDeviceModalDomesticCloudStoragePresets(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModal()
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.object_storage"))

	cases := []struct {
		presetKey     string
		providerID    string
		defaultRegion string
		derivedEP     string
		accessLabel   string
		secretLabel   string
		regionTipKey  string
		accessTipKey  string
		bucketTipKey  string
	}{
		{
			presetKey:     "s3.provider.aliyun_oss",
			providerID:    "aliyun-oss",
			defaultRegion: "cn-hangzhou",
			derivedEP:     "https://s3.oss-cn-hangzhou.aliyuncs.com",
			accessLabel:   "AccessKey ID",
			secretLabel:   "AccessKey Secret",
			regionTipKey:  "s3.aliyun_region_tip",
			accessTipKey:  "s3.aliyun_access_key_tip",
		},
		{
			presetKey:     "s3.provider.tencent_cos",
			providerID:    "tencent-cos",
			defaultRegion: "ap-guangzhou",
			derivedEP:     "https://cos.ap-guangzhou.myqcloud.com",
			accessLabel:   "SecretId",
			secretLabel:   "SecretKey",
			regionTipKey:  "s3.tencent_region_tip",
			accessTipKey:  "s3.tencent_access_key_tip",
			bucketTipKey:  "s3.tencent_bucket_tip",
		},
		{
			presetKey:     "s3.provider.qiniu_kodo",
			providerID:    "qiniu-kodo",
			defaultRegion: "cn-east-1",
			derivedEP:     "https://s3.cn-east-1.qiniucs.com",
			accessLabel:   "AccessKey",
			secretLabel:   "SecretKey",
			regionTipKey:  "s3.qiniu_region_tip",
			accessTipKey:  "s3.qiniu_access_key_tip",
		},
		{
			presetKey:     "s3.provider.volcengine_tos",
			providerID:    "volcengine-tos",
			defaultRegion: "cn-beijing",
			derivedEP:     "https://tos-s3-cn-beijing.volces.com",
			accessLabel:   "Access Key ID",
			secretLabel:   "Secret Access Key",
			regionTipKey:  "s3.volcengine_region_tip",
			accessTipKey:  "s3.volcengine_access_key_tip",
		},
	}

	for _, tc := range cases {
		t.Run(tc.providerID, func(t *testing.T) {
			selectS3ProviderOption(t, app, tt, app.t(tc.presetKey))
			if app.s3Preset != tc.providerID || app.s3Config.Provider != tc.providerID {
				t.Fatalf("expected preset=%q, got preset=%q cfg.Provider=%q", tc.providerID, app.s3Preset, app.s3Config.Provider)
			}
			if app.s3Config.Region != tc.defaultRegion || app.s3Config.PathStyle || app.s3Config.ConditionalWrites || !app.s3Config.Manual {
				t.Fatalf("unexpected defaults for %s: %+v", tc.providerID, app.s3Config)
			}
			if _, ok := tt.AccessByRole(ui.RoleRadio, "AWS Profile"); ok {
				t.Fatalf("expected AWS Profile auth toggle to be hidden for %s", tc.providerID)
			}
			if !tt.HasText(app.tf("s3.derived_endpoint", tc.derivedEP)) {
				t.Fatalf("expected derived endpoint preview %q for %s", tc.derivedEP, tc.providerID)
			}
			if !tt.HasText(tc.accessLabel) || !tt.HasText(tc.secretLabel) {
				t.Fatalf("expected vendor credential labels %q/%q for %s", tc.accessLabel, tc.secretLabel, tc.providerID)
			}
			if !hasAccessTooltip(tt, app.t(tc.regionTipKey)) || !hasAccessTooltip(tt, app.t(tc.accessTipKey)) {
				t.Fatalf("expected vendor region and access key tooltips for %s", tc.providerID)
			}
			if tc.bucketTipKey != "" && !hasAccessTooltip(tt, app.t(tc.bucketTipKey)) {
				t.Fatalf("expected bucket tooltip %q for %s", tc.bucketTipKey, tc.providerID)
			}

			// Advanced settings disclosure reveals Custom Endpoint, Path style, and Conditional writes.
			if tt.HasText(app.t("s3.custom_endpoint")) {
				t.Fatalf("expected Custom Endpoint to be hidden before expanding Advanced settings")
			}
			clickAccessRole(t, tt, ui.RoleButton, app.t("s3.advanced"))
			if !tt.HasText(app.t("s3.custom_endpoint")) {
				t.Fatalf("expected Custom Endpoint field inside expanded Advanced settings")
			}
			if _, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.path_style")); !ok {
				t.Fatalf("expected Path style checkbox inside Advanced settings")
			}
			if _, ok := tt.AccessByRole(ui.RoleCheckBox, app.t("s3.conditional")); !ok {
				t.Fatalf("expected Conditional writes checkbox inside Advanced settings")
			}

			// Temporary credentials checkbox toggles Session Token field.
			if tt.HasText("Session Token") {
				t.Fatalf("expected Session Token hidden until temporary credentials enabled")
			}
			clickAccessRole(t, tt, ui.RoleCheckBox, app.t("s3.temporary_credentials"))
			if !tt.HasText("Session Token") {
				t.Fatalf("expected Session Token shown after enabling temporary credentials")
			}
		})
	}

	// Verify Aliyun region normalization and invalid region error in prepareS3Config.
	app.selectS3Preset("aliyun-oss")
	app.s3Config.Bucket = "demo-bucket"
	app.s3Config.Region = "oss-cn-shanghai"
	app.s3Config.ExternalURL = " https://cdn.example.com/files/ "
	cfg, ok := app.prepareS3Config()
	if !ok || cfg.Region != "cn-shanghai" || cfg.Provider != "aliyun-oss" || !cfg.Manual || cfg.ExternalURL != "https://cdn.example.com/files" {
		t.Fatalf("expected Aliyun oss- region prefix and external URL to normalize cleanly, got ok=%v cfg=%+v err=%q", ok, cfg, app.addHostErr)
	}
	app.s3Config.ExternalURL = "ftp://cdn.example.com"
	if _, ok := app.prepareS3Config(); ok || app.addHostErr != app.t("s3.external_url_invalid") {
		t.Fatalf("expected invalid external URL to fail prepareS3Config, ok=%v err=%q", ok, app.addHostErr)
	}
	app.s3Config.ExternalURL = ""
	app.s3Config.Region = "bad/region"
	if _, ok := app.prepareS3Config(); ok || app.addHostErr == "" {
		t.Fatalf("expected invalid region slug to fail prepareS3Config")
	}

	// Chinese localization check for top-level card and all 4 domestic preset labels inside dropdown.
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	curLabel, _, _ := app.s3PresetDisplayMeta(app.s3Preset)
	if err := tt.Click(curLabel); err != nil {
		t.Fatalf("click S3 provider trigger %q: %v", curLabel, err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	for _, want := range []string{"对象存储", "阿里云 OSS", "腾讯云 COS", "七牛云 Kodo", "火山引擎 TOS"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Chinese label %q in Add Device modal", want)
		}
	}
}
