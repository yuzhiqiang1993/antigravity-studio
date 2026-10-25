//go:build windows

package host

import (
	"os"

	"golang.org/x/sys/windows"
)

func tryLockInstanceFile(file *os.File) error {
	// 固定锁定首字节，空文件也可加锁；所有实例必须使用相同范围。
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

func unlockInstanceFile(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{})
}
