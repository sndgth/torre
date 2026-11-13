//go:build !windows

package stream

import (
	"os/exec"
	"syscall"
)

// configureProcess starts FFmpeg in its own process group so quitting the
// app takes it down with the app.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
