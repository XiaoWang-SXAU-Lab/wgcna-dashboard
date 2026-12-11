//go:build !windows

package subproc

import (
	"os/exec"
	"syscall"
)

// SetGroup starts cmd in its own process group, so that KillGroup also stops
// helpers the worker spawned (hmmsearch, blastp, Rscript children).
func SetGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// KillGroup kills the process group of a command started with SetGroup. It
// falls back to killing the direct child if the group signal fails.
func KillGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}
