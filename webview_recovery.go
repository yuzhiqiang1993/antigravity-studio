package main

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	recoveryCrashWindow     = 60 * time.Second
	recoveryMaxAutoAttempts = 3
)

var recoveryBackoffs = [...]time.Duration{
	200 * time.Millisecond,
	1 * time.Second,
	2500 * time.Millisecond,
}

type pageRecoveryConfig struct {
	name            string
	isVisible       func() bool
	isQuitting      func() bool
	reload          func()
	onRenderGone    func()
	onDidFinishLoad func()
	now             func() time.Time
	schedule        func(time.Duration, func()) func()
}

// pageRecoveryGuard 为桌面 WebView 提供渲染进程终止后的低内存自愈保护：
// - 窗口隐藏时仅记录脏标记，绝不在后台重新拉起 WebContent 进程，避免内存回涨；
// - 窗口可见时按有上限的短退避自动恢复，并在窗口再次打开/激活时按需补偿重载。
type pageRecoveryGuard struct {
	cfg pageRecoveryConfig

	mu           sync.Mutex
	stopped      bool
	needsReload  bool
	windowStart  time.Time
	autoAttempts int
	timerGen     uint64
	cancelTimer  func()
}

func newPageRecoveryGuard(cfg pageRecoveryConfig) *pageRecoveryGuard {
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.schedule == nil {
		cfg.schedule = func(delay time.Duration, fn func()) func() {
			timer := time.AfterFunc(delay, fn)
			return func() { timer.Stop() }
		}
	}
	return &pageRecoveryGuard{cfg: cfg}
}

func (g *pageRecoveryGuard) visible() bool {
	return g.cfg.isVisible != nil && g.cfg.isVisible()
}

func (g *pageRecoveryGuard) quitting() bool {
	return g.cfg.isQuitting != nil && g.cfg.isQuitting()
}

// OnRenderProcessGone 在 WebContent 进程崩溃或被系统回收时触发。
func (g *pageRecoveryGuard) OnRenderProcessGone(reason string) {
	if g == nil || g.quitting() {
		return
	}
	if g.cfg.onRenderGone != nil {
		g.cfg.onRenderGone()
	}

	visible := g.visible()
	log.Printf("[WebView] %s render process gone (reason=%s, visible=%v)", g.cfg.name, reason, visible)

	var (
		prevCancel func()
		delay      time.Duration
		gen        uint64
		shouldAuto bool
		hitLimit   bool
	)

	g.mu.Lock()
	if g.stopped {
		g.mu.Unlock()
		return
	}
	g.needsReload = true
	prevCancel = g.cancelTimer
	g.cancelTimer = nil
	g.timerGen++
	gen = g.timerGen

	if visible {
		now := g.cfg.now()
		if g.windowStart.IsZero() || now.Sub(g.windowStart) > recoveryCrashWindow {
			g.windowStart = now
			g.autoAttempts = 0
		}
		if g.autoAttempts >= recoveryMaxAutoAttempts {
			hitLimit = true
		} else {
			delay = recoveryBackoffs[min(g.autoAttempts, len(recoveryBackoffs)-1)]
			g.autoAttempts++
			shouldAuto = true
		}
	}
	g.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	if hitLimit {
		log.Printf("[WebView] %s auto-recovery paused after %d attempts within %v; waiting for next activation",
			g.cfg.name, recoveryMaxAutoAttempts, recoveryCrashWindow)
		return
	}
	if !shouldAuto {
		return
	}

	cancel := g.cfg.schedule(delay, func() {
		g.runScheduledReload(gen)
	})
	g.mu.Lock()
	if g.stopped || g.timerGen != gen {
		g.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		return
	}
	g.cancelTimer = cancel
	g.mu.Unlock()
}

func (g *pageRecoveryGuard) runScheduledReload(gen uint64) {
	if g == nil || g.quitting() {
		return
	}
	visible := g.visible()

	g.mu.Lock()
	if g.stopped || g.timerGen != gen || !g.needsReload {
		g.mu.Unlock()
		return
	}
	g.cancelTimer = nil
	if !visible {
		// 等待期间窗口已被隐藏，保留 needsReload 延迟到下次显示再恢复，不在后台拉起进程。
		g.mu.Unlock()
		return
	}
	g.needsReload = false
	g.mu.Unlock()

	if g.cfg.reload != nil {
		log.Printf("[WebView] %s reloading after render process termination", g.cfg.name)
		g.cfg.reload()
	}
}

