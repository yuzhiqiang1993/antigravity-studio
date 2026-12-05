package webview

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type fakeRecoveryScheduler struct {
	delays    []time.Duration
	callbacks []func()
	cancelled []bool
}

func (s *fakeRecoveryScheduler) schedule(delay time.Duration, fn func()) func() {
	idx := len(s.callbacks)
	s.delays = append(s.delays, delay)
	s.callbacks = append(s.callbacks, fn)
	s.cancelled = append(s.cancelled, false)
	return func() {
		s.cancelled[idx] = true
	}
}

func (s *fakeRecoveryScheduler) fireLast() {
	idx := len(s.callbacks) - 1
	if idx < 0 || s.cancelled[idx] {
		return
	}
	s.callbacks[idx]()
}

func TestPageRecoveryGuardHiddenDefersUntilActivation(t *testing.T) {
	var visible atomic.Bool
	var reloads int
	var renderGoneCalls int
	sched := &fakeRecoveryScheduler{}

	guard := NewPageRecoveryGuard(PageRecoveryConfig{
		Name:      "main",
		IsVisible: visible.Load,
		Reload:    func() { reloads++ },
		OnRenderGone: func() {
			renderGoneCalls++
		},
		Schedule: sched.schedule,
	})

	// 隐藏态进程被系统回收：不得在后台立即拉起 WebView，仅记录待恢复标记。
	guard.OnRenderProcessGone("killed")
	if renderGoneCalls != 1 {
		t.Fatalf("onRenderGone calls = %d, want 1", renderGoneCalls)
	}
	if reloads != 0 || len(sched.callbacks) != 0 {
		t.Fatalf("hidden window must not reload in background: reloads=%d scheduled=%d", reloads, len(sched.callbacks))
	}
	if !guard.NeedsReload() {
		t.Fatal("expected NeedsReload=true after hidden render process termination")
	}

	// 用户重新打开窗口时按需恢复一次，重复激活不重复重载。
	visible.Store(true)
	if !guard.EnsureRecovered() {
		t.Fatal("expected first EnsureRecovered to trigger reload")
	}
	if reloads != 1 {
		t.Fatalf("reloads = %d, want 1", reloads)
	}
	if guard.NeedsReload() {
		t.Fatal("expected NeedsReload=false after EnsureRecovered")
	}
	if guard.EnsureRecovered() {
		t.Fatal("second EnsureRecovered should be a no-op")
	}
}

func TestPageRecoveryGuardVisibleBackoffLimitAndCancelOnHide(t *testing.T) {
	var visible atomic.Bool
	visible.Store(true)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	var reloads int
	var finishedCalls int
	sched := &fakeRecoveryScheduler{}

	guard := NewPageRecoveryGuard(PageRecoveryConfig{
		Name:            "main",
		IsVisible:       visible.Load,
		Reload:          func() { reloads++ },
		OnDidFinishLoad: func() { finishedCalls++ },
		Now:             func() time.Time { return now },
		Schedule:        sched.schedule,
	})

	// 连续 3 次可见态崩溃应按退避序列恢复。
	wantDelays := []time.Duration{200 * time.Millisecond, 1 * time.Second, 2500 * time.Millisecond}
	for i, wantDelay := range wantDelays {
		now = now.Add(time.Second)
		guard.OnRenderProcessGone("crashed")
		if len(sched.delays) != i+1 || sched.delays[i] != wantDelay {
			t.Fatalf("attempt %d delay = %v, want %v", i+1, sched.delays, wantDelay)
		}
		sched.fireLast()
		if reloads != i+1 {
			t.Fatalf("attempt %d reloads = %d, want %d", i+1, reloads, i+1)
		}
	}

	// 第 4 次在 60s 窗口内触发熔断，不再继续自动调度，保留待恢复状态等待用户重新激活。
	now = now.Add(time.Second)
	guard.OnRenderProcessGone("crashed")
	if len(sched.delays) != 3 {
		t.Fatalf("expected crash loop limit to pause auto-reload, scheduled=%d", len(sched.delays))
	}
	if !guard.NeedsReload() {
		t.Fatal("expected NeedsReload=true while paused after crash loop")
	}

	// 页面成功加载仅清空待恢复标记，不清空 60s 窗口内的崩溃预算；窗口到期后崩溃才重新获得新退避预算。
	guard.OnDidFinishLoad()
	if finishedCalls != 1 {
		t.Fatalf("onDidFinishLoad calls = %d, want 1", finishedCalls)
	}
	if guard.NeedsReload() {
		t.Fatal("expected NeedsReload=false after OnDidFinishLoad")
	}
	now = now.Add(time.Second)
	guard.OnRenderProcessGone("immediate-crash-after-load")
	if len(sched.delays) != 3 {
		t.Fatalf("OnDidFinishLoad must not reset crash budget within 60s window, scheduled=%d", len(sched.delays))
	}

	// 稳定运行超过 60s 时间窗后，再发生崩溃应重置退避并重新从 200ms 开始；等待期间隐藏窗口不得后台重载。
	now = now.Add(recoveryCrashWindow + time.Second)
	guard.OnRenderProcessGone("oom")
	if len(sched.delays) != 4 || sched.delays[3] != 200*time.Millisecond {
		t.Fatalf("expected fresh 200ms backoff after crash window elapsed, got %v", sched.delays)
	}
	visible.Store(false)
	sched.fireLast()
	if reloads != 3 {
		t.Fatalf("window hidden during backoff must not reload, reloads=%d want 3", reloads)
	}
	if !guard.NeedsReload() {
		t.Fatal("expected NeedsReload=true preserved when window hid before backoff fired")
	}
}

