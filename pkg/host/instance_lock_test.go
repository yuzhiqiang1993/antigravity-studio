package host

import (
	"path/filepath"
	"testing"
)

func TestAppInstanceLock_AcquireAndRelease(t *testing.T) {
	tempDir := t.TempDir()
	lockPath := filepath.Join(tempDir, "app.lock")

	lock1 := &AppInstanceLock{}
	if !lock1.TryAcquire(lockPath, 200) {
		t.Fatalf("lock1 应该成功获取锁")
	}
	if !lock1.IsLockHeld() {
		t.Fatalf("lock1.IsLockHeld() 应为 true")
	}

	// 模拟第二个进程争抢锁
	lock2 := &AppInstanceLock{}
	if lock2.TryAcquire(lockPath, 100) {
		t.Fatalf("lock2 在 lock1 未释放时应该获取锁失败")
	}
	if lock2.IsLockHeld() {
		t.Fatalf("lock2.IsLockHeld() 应为 false")
	}

	// lock1 释放锁
	lock1.Release()
	if lock1.IsLockHeld() {
		t.Fatalf("lock1 释放后 IsLockHeld() 应为 false")
	}

	// lock2 再次尝试获取锁应该成功
	if !lock2.TryAcquire(lockPath, 200) {
		t.Fatalf("lock1 释放后 lock2 应该能获取锁")
	}
	if !lock2.IsLockHeld() {
		t.Fatalf("lock2 获取锁后 IsLockHeld() 应为 true")
	}
	lock2.Release()
}
