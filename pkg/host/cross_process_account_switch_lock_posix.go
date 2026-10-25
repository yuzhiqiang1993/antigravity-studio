//go:build !windows

package host

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func tryLockAccountSwitchGuard(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return err == nil, err
}

func accountSwitchProcessStatus(pid int64) accountSwitchProcessState {
	// kill 的 pid_t 是有符号 32 位；禁止溢出后探测到另一个进程或进程组。
	if pid <= 0 || pid > 1<<31-1 {
		return accountSwitchProcessUnknown
	}
	return accountSwitchSignalStatus(syscall.Kill(int(pid), 0))
}

func accountSwitchSignalStatus(err error) accountSwitchProcessState {
	switch {
	case err == nil, errors.Is(err, syscall.EPERM):
		return accountSwitchProcessAlive
	case errors.Is(err, syscall.ESRCH):
		return accountSwitchProcessExited
	default:
		return accountSwitchProcessUnknown
	}
}
