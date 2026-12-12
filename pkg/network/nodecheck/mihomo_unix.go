//go:build !windows

package nodecheck

import (
	"os/exec"
	"os/signal"
	"syscall"
)

func configureSupervisor(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func prepareKernelProcess(cmd *exec.Cmd) (func(), error) {
	// Parent death can close stdout before stdin EOF is observed. Keep cleanup
	// alive when a sanitized readiness notification encounters a broken pipe.
	signal.Ignore(syscall.SIGPIPE)
	return configureKernelDeath(cmd), nil
}

func stopKernelProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
