//go:build !linux && !darwin && !windows

package mountdep

import "context"

func detect(context.Context) Status {
	return Status{Platform: "unsupported", Component: "none", Detail: "Native disk mounts are only supported on macOS 26+, Windows and Linux."}
}
