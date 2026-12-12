//go:build linux

package nodecheck

import (
	"os/exec"
	"runtime"
	"syscall"
)

func configureKernelDeath(cmd *exec.Cmd) func() {
	// Linux binds PDEATHSIG to the creating thread, which must remain alive
	// until the kernel has been reaped.
	runtime.LockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	return runtime.UnlockOSThread
}
