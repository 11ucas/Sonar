package theme

import "github.com/egoist/mygo/ui"

// Palette defines the monochrome minimalist color tokens from docs/ui-design.md.
type Palette struct {
	Name          string
	Dark          bool
	CanvasHex     string
	BgCanvas      ui.Color
	BgSidebar     ui.Color
	BgElevated    ui.Color
	BgHover       ui.Color
	BgActive      ui.Color
	BgInput       ui.Color
	BgKbd         ui.Color
	BorderSubtle  ui.Color
	BorderDefault ui.Color
	BorderStrong  ui.Color
	TextPrimary   ui.Color
	TextSecondary ui.Color
	TextMuted     ui.Color
	TextMatch     ui.Color

	// Settings content surfaces. Settings live inside the content pane rather
	// than in their own sidebar: the page and inner menu share one surface and
	// cards sit slightly above it.
	SettingsPage       ui.Color
	SettingsCard       ui.Color
	SettingsCardHover  ui.Color
	SettingsCardBorder ui.Color
	SettingsDivider    ui.Color
	AccentInfo         ui.Color
	AccentInfoBg       ui.Color
	AccentSuccess      ui.Color
	AccentWarning      ui.Color
	AccentDanger       ui.Color

	// Tech-blue tokens for new-version capsule, update actions, and circular progress ring
	TechBlue      ui.Color
	TechBlueHover ui.Color
	TechBlueBg    ui.Color
	TechBlueText  ui.Color

	// Curated low-saturation sidebar icon tints (monochrome-friendly)
	IconBrand   ui.Color
	IconBlue    ui.Color
	IconIndigo  ui.Color
	IconViolet  ui.Color
	IconTeal    ui.Color
	IconAmber   ui.Color
	IconRose    ui.Color
	IconCyan    ui.Color
	IconFolderT ui.Color
}

var Dark = Palette{
	Name:          "dark",
	Dark:          true,
	CanvasHex:     "#0D0E10",
	BgCanvas:      ui.Hex("#0D0E10"),
	BgSidebar:     ui.Hex("#121315"),
	BgElevated:    ui.Hex("#1A1B1E"),
	BgHover:       ui.Hex("#1F2125"),
	BgActive:      ui.Hex("#26282D"),
	BgInput:       ui.Hex("#121316"),
	BgKbd:         ui.Hex("#222429"),
	BorderSubtle:  ui.Hex("#1F2125"),
	BorderDefault: ui.Hex("#2A2C32"),
	BorderStrong:  ui.Hex("#3B3E46"),
	TextPrimary:   ui.Hex("#ECEEF1"),
	TextSecondary: ui.Hex("#9A9EA8"),
	TextMuted:     ui.Hex("#666A73"),
	TextMatch:     ui.Hex("#FFFFFF"),

	SettingsPage:       ui.Hex("#18191C"),
	SettingsCard:       ui.Hex("#202226"),
	SettingsCardHover:  ui.Hex("#272A2F"),
	SettingsCardBorder: ui.Hex("#2D3036"),
	SettingsDivider:    ui.Hex("#2A2D33"),

	AccentInfo:    ui.Hex("#7CA4FF"),
	AccentInfoBg:  ui.Hex("#4C7BF02B"),
	AccentSuccess: ui.Hex("#3FB978"),
	AccentWarning: ui.Hex("#D4A72C"),
	AccentDanger:  ui.Hex("#E04F5F"),
	TechBlue:      ui.Hex("#1E88FF"),
	TechBlueHover: ui.Hex("#3B9BFF"),
	TechBlueBg:    ui.Hex("#1E88FF26"),
	TechBlueText:  ui.Hex("#60B2FF"),
	IconBrand:     ui.Hex("#7AA2F7"),
	IconBlue:      ui.Hex("#6EA8F5"),
	IconIndigo:    ui.Hex("#8B9CF4"),
	IconViolet:    ui.Hex("#A58DF5"),
	IconTeal:      ui.Hex("#52BF9E"),
	IconAmber:     ui.Hex("#DCA754"),
	IconRose:      ui.Hex("#E07E98"),
	IconCyan:      ui.Hex("#74B2C9"),
	IconFolderT:   ui.Hex("#7D93B3"),
}

