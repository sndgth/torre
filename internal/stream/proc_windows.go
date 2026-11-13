//go:build windows

package stream

import (
	"os/exec"
	"syscall"
)

// configureProcess keeps FFmpeg's console window hidden.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
