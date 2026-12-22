package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// spring is the lively spring used for selections, press feedback and
// entrance motion: it arrives quickly and overshoots a little so controls
// feel elastic.
func spring(scope GlassScope) ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.28}}
}

// quickSpring is a faster, subtler spring for pointer-following values
// such as slider thumbs and hover glows.
func quickSpring(scope GlassScope) ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.16}}
}

// poseFor returns the press/hover pose for a control. Zero pose values mean
// unchanged, so returning the zero Pose leaves the element at rest.
func poseFor(scope GlassScope, pressed, hovered bool, pressScale, hoverScale float32) ui.Pose {
	if !motionEnabled(scope) {
		return ui.Pose{}
	}
	switch {
	case pressed && pressScale > 0:
		return ui.Pose{Scale: pressScale}
	case hovered && hoverScale > 0:
		return ui.Pose{Scale: hoverScale}
	}
	return ui.Pose{}
}

func boolFloat32(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// clampFloat32 clamps v to [lo, hi].
func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// lerp32 interpolates a to b by t from 0 to 1.
func lerp32(a, b, t float32) float32 {
	t = clampFloat32(t, 0, 1)
	return a + (b-a)*t
}

// themedLens blends a lens from its resting look toward a clearer, more
// refractive liquid glass look as energy rises from 0 (at rest) to 1
// (pressed or dragged). Resting thumbs keep a solid-ish fill; pressed ones
// open into transparent glass.
func themedLens(theme Theme, restTint, activeTint ui.Color, energy float32) LensOptions {
	lens := theme.Lens.withDefaults(theme)
	energy = clampFloat32(energy, 0, 1)
	lens.Tint = restTint.Mix(activeTint, energy)
	lens.Magnify = lerp32(1.02, max(lens.Magnify, 1.16), energy)
	lens.Refraction = lerp32(0.08, max(lens.Refraction, 0.52), energy)
	lens.Dispersion = lerp32(0, max(lens.Dispersion, 0.08), energy)
	lens.Rim = lerp32(0.28, min(lens.Rim, 1)*0.65, energy)
	return lens
}

// themedThumbLens is the lens of a pressed switch or slider thumb: at rest
// it is a solid-ish pill tint, and as it lifts it opens into clear glass
// whose rim pinches outward so the track and content behind look shrunken
// and bent through thick glass.
func themedThumbLens(theme Theme, energy float32) LensOptions {
	lens := theme.Lens.withDefaults(theme)
	e := clampFloat32(energy, 0, 1)
	lens.Tint = theme.ThumbTint.Mix(theme.ClearTint.Alpha(0.55), e)
	lens.Magnify = lerp32(1, 0.9, e)
	lens.Refraction = 0
	lens.Pinch = lerp32(0.08, 0.80, e)
	lens.Dispersion = lerp32(0, 0.09, e)
	lens.Rim = lerp32(0.28, 0.65, e)
	return lens
}

// themedBarLens is the traveling lens of a tab bar or segmented control. At
// rest it is a subtle clear pill that leaves labels crisp; as it is pressed
// or dragged it grows clearer and pinches/minifies what is beneath its rim,
// sampling the page around the bar so the covered content looks shrunken
// through the glass.
func themedBarLens(theme Theme, energy float32) LensOptions {
	lens := theme.Lens.withDefaults(theme)
	e := clampFloat32(energy, 0, 1)
	lens.Tint = theme.ClearTint.Mix(theme.ClearTint.Alpha(0.55), e)
	lens.Magnify = lerp32(1, 0.9, e)
	lens.Refraction = lerp32(0.04, 0, e)
	lens.Pinch = lerp32(0.02, 0.72, e)
	lens.Dispersion = lerp32(0.02, 0.09, e)
	lens.Rim = lerp32(0.28, 0.65, e)
	return lens
}