func TestPageRecoveryGuardDidFinishLoadDoesNotResetCrashBudget(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	var reloads int
	sched := &fakeRecoveryScheduler{}

	guard := NewPageRecoveryGuard(PageRecoveryConfig{
		Name:      "main",
		IsVisible: func() bool { return true },
		Reload:    func() { reloads++ },
		Now:       func() time.Time { return now },
		Schedule:  sched.schedule,
	})

	// 模拟 4 秒内崩溃 4 次、每次重载后文档都短暂触发 OnDidFinishLoad：
	// 应按 200ms -> 1s -> 2.5s 自动恢复 3 次，第 4 次在 60s 窗口内必须熔断。
	wantDelays := []time.Duration{200 * time.Millisecond, 1 * time.Second, 2500 * time.Millisecond}
	for i, wantDelay := range wantDelays {
		now = now.Add(time.Second)
		guard.OnRenderProcessGone("post-load-crash")
		if len(sched.delays) != i+1 || sched.delays[i] != wantDelay {
			t.Fatalf("attempt %d delays = %v, want %v", i+1, sched.delays, wantDelay)
		}
		sched.fireLast()
		guard.OnDidFinishLoad()
	}

	now = now.Add(time.Second)
	guard.OnRenderProcessGone("post-load-crash-4")
	if len(sched.delays) != 3 || reloads != 3 {
		t.Fatalf("post-load crash loop bypassed 3-attempt cap: delays=%v reloads=%d", sched.delays, reloads)
	}
	if !guard.NeedsReload() {
		t.Fatal("expected NeedsReload=true after post-load crash loop hit cap")
	}
}

func TestPageRecoveryGuardLoadErrorsStopAndQuitting(t *testing.T) {
	var quitting atomic.Bool
	var reloads int
	sched := &fakeRecoveryScheduler{}

	guard := NewPageRecoveryGuard(PageRecoveryConfig{
		Name:       "tray-flyout",
		IsVisible:  func() bool { return true },
		IsQuitting: quitting.Load,
		Reload:     func() { reloads++ },
		Schedule:   sched.schedule,
	})

	// 取消类加载错误不应置脏；真实错误应置脏待恢复。
	guard.OnDidFailLoad(&mygo.LoadError{Code: -999, URL: "/", Description: "cancelled"})
	if guard.NeedsReload() {
		t.Fatal("cancelled load error should be ignored")
	}
	guard.OnDidFailLoad(&mygo.LoadError{Code: -1004, URL: "/", Description: "Could not connect to the server."})
	if !guard.NeedsReload() {
		t.Fatal("real load failure should mark NeedsReload=true")
	}

	// 退出阶段忽略恢复，防止关闭时拉起进程。
	quitting.Store(true)
	if guard.EnsureRecovered() || reloads != 0 {
		t.Fatal("EnsureRecovered must be a no-op while quitting")
	}

	// Stop 会取消已挂起的自动恢复定时器并清空待恢复状态。
	quitting.Store(false)
	guard.OnRenderProcessGone("killed")
	if len(sched.cancelled) != 1 || sched.cancelled[0] {
		t.Fatalf("expected pending recovery timer, cancelled=%v", sched.cancelled)
	}
	guard.Stop()
	if !sched.cancelled[0] {
		t.Fatal("Stop must cancel pending recovery timer")
	}
	if guard.NeedsReload() || guard.EnsureRecovered() {
		t.Fatal("stopped guard must not reload")
	}
}
