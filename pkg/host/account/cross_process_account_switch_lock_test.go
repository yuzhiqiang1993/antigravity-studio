package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
)

const (
	lockHelperEnv = "ANTIGRAVITY_LOCK_TEST_HELPER"
	lockDirEnv    = "ANTIGRAVITY_LOCK_TEST_DIR"
)

func TestCrossProcessAccountSwitchLock(t *testing.T) {
	if mode := os.Getenv(lockHelperEnv); mode != "" {
		dir := os.Getenv(lockDirEnv)
		lock := NewCrossProcessAccountSwitchLock(dir)
		lock.heartbeatInterval = 20 * time.Millisecond
		if mode == "no-heartbeat" {
			lock.heartbeatInterval = time.Hour
		}
		wait := func() error {
			if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600); err != nil {
				return err
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
					return nil
				}
				if time.Now().After(deadline) {
					return errors.New("timed out waiting for parent")
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		if mode == "guard" {
			guard, err := lock.acquireGuard()
			if err != nil {
				t.Fatal(err)
			}
			defer guard.Close()
			if err := wait(); err != nil {
				t.Fatal(err)
			}
		} else if err := lock.WithLock("helper", wait); err != nil {
			t.Fatalf("helper lock: %v", err)
		}
		return
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessAccountSwitchLock$")
	cmd.Env = append(os.Environ(), lockHelperEnv+"=no-heartbeat", lockDirEnv+"="+dir)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start lock holder: %v", err)
	}
	finished := false
	t.Cleanup(func() {
		if finished {
			return
		}
		_ = os.WriteFile(filepath.Join(dir, "release"), nil, 0o600)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	waitForTestFile(t, filepath.Join(dir, "ready"))
	lock := NewCrossProcessAccountSwitchLock(dir)
	// 受控子进程仍在临界区内，但停止续约并模拟心跳已过期。
	payload := readAccountSwitchPayload(t, lock)
	payload.LastHeartbeat = 1
	writeAccountSwitchPayload(t, lock, payload)
	ran := false
	err := lock.WithLock("parent", func() error {
		ran = true
		return nil
	})
	var lockErr *AccountSwitchLockException
	if !errors.As(err, &lockErr) || ran {
		t.Fatalf("foreign process must block account switch: ran=%v err=%v", ran, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitErr := cmd.Wait()
	finished = true
	if waitErr != nil {
		t.Fatalf("lock holder failed: %v\n%s", waitErr, output.String())
	}

	if err := lock.WithLock("parent", func() error {
		ran = true
		return nil
	}); err != nil || !ran {
		t.Fatalf("account switch did not resume after release: ran=%v err=%v", ran, err)
	}
	if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
		t.Fatalf("released lock file still exists: %v", err)
	}
}

func TestCrossProcessAccountSwitchLockContextCanceled(t *testing.T) {
	lock := NewCrossProcessAccountSwitchLock(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := lock.WithLockContext(ctx, "canceled", func() error {
		t.Fatal("already canceled context executed block")
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
	if _, err := os.Stat(lock.LockFile() + ".guard"); !os.IsNotExist(err) {
		t.Fatalf("already canceled call touched lock files: %v", err)
	}
	if err := lock.WithLock("next", func() error { return nil }); err != nil {
		t.Fatalf("canceled call prevented reuse: %v", err)
	}
}

func TestCrossProcessAccountSwitchLockContextWait(t *testing.T) {
	for _, wait := range []string{"same-instance", "guard"} {
		t.Run(wait, func(t *testing.T) {
			lock := NewCrossProcessAccountSwitchLock(t.TempDir())
			lock.heartbeatInterval = time.Hour
			if wait == "same-instance" {
				ready := make(chan struct{})
				release := make(chan struct{})
				done := make(chan error, 1)
				go func() {
					done <- lock.WithLock("holder", func() error {
						close(ready)
						<-release
						return nil
					})
				}()
				t.Cleanup(func() {
					close(release)
					select {
					case err := <-done:
						if err != nil {
							t.Errorf("holder failed: %v", err)
						}
					case <-time.After(3 * time.Second):
						t.Error("holder did not finish after release")
					}
				})
				select {
				case <-ready:
				case err := <-done:
					t.Fatalf("holder did not acquire: %v", err)
				case <-time.After(3 * time.Second):
					t.Fatal("holder did not start")
				}
			} else {
				guard, err := lock.acquireGuard()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = guard.Close() })
				writeAccountSwitchPayload(t, lock, lockPayload{PID: int64(os.Getpid()), Owner: "holder", SessionID: "holder"})
			}
			original := readAccountSwitchPayload(t, lock)
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
			defer cancel()
			start := time.Now()
			err := lock.WithLockContext(ctx, "waiter", func() error {
				t.Error("canceled waiter executed block")
				return nil
			})
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("wait cancellation error = %v", err)
			}
			if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
				t.Fatalf("wait did not cancel promptly: %v", elapsed)
			}
			if got := readAccountSwitchPayload(t, lock); got != original {
				t.Fatalf("canceled waiter changed live lock: %+v", got)
			}
			if _, ok := completedAccountSwitchSessions.Load(lock.completedSessionKey()); ok {
				t.Fatal("canceled waiter registered live session as completed")
			}
		})
	}
}

func TestCrossProcessAccountSwitchLockHeartbeatRelease(t *testing.T) {
	blockErr := errors.New("block failed")
	for _, result := range []error{nil, blockErr} {
		name := "success"
		if result != nil {
			name = "block-error"
		}
		t.Run(name, func(t *testing.T) {
			lock := NewCrossProcessAccountSwitchLock(t.TempDir())
			lock.heartbeatInterval = 10 * time.Millisecond
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := lock.WithLockContext(ctx, "holder", func() error {
				original := readAccountSwitchPayload(t, lock)
				// 取消不代表临界区已结束，不能停止续约或提前释放。
				cancel()
				deadline := time.Now().Add(time.Second)
				for readAccountSwitchPayload(t, lock).LastHeartbeat <= original.LastHeartbeat {
					if time.Now().After(deadline) {
						t.Fatal("heartbeat did not renew while block was running")
					}
					time.Sleep(5 * time.Millisecond)
				}
				return result
			})
			if err != result {
				t.Fatalf("cleanup changed block result: got %v, want %v", err, result)
			}
			if err := lock.LastReleaseError(); err != nil {
				t.Fatalf("normal heartbeat release failed: %v", err)
			}
			if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
				t.Fatalf("completed block left lock file: %v", err)
			}
			if err := lock.WithLock("next", func() error { return nil }); err != nil {
				t.Fatalf("completed block prevented reuse: %v", err)
			}
			if _, ok := completedAccountSwitchSessions.Load(lock.completedSessionKey()); ok {
				t.Fatal("normal release retained a completed session")
			}
		})
	}
}

func writeAccountSwitchPayload(t *testing.T, lock *CrossProcessAccountSwitchLock, payload lockPayload) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock.LockFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readAccountSwitchPayload(t *testing.T, lock *CrossProcessAccountSwitchLock) lockPayload {
	t.Helper()
	data, err := os.ReadFile(lock.LockFile())
	if err != nil {
		t.Fatal(err)
	}
	var payload lockPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestCrossProcessAccountSwitchLockHeartbeatOwnership(t *testing.T) {
	lock := NewCrossProcessAccountSwitchLock(t.TempDir())
	pid := int64(os.Getpid())
	// CMP 的 instanceId 回退与 restartPending 必须跨续约保持。
	original := lockPayload{PID: pid, Owner: "owner", InstanceID: "session", AcquiredAt: 123, LastHeartbeat: 123, RestartPending: true}
	writeAccountSwitchPayload(t, lock, original)
	lock.updateHeartbeat("owner", "session", pid)
	renewed := readAccountSwitchPayload(t, lock)
	if renewed.LastHeartbeat <= original.LastHeartbeat {
		t.Fatal("heartbeat was not renewed")
	}
	original.LastHeartbeat = renewed.LastHeartbeat
	if renewed != original {
		t.Fatalf("renewal changed ownership/acquisition/restart metadata: %+v", renewed)
	}
	for _, other := range []struct {
		owner, session string
		pid            int64
	}{{"old", "session", pid}, {"owner", "old", pid}, {"owner", "session", pid + 1}} {
		lock.updateHeartbeat(other.owner, other.session, other.pid)
		if got := readAccountSwitchPayload(t, lock); got != renewed {
			t.Fatalf("foreign heartbeat changed payload: %+v", got)
		}
	}
	lock.release("old")
	if got := readAccountSwitchPayload(t, lock); got != renewed {
		t.Fatal("old holder released new lock")
	}
	lock.release("session")
	lock.updateHeartbeat("owner", "session", pid)
	if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
		t.Fatalf("heartbeat resurrected released lock: %v", err)
	}
}

func TestCrossProcessAccountSwitchLockStaleRules(t *testing.T) {
	lock := NewCrossProcessAccountSwitchLock(t.TempDir())
	now := time.Now().UnixMilli()
	for _, tc := range []struct {
		name    string
		payload lockPayload
		stale   bool
	}{
		{"alive", lockPayload{PID: int64(os.Getpid()), LastHeartbeat: now}, false},
		{"unknown", lockPayload{PID: math.MaxInt64, LastHeartbeat: now}, false},
		{"restart-pending", lockPayload{PID: math.MaxInt64, LastHeartbeat: now, RestartPending: true}, false},
		{"legacy-acquired-at", lockPayload{PID: int64(os.Getpid()), AcquiredAt: now}, false},
		{"expired-alive", lockPayload{PID: int64(os.Getpid()), LastHeartbeat: now - 121000}, false},
		{"expired-unknown", lockPayload{PID: math.MaxInt64, LastHeartbeat: now - 121000}, false},
		{"expired-restart-alive", lockPayload{PID: int64(os.Getpid()), LastHeartbeat: now - 121000, RestartPending: true}, false},
		{"expired-restart-unknown", lockPayload{PID: math.MaxInt64, LastHeartbeat: now - 121000, RestartPending: true}, false},
		{"expired-missing-pid", lockPayload{LastHeartbeat: now - 121000, RestartPending: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeAccountSwitchPayload(t, lock, tc.payload)
			if got := lock.isStale(); got != tc.stale {
				t.Fatalf("stale=%v, want %v", got, tc.stale)
			}
			if err := lock.WithLock("contender", func() error { t.Fatal("live/unknown holder was reclaimed"); return nil }); err == nil {
				t.Fatal("expected acquisition to fail closed")
			}
			if got := readAccountSwitchPayload(t, lock); got != tc.payload {
				t.Fatal("failed acquisition changed holder payload")
			}
		})
	}
	if err := os.WriteFile(lock.LockFile(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if lock.isStale() {
		t.Fatal("fresh partial JSON must not be reclaimed")
	}
	old := time.Now().Add(-2 * lock.lockTimeout)
	if err := os.Chtimes(lock.LockFile(), old, old); err != nil {
		t.Fatal(err)
	}
	if !lock.isStale() {
		t.Fatal("expired invalid JSON must be recoverable")
	}
}

func TestCrossProcessAccountSwitchLockGuardSerializesReplacement(t *testing.T) {
	for _, operation := range []string{"heartbeat", "release", "reclaim"} {
		t.Run(operation, func(t *testing.T) {
			lock := NewCrossProcessAccountSwitchLock(t.TempDir())
			pid := int64(os.Getpid())
			writeAccountSwitchPayload(t, lock, lockPayload{PID: pid, Owner: "old", SessionID: "old", LastHeartbeat: 1})
			guard, err := lock.acquireGuard()
			if err != nil {
				t.Fatal(err)
			}
			defer guard.Close()
			started := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				close(started)
				switch operation {
				case "heartbeat":
					lock.updateHeartbeat("old", "old", pid)
				case "release":
					lock.release("old")
				case "reclaim":
					done <- lock.acquireContext(t.Context(), "contender", "contender", pid)
					return
				}
				done <- nil
			}()
			<-started
			select {
			case err := <-done:
				t.Fatalf("%s bypassed guard: %v", operation, err)
			case <-time.After(50 * time.Millisecond):
			}
			fresh := lockPayload{PID: pid, Owner: "new", SessionID: "new", LastHeartbeat: time.Now().UnixMilli()}
			writeAccountSwitchPayload(t, lock, fresh)
			if err := guard.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if operation == "reclaim" && err == nil {
					t.Fatal("stale observation reclaimed replacement")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("operation did not resume after guard release")
			}
			if got := readAccountSwitchPayload(t, lock); got != fresh {
				t.Fatalf("%s changed replacement: %+v", operation, got)
			}
		})
	}
}

func TestCrossProcessAccountSwitchLockGuardTimeout(t *testing.T) {
	lock := NewCrossProcessAccountSwitchLock(t.TempDir())
	guard, err := lock.acquireGuard()
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	before, err := guard.Stat()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := lock.acquireContext(t.Context(), "contender", "contender", int64(os.Getpid())); err == nil {
		t.Fatal("busy guard must fail closed")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("guard wait was not bounded: %v", elapsed)
	}
	if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
		t.Fatalf("failed guard acquisition mutated JSON lock: %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock.WithLock("next", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(lock.LockFile() + ".guard")
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("guard identity changed after release: %v", err)
	}
}

func TestCrossProcessAccountSwitchLockReleaseTimeoutRecovery(t *testing.T) {
	blockErr := errors.New("original block error")
	for _, tc := range []struct {
		name        string
		blockErr    error
		reuse       bool
		replacement bool
		heartbeat   bool
	}{
		{name: "committed-new-instance"},
		{name: "block-error-same-instance", blockErr: blockErr, reuse: true},
		{name: "replacement-session", replacement: true},
		{name: "heartbeat-in-flight", heartbeat: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			lock := NewCrossProcessAccountSwitchLock(dir)
			lock.heartbeatInterval = time.Hour
			if tc.heartbeat {
				lock.heartbeatInterval = 5 * time.Millisecond
			}
			next := NewCrossProcessAccountSwitchLock(filepath.Join(dir, "."))
			var guard *os.File
			var original lockPayload
			start := time.Now()
			err := lock.WithLock("original", func() error {
				original = readAccountSwitchPayload(t, lock)
				t.Cleanup(func() {
					completedAccountSwitchSessions.CompareAndDelete(lock.completedSessionKey(), original.SessionID)
				})
				// 同 PID 且事务仍执行时，另一实例不能补偿或抢锁。
				activeErr := next.WithLock("contender", func() error {
					t.Fatal("reclaimed an executing session")
					return nil
				})
				var lockErr *AccountSwitchLockException
				if !errors.As(activeErr, &lockErr) {
					t.Fatalf("active session acquisition error = %v", activeErr)
				}
				var err error
				guard, err = lock.acquireGuard()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = guard.Close() })
				if tc.heartbeat {
					original = readAccountSwitchPayload(t, lock)
					// 让心跳进入被占用的 guard，退出仍须在有界等待后完成。
					time.Sleep(30 * time.Millisecond)
				}
				return tc.blockErr
			})
			if err != tc.blockErr {
				t.Fatalf("cleanup changed block result: got %v, want %v", err, tc.blockErr)
			}
			if elapsed := time.Since(start); elapsed < time.Second || elapsed > 3*time.Second {
				t.Fatalf("release deadline was not respected: %v", elapsed)
			}
			releaseErr := lock.LastReleaseError()
			if releaseErr == nil || !strings.Contains(releaseErr.Error(), original.SessionID) || !strings.Contains(releaseErr.Error(), lock.LockFile()) {
				t.Fatalf("release failure not observable with original session/path: %v", releaseErr)
			}
			if got := readAccountSwitchPayload(t, lock); got != original {
				t.Fatalf("timed-out release changed JSON without guard: %+v", got)
			}
			if tc.reuse {
				next = lock
			}
			// 完成 session 的补偿也必须等待 guard，获取失败不得执行下一笔事务。
			err = next.WithLock("blocked", func() error {
				t.Fatal("pending release bypassed guard")
				return nil
			})
			var lockErr *AccountSwitchLockException
			if !errors.As(err, &lockErr) || lock.LastReleaseError() != releaseErr {
				t.Fatalf("failed acquisition changed release outcome: %v", err)
			}
			if got := readAccountSwitchPayload(t, lock); got != original {
				t.Fatal("failed compensation changed original session")
			}

			if tc.replacement {
				fresh := original
				fresh.SessionID, fresh.InstanceID = "replacement", "replacement"
				// 模拟在 guard 内已换成另一笔事务；旧完成记录不是删除新锁的授权。
				writeAccountSwitchPayload(t, lock, fresh)
				if err := guard.Close(); err != nil {
					t.Fatal(err)
				}
				err := next.WithLock("contender", func() error {
					t.Fatal("old pending session deleted replacement")
					return nil
				})
				if !errors.As(err, &lockErr) || readAccountSwitchPayload(t, lock) != fresh {
					t.Fatalf("replacement was not preserved: %v", err)
				}
				if _, ok := completedAccountSwitchSessions.Load(lock.completedSessionKey()); ok {
					t.Fatal("obsolete completed session was retained")
				}
				if err := lock.release(original.SessionID); err != nil || readAccountSwitchPayload(t, lock) != fresh {
					t.Fatalf("late release changed replacement: %v", err)
				}
				return
			}
			if err := guard.Close(); err != nil {
				t.Fatal(err)
			}
			ran := false
			if err := next.WithLock("next", func() error {
				ran = true
				fresh := readAccountSwitchPayload(t, next)
				if fresh.SessionID == original.SessionID {
					t.Fatal("next transaction reused completed session")
				}
				if err := lock.release(original.SessionID); err != nil || readAccountSwitchPayload(t, next) != fresh {
					t.Fatalf("old release deleted new session: %v", err)
				}
				return nil
			}); err != nil || !ran {
				t.Fatalf("next switch did not recover: ran=%v err=%v", ran, err)
			}
			if err := next.LastReleaseError(); err != nil {
				t.Fatalf("successful release retained an error: %v", err)
			}
			if _, ok := completedAccountSwitchSessions.Load(lock.completedSessionKey()); ok {
				t.Fatal("successful release retained a completed session")
			}
			if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
				t.Fatalf("successful retry left JSON lock: %v", err)
			}
		})
	}
}

