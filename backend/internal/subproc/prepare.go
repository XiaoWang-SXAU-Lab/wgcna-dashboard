package subproc

import (
	"os/exec"
	"time"
)

// Prepare makes ctx cancellation stop the whole process tree of cmd, not just
// the direct child, and bounds how long Wait may block after the kill.
func Prepare(cmd *exec.Cmd) {
	SetGroup(cmd)
	cmd.Cancel = func() error { return KillGroup(cmd) }
	cmd.WaitDelay = 10 * time.Second
}
