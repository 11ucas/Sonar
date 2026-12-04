package version

import "fmt"

// Injected at build time via -ldflags.
var (
	Version   = "0.3.0-dev"
	Commit    = "none"
	BuildDate = "unknown"
)

func String() string {
	return fmt.Sprintf("Sonar %s (commit %s, built %s)", Version, Commit, BuildDate)
}
