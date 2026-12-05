package version

import "fmt"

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
// Such builds disable in-app updates so a public ad-hoc artifact cannot replace
// the stable code identity macOS uses for privacy permissions.
func IsLocalSigned() bool {
	return SigningMode == SigningModeLocal
}
