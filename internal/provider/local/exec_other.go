//go:build !unix && !windows

package local

import "os/exec"

func configureCommand(cmd *exec.Cmd) {}

func killCommand(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
