package packaging

import _ "embed"

// IconSVG is the single-source-of-truth vector app icon for Sonar.
//
//go:embed icon.svg
var IconSVG []byte

// LogoLightSVG is the horizontal brand logo (abstract diamond fox + SONAR) for light backgrounds.
//
//go:embed logo-light.svg
var LogoLightSVG []byte

// LogoDarkSVG is the horizontal brand logo (abstract diamond fox + SONAR) for dark backgrounds.
//
//go:embed logo-dark.svg
var LogoDarkSVG []byte
