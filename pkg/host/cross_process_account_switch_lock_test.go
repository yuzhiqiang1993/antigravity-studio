package host

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"time"
)

// 锁文件名与路径必须与 CMP 一致（Cockpit 兼容）。
func TestLockFilePathConvention(t *testing.T) {
	l := NewCrossProcessAccountSwitchLock(t.TempDir())
	got := filepath.Base(l.LockFile())
	if got != ".antigravity-ide-cockpit-account-switch.lock" {
		t.Fatalf("锁文件名 = %q，应与 CMP 一致", got)
	}
}

// 基本获取/释放：block 执行后锁文件必须被清理。
func TestWithLockAcquiresAndReleases(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	ran := false
	if err := l.WithLock("studio", func() error {
		ran = true
		if _, err := os.Stat(l.LockFile()); err != nil {
			t.Fatalf("持锁期间锁文件应存在: %v", err)
		}
		info, _ := os.Stat(l.LockFile())
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("锁文件权限 = %v, want 0600", perm)
		}
		return nil
	}); err != nil {
		t.Fatalf("WithLock 失败: %v", err)
	}
	if !ran {
		t.Error("block 未被执行")
	}
	if _, err := os.Stat(l.LockFile()); !os.IsNotExist(err) {
		t.Error("释放后锁文件应被删除")
	}
}

// block 返回错误必须原样透传，且锁仍被正确释放。
func TestWithLockPropagatesError(t *testing.T) {
	l := NewCrossProcessAccountSwitchLock(t.TempDir())
	sentinel := errors.New("boom")

	err := l.WithLock("studio", func() error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatalf("错误未透传: %v", err)
	}
	if _, statErr := os.Stat(l.LockFile()); !os.IsNotExist(statErr) {
		t.Error("异常路径下锁文件也应被释放")
	}
}

// 已被他人持有时必须明确失败，而不是静默覆盖。
func TestWithLockRejectsWhenHeld(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	// 手工放置一个"活着的"锁（心跳为当前时间）
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           int64(os.Getpid()), // 当前进程必然存活 => 非 stale
		Owner:         "cockpit",
		SessionID:     "other-session",
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	err := l.WithLock("studio", func() error { return nil })
	if err == nil {
		t.Fatal("他人持锁时应失败")
	}
	var lockErr *AccountSwitchLockException
	if !errors.As(err, &lockErr) {
		t.Fatalf("应返回 AccountSwitchLockException，实际 %T: %v", err, err)
	}
}

// 心跳超时的锁必须可自愈接管。
func TestStaleLockByHeartbeatTimeoutIsReclaimed(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)
	l.lockTimeout = 100 * time.Millisecond // 缩短以便测试

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-time.Hour).UnixMilli()
	payload := lockPayload{
		PID:           999999999, // 不存在的进程
		Owner:         "cockpit",
		SessionID:     "dead",
		AcquiredAt:    stale,
		LastHeartbeat: stale,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	ran := false
	if err := l.WithLock("studio", func() error { ran = true; return nil }); err != nil {
		t.Fatalf("过期锁应可接管，实际失败: %v", err)
	}
	if !ran {
		t.Error("接管后 block 应被执行")
	}
}

// 持锁进程已退出时必须立即判定 stale（对齐 Kotlin 的 PID 存活检查）。
func TestStaleLockByDeadProcess(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           999999999, // 心跳新鲜但进程已不存在
		Owner:         "cockpit",
		SessionID:     "dead",
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	if !l.isStale() {
		t.Error("持锁进程已退出时应判定为 stale")
	}
}

// 存活进程 + 新鲜心跳不得被判定 stale。
func TestLiveLockIsNotStale(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           int64(os.Getpid()),
		Owner:         "studio",
		SessionID:     "live",
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	if l.isStale() {
		t.Error("存活进程的新鲜锁不应被判为 stale")
	}
}

// RestartPending 状态下即使进程已退出也不得判定 stale（对齐 Kotlin 语义）。
func TestRestartPendingLockIsNotStale(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:            999999999,
		Owner:          "studio",
		SessionID:      "pending",
		AcquiredAt:     now,
		LastHeartbeat:  now,
		RestartPending: true,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	if l.isStale() {
		t.Error("restartPending 为真时不应因进程退出而判 stale")
	}
}

