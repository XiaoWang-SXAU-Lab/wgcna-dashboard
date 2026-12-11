//go:build windows

package subproc

import "os/exec"

// SetGroup is a no-op on Windows; child trees are not grouped there.
func SetGroup(cmd *exec.Cmd) {}

// KillGroup kills the direct child process.
func KillGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
