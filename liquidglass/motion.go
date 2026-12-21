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