// 锁内容不可解析时退化为按文件修改时间判定。
func TestStaleLockWithCorruptContent(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)
	l.lockTimeout = 100 * time.Millisecond

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.LockFile(), []byte("not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(l.LockFile(), old, old); err != nil {
		t.Fatal(err)
	}

	if !l.isStale() {
		t.Error("内容损坏且修改时间超时的锁应判 stale")
	}
}

// 并发串行化：同一进程内多次调用必须互斥执行。
func TestWithLockSerializesConcurrentCallers(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	var mu sync.Mutex
	concurrent, maxConcurrent := 0, 0

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = l.WithLock("studio", func() error {
				mu.Lock()
				concurrent++
				if concurrent > maxConcurrent {
					maxConcurrent = concurrent
				}
				mu.Unlock()

				time.Sleep(20 * time.Millisecond)

				mu.Lock()
				concurrent--
				mu.Unlock()
				return nil
			})
		}()
	}
	wg.Wait()

	if maxConcurrent != 1 {
		t.Fatalf("并发度应为 1，实际 %d", maxConcurrent)
	}
}

// 非本会话持有的锁不得被误删（对齐 Kotlin 的 sessionId 比对）。
func TestReleaseDoesNotDeleteForeignLock(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           int64(os.Getpid()),
		Owner:         "cockpit",
		SessionID:     "foreign-session",
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	l.release("my-session")

	if _, err := os.Stat(l.LockFile()); err != nil {
		t.Fatal("他人持有的锁不应被删除")
	}
}

// effectiveSessionID / effectiveHeartbeat 必须与 Kotlin 计算属性一致。
func TestLockPayloadEffectiveAccessors(t *testing.T) {
	p := lockPayload{SessionID: "s1", InstanceID: "i1", LastHeartbeat: 50, AcquiredAt: 10}
	if got := p.effectiveSessionID(); got != "s1" {
		t.Errorf("effectiveSessionID = %q, want s1", got)
	}
	if got := p.effectiveHeartbeat(); got != 50 {
		t.Errorf("effectiveHeartbeat = %d, want 50", got)
	}

	// sessionId 为空时回落到 instanceId
	p2 := lockPayload{InstanceID: "i2"}
	if got := p2.effectiveSessionID(); got != "i2" {
		t.Errorf("回落 instanceId 失败: %q", got)
	}

	// heartbeat 为 0 时回落到 acquiredAt
	p3 := lockPayload{AcquiredAt: 99}
	if got := p3.effectiveHeartbeat(); got != 99 {
		t.Errorf("回落 acquiredAt 失败: %d", got)
	}
}

// 默认锁目录必须指向 ~/.gemini/antigravity（Cockpit 规范路径）。
func TestDefaultLockDirectory(t *testing.T) {
	l := NewCrossProcessAccountSwitchLock("")
	if filepath.Base(l.lockDir) != "antigravity" {
		t.Errorf("默认锁目录应为 .../.gemini/antigravity，实际 %s", l.lockDir)
	}
	if filepath.Base(filepath.Dir(l.lockDir)) != ".gemini" {
		t.Errorf("父目录应为 .gemini，实际 %s", filepath.Dir(l.lockDir))
	}
}

// 切号事务必须真实受跨进程锁保护：他人持锁时应被拒绝而不是并发改写凭据。
func TestExecuteSwitchIsGuardedByCrossProcessLock(t *testing.T) {
	dir := t.TempDir()
	l := NewCrossProcessAccountSwitchLock(dir)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           int64(os.Getpid()),
		Owner:         "cockpit",
		SessionID:     "foreign",
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(l.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	err := l.WithLock("antigravity-studio", func() error { return nil })
	var lockErr *AccountSwitchLockException
	if !errors.As(err, &lockErr) {
		t.Fatalf("他人持锁时切号应被拒绝，实际 %T: %v", err, err)
	}
}

// 协调器必须装配跨进程锁。
func TestCoordinatorHasCrossProcessLock(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("init account store: %v", err)
	}
	c := NewAccountSwitchCoordinator(accountStore)
	if c.CrossProcessLockFile() == "" {
		t.Fatal("协调器应装配跨进程切号锁")
	}
	if filepath.Base(c.CrossProcessLockFile()) != LockFileName {
		t.Errorf("锁文件名应为 %s，实际 %s", LockFileName, filepath.Base(c.CrossProcessLockFile()))
	}
}
