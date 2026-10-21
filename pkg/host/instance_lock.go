package host

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// AppInstanceLock 桌面端应用单实例文件排他锁。
//
// 1:1 对齐 Kotlin `desktopApp/.../platform/AppInstanceLock.kt`：
// 内核级自动释放排他锁，杜绝多进程冲突与端口/配置踩踏。
type AppInstanceLock struct {
	mu       sync.Mutex
	file     *os.File
	lockPath string
	isHeld   bool
}

var (
	defaultInstanceLock     *AppInstanceLock
	defaultInstanceLockOnce sync.Once
)

// GetDefaultAppInstanceLock 获取应用单实例文件锁单例。
func GetDefaultAppInstanceLock() *AppInstanceLock {
	defaultInstanceLockOnce.Do(func() {
		defaultInstanceLock = &AppInstanceLock{}
	})
	return defaultInstanceLock
}

// TryAcquire 尝试获取单实例排他锁。
// 若已被同目录下的其它实例持有，则在指定超时时间内重试；若仍失败返回 false。
func (l *AppInstanceLock) TryAcquire(lockPath string, waitMs int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.isHeld {
		return true
	}

	deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)
	retryInterval := 120 * time.Millisecond

	for {
		if l.acquireOnceLocked(lockPath) {
			return true
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(retryInterval)
	}

	return false
}

func (l *AppInstanceLock) acquireOnceLocked(lockPath string) bool {
	_ = os.MkdirAll(filepath.Dir(lockPath), 0755)

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false
	}

	// 尝试施加非阻塞排他锁 (LOCK_EX | LOCK_NB)
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = f.Close()
		return false
	}

	// 写入当前实例 PID 供调试审查
	_ = f.Truncate(0)
	_, _ = f.Seek(0, 0)
	_, _ = fmt.Fprintf(f, "pid=%d\ntimestamp=%d\n", os.Getpid(), time.Now().UnixMilli())
	_ = f.Sync()

	l.file = f
	l.lockPath = lockPath
	l.isHeld = true
	return true
}

// IsLockHeld 返回当前进程是否成功持有单实例排他锁。
func (l *AppInstanceLock) IsLockHeld() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.isHeld
}

// Release 释放单实例锁并关闭文件描述符。
func (l *AppInstanceLock) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.isHeld || l.file == nil {
		return
	}

	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
	l.isHeld = false
}
