//go:build linux

package mountdep

import (
	"context"
	"os"
	"os/exec"
)

func detect(context.Context) Status {
	return detectFUSE("linux", exec.LookPath, os.Stat)
}