func TestCrossProcessAccountSwitchLockConcurrentReclaim(t *testing.T) {
	dir := t.TempDir()
	lock := NewCrossProcessAccountSwitchLock(dir)
	child := exec.Command(os.Args[0], "-test.run=^$")
	if err := child.Run(); err != nil {
		t.Fatal(err)
	}
	pid := int64(child.Process.Pid)
	if host.InspectProcessStatus(pid) != host.ProcessStateExited {
		t.Fatal("controlled child must have exited")
	}
	writeAccountSwitchPayload(t, lock, lockPayload{PID: pid, SessionID: "expired", LastHeartbeat: 1})
	start := make(chan struct{})
	results := make(chan error, 16)
	var wg sync.WaitGroup
	for range cap(results) {
		wg.Go(func() {
			<-start
			results <- NewCrossProcessAccountSwitchLock(dir).acquireContext(t.Context(), "contender", "new", int64(os.Getpid()))
		})
	}
	close(start)
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("concurrent stale reclaim produced %d winners", winners)
	}
}

func TestCrossProcessAccountSwitchLockHolderExit(t *testing.T) {
	for _, mode := range []string{"1", "guard"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessAccountSwitchLock$")
			cmd.Env = append(os.Environ(), lockHelperEnv+"="+mode, lockDirEnv+"="+dir)
			var output bytes.Buffer
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			})
			waitForTestFile(t, filepath.Join(dir, "ready"))
			pid := int64(cmd.Process.Pid)
			if got := host.InspectProcessStatus(pid); got != host.ProcessStateAlive {
				t.Fatalf("live child state = %v", got)
			}
			lock := NewCrossProcessAccountSwitchLock(dir)
			done := make(chan error, 1)
			if mode == "guard" {
				go func() { done <- lock.acquireContext(t.Context(), "parent", "parent", int64(os.Getpid())) }()
				select {
				case err := <-done:
					t.Fatalf("child guard bypassed: %v", err)
				case <-time.After(50 * time.Millisecond):
				}
			}
			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if got := host.InspectProcessStatus(pid); got != host.ProcessStateExited {
				t.Fatalf("reaped child state = %v", got)
			}
			if mode == "1" {
				payload := readAccountSwitchPayload(t, lock)
				payload.RestartPending = true
				writeAccountSwitchPayload(t, lock, payload)
				if lock.isStale() {
					t.Fatal("fresh restartPending lock reclaimed after process exit")
				}
				payload.LastHeartbeat = 1
				writeAccountSwitchPayload(t, lock, payload)
				if !lock.isStale() {
					t.Fatal("expired restartPending lock was not reclaimable after confirmed exit")
				}
				payload.RestartPending = false
				payload.LastHeartbeat = time.Now().UnixMilli()
				writeAccountSwitchPayload(t, lock, payload)
				go func() { done <- lock.acquireContext(t.Context(), "parent", "parent", int64(os.Getpid())) }()
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("recovery after process exit: %v\n%s", err, output.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("OS guard not released after holder exit")
			}
			lock.release("parent")
		})
	}
}

func waitForTestFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
