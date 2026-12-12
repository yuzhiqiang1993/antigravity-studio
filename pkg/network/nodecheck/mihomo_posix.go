//go:build !windows && !linux

package nodecheck

import (
	"os/exec"
	"syscall"
)

func configureKernelDeath(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() {}
}