var Light = Palette{
	Name:          "light",
	Dark:          false,
	CanvasHex:     "#FFFFFF",
	BgCanvas:      ui.Hex("#FFFFFF"),
	BgSidebar:     ui.Hex("#F6F7F8"),
	BgElevated:    ui.Hex("#FFFFFF"),
	BgHover:       ui.Hex("#F0F1F3"),
	BgActive:      ui.Hex("#E6E8EC"),
	BgInput:       ui.Hex("#F3F4F6"),
	BgKbd:         ui.Hex("#ECEEF1"),
	BorderSubtle:  ui.Hex("#EBECEF"),
	BorderDefault: ui.Hex("#DCDFE4"),
	BorderStrong:  ui.Hex("#C2C6CE"),
	TextPrimary:   ui.Hex("#141518"),
	TextSecondary: ui.Hex("#5A5E68"),
	TextMuted:     ui.Hex("#8C919C"),
	TextMatch:     ui.Hex("#000000"),

	SettingsPage:       ui.Hex("#F6F7F8"),
	SettingsCard:       ui.Hex("#FFFFFF"),
	SettingsCardHover:  ui.Hex("#F2F4F7"),
	SettingsCardBorder: ui.Hex("#E3E6EC"),
	SettingsDivider:    ui.Hex("#E8EBF0"),

	AccentInfo:    ui.Hex("#3A66D6"),
	AccentInfoBg:  ui.Hex("#3A66D61F"),
	AccentSuccess: ui.Hex("#2C9760"),
	AccentWarning: ui.Hex("#B58916"),
	AccentDanger:  ui.Hex("#C93A4B"),
	TechBlue:      ui.Hex("#1677FF"),
	TechBlueHover: ui.Hex("#2F88FF"),
	TechBlueBg:    ui.Hex("#1677FF1A"),
	TechBlueText:  ui.Hex("#1677FF"),
	IconBrand:     ui.Hex("#476CE0"),
	IconBlue:      ui.Hex("#2E6CD4"),
	IconIndigo:    ui.Hex("#5264CC"),
	IconViolet:    ui.Hex("#7052CE"),
	IconTeal:      ui.Hex("#218A6E"),
	IconAmber:     ui.Hex("#B57D20"),
	IconRose:      ui.Hex("#C24C6B"),
	IconCyan:      ui.Hex("#2D748D"),
	IconFolderT:   ui.Hex("#586F91"),
}

func ForName(name string) Palette {
	if name == "light" {
		return Light
	}
	return Dark
}

// Resolve picks the concrete Palette for a theme mode ("system" | "dark" | "light").
func Resolve(mode string, systemDark bool) Palette {
	switch mode {
	case "light":
		return Light
	case "dark":
		return Dark
	default:
		if systemDark {
			return Dark
		}
		return Light
	}
}

// MyGoTheme produces a *ui.Theme synchronized with our monochrome palette.
func MyGoTheme(p Palette) *ui.Theme {
	var base *ui.Theme
	if p.Dark {
		base = ui.DarkTheme()
	} else {
		base = ui.LightTheme()
	}
	t := *base
	t.Dark = p.Dark
	t.Background = p.BgCanvas
	t.Surface = p.BgInput
	t.SurfaceHover = p.BgHover
	t.SurfacePressed = p.BgActive
	t.Border = p.BorderDefault
	t.Text = p.TextPrimary
	t.TextMuted = p.TextMuted
	t.Accent = p.BgActive
	t.AccentHover = p.BorderStrong
	t.AccentPressed = p.BorderStrong
	t.AccentText = p.TextPrimary
	t.InactiveAccent = p.BgHover
	t.Success = p.AccentSuccess
	t.Warning = p.AccentWarning
	t.Danger = p.AccentDanger
	t.Focus = p.BorderStrong
	t.FocusRingWidth = 1
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = 13
	return &t
}
