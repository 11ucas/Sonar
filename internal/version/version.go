package version

import (
	"fmt"
	"strings"
)

const SigningModeLocal = "local"

// Injected at build time via -ldflags.
var (
	Version     = "0.3.0-dev"
	Commit      = "none"
	BuildDate   = "unknown"
	SigningMode = "release"
)

func String() string {
	return fmt.Sprintf("Sonar %s (commit %s, built %s)", Version, Commit, BuildDate)
}

// IsLocalSigned reports whether this build uses a local self-signed identity.
// Such builds disable in-app updates so a public artifact signed with a
// different identity cannot replace the stable code identity macOS uses for
// privacy permissions.
func IsLocalSigned() bool {
	return SigningMode == SigningModeLocal
}

// IsAlpha reports whether this build is a published alpha (version contains "-alpha.").
func IsAlpha() bool {
	return IsAlphaVersion(Version)
}

// IsAlphaVersion reports whether raw is an alpha version string such as
// 0.3.30-alpha.slug.abc1234. Stable releases and local 0.3.0-dev builds are not.
func IsAlphaVersion(raw string) bool {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return strings.Contains(s, "-alpha.")
}
