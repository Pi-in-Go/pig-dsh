//go:build windows

package pigdsh

import "os/exec"

func configureProcGroup(cmd *exec.Cmd) {
	// Windows relies on exec.CommandContext's default process termination.
	_ = cmd
}

func killProcGroup(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
