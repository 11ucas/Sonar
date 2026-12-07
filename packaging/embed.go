package packaging

import _ "embed"

// IconSVG is the single-source-of-truth vector app icon for Sonar.
//
//go:embed icon.svg
var IconSVG []byte