// OnDidFailLoad 记录真实主文档加载失败并标记待恢复，忽略主动取消类错误。
func (g *pageRecoveryGuard) OnDidFailLoad(err *mygo.LoadError) {
	if g == nil || err == nil || isCancelledLoadError(err) || g.quitting() {
		return
	}
	log.Printf("[WebView] %s load failed (code=%d, url=%s): %s", g.cfg.name, err.Code, err.URL, err.Description)
	g.mu.Lock()
	if !g.stopped {
		g.needsReload = true
	}
	g.mu.Unlock()
}

// OnDidFinishLoad 在页面主文档完成加载后复位恢复标记，保留当前崩溃时间窗预算；
// 防止“加载完成即崩溃”循环清零计数，预算在 60s 时间窗到期或用户激活恢复时重置。
func (g *pageRecoveryGuard) OnDidFinishLoad() {
	if g == nil {
		return
	}
	g.mu.Lock()
	if g.stopped {
		g.mu.Unlock()
		return
	}
	g.needsReload = false
	g.timerGen++
	prevCancel := g.cancelTimer
	g.cancelTimer = nil
	g.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	if g.cfg.onDidFinishLoad != nil {
		g.cfg.onDidFinishLoad()
	}
}

// EnsureRecovered 在窗口重新显示或激活时检查是否需要补偿恢复；若本次触发了重载则返回 true。
func (g *pageRecoveryGuard) EnsureRecovered() bool {
	if g == nil || g.quitting() {
		return false
	}
	g.mu.Lock()
	if g.stopped || !g.needsReload {
		g.mu.Unlock()
		return false
	}
	g.needsReload = false
	g.autoAttempts = 0
	g.windowStart = time.Time{}
	g.timerGen++
	prevCancel := g.cancelTimer
	g.cancelTimer = nil
	g.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	if g.cfg.reload != nil {
		log.Printf("[WebView] %s recovering deferred page on activation", g.cfg.name)
		g.cfg.reload()
	}
	return true
}

// NeedsReload 返回当前是否处于待恢复状态。
func (g *pageRecoveryGuard) NeedsReload() bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	needs := !g.stopped && g.needsReload
	g.mu.Unlock()
	return needs
}

// Stop 终止守卫并取消所有挂起定时器（窗口销毁或关闭时调用）。
func (g *pageRecoveryGuard) Stop() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.stopped = true
	g.needsReload = false
	g.timerGen++
	prevCancel := g.cancelTimer
	g.cancelTimer = nil
	g.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
}

func isCancelledLoadError(err *mygo.LoadError) bool {
	if err == nil {
		return true
	}
	if err.Code == -999 {
		return true
	}
	desc := strings.ToLower(err.Description)
	return strings.Contains(desc, "cancel")
}

func attachPageRecovery(
	win *mygo.Window,
	name string,
	initialURL string,
	isVisible func() bool,
	isQuitting func() bool,
	onRenderGone func(),
	onDidFinishLoad func(),
) *pageRecoveryGuard {
	if win == nil {
		return nil
	}
	page := win.Page()
	if page == nil {
		return nil
	}

	guard := newPageRecoveryGuard(pageRecoveryConfig{
		name:            name,
		isVisible:       isVisible,
		isQuitting:      isQuitting,
		onRenderGone:    onRenderGone,
		onDidFinishLoad: onDidFinishLoad,
		reload: func() {
			if win.IsDestroyed() {
				return
			}
			p := win.Page()
			if p == nil {
				return
			}
			curURL := strings.TrimSpace(p.URL())
			if curURL == "" || curURL == "about:blank" {
				if err := p.LoadURL(initialURL); err != nil {
					log.Printf("[WebView] %s LoadURL(%s) failed: %v", name, initialURL, err)
				}
				return
			}
			p.Reload()
		},
	})

	page.OnRenderProcessGone(guard.OnRenderProcessGone)
	page.OnDidFailLoad(guard.OnDidFailLoad)
	page.OnDidFinishLoad(guard.OnDidFinishLoad)
	win.OnClosed(guard.Stop)
	return guard
}
