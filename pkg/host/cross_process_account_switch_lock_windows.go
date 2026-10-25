//go:build windows

package host

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func tryLockAccountSwitchGuard(f *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

func accountSwitchProcessStatus(pid int64) accountSwitchProcessState {
	return queryAccountSwitchWindowsProcess(pid, windows.OpenProcess, windows.WaitForSingleObject, windows.CloseHandle)
}

func queryAccountSwitchWindowsProcess(
	pid int64,
	open func(uint32, bool, uint32) (windows.Handle, error),
	wait func(windows.Handle, uint32) (uint32, error),
	closeHandle func(windows.Handle) error,
) accountSwitchProcessState {
	if pid <= 0 || pid > 1<<32-1 {
		return accountSwitchProcessUnknown
	}
	handle, err := open(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// OpenProcess 对不存在的 PID 返回 INVALID_PARAMETER；权限不足等均不判死。
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return accountSwitchProcessExited
		}
		return accountSwitchProcessUnknown
	}
	defer closeHandle(handle)

	// 进程对象退出后 signaled。不能仅比较 STILL_ACTIVE：进程也能以 259 退出。
	result, err := wait(handle, 0)
	if err != nil {
		return accountSwitchProcessUnknown
	}
	switch result {
	case windows.WAIT_OBJECT_0:
		return accountSwitchProcessExited
	case uint32(windows.WAIT_TIMEOUT):
		return accountSwitchProcessAlive
	default:
		return accountSwitchProcessUnknown
	}
}
