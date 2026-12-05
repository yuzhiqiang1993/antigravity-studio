package webview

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

type PageRecoveryConfig struct {
	Name            string
	IsVisible       func() bool
	IsQuitting      func() bool
	Reload          func()
	OnRenderGone    func()
	OnDidFinishLoad func()
	Now             func() time.Time
	Schedule        func(time.Duration, func()) func()
}

// PageRecoveryGuard 为桌面 WebView 提供渲染进程终止后的低内存自愈保护：
// - 窗口隐藏时仅记录脏标记，绝不在后台重新拉起 WebContent 进程，避免内存回涨；
// - 窗口可见时按有上限的短退避自动恢复，并在窗口再次打开/激活时按需补偿重载。
type PageRecoveryGuard struct {
	cfg PageRecoveryConfig

	mu           sync.Mutex
	stopped      bool
	needsReload  bool
	windowStart  time.Time
	autoAttempts int
	timerGen     uint64
	cancelTimer  func()
}

func NewPageRecoveryGuard(cfg PageRecoveryConfig) *PageRecoveryGuard {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Schedule == nil {
		cfg.Schedule = func(delay time.Duration, fn func()) func() {
			timer := time.AfterFunc(delay, fn)
			return func() { timer.Stop() }
		}
	}
	return &PageRecoveryGuard{cfg: cfg}
}

func (g *PageRecoveryGuard) visible() bool {
	return g.cfg.IsVisible != nil && g.cfg.IsVisible()
}

func (g *PageRecoveryGuard) quitting() bool {
	return g.cfg.IsQuitting != nil && g.cfg.IsQuitting()
}

// OnRenderProcessGone 在 WebContent 进程崩溃或被系统回收时触发。
func (g *PageRecoveryGuard) OnRenderProcessGone(reason string) {
	if g == nil || g.quitting() {
		return
	}
	if g.cfg.OnRenderGone != nil {
		g.cfg.OnRenderGone()
	}

	visible := g.visible()
	log.Printf("[WebView] %s render process gone (reason=%s, visible=%v)", g.cfg.Name, reason, visible)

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
		now := g.cfg.Now()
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
			g.cfg.Name, recoveryMaxAutoAttempts, recoveryCrashWindow)
		return
	}
	if !shouldAuto {
		return
	}

	cancel := g.cfg.Schedule(delay, func() {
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

func (g *PageRecoveryGuard) runScheduledReload(gen uint64) {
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

	if g.cfg.Reload != nil {
		log.Printf("[WebView] %s reloading after render process termination", g.cfg.Name)
		g.cfg.Reload()
	}
}

// OnDidFailLoad 记录真实主文档加载失败并标记待恢复，忽略主动取消类错误。
func (g *PageRecoveryGuard) OnDidFailLoad(err *mygo.LoadError) {
	if g == nil || err == nil || isCancelledLoadError(err) || g.quitting() {
		return
	}
	log.Printf("[WebView] %s load failed (code=%d, url=%s): %s", g.cfg.Name, err.Code, err.URL, err.Description)
	g.mu.Lock()
	if !g.stopped {
		g.needsReload = true
	}
	g.mu.Unlock()
}

// OnDidFinishLoad 在页面主文档完成加载后复位恢复标记，保留当前崩溃时间窗预算；
// 防止“加载完成即崩溃”循环清零计数，预算在 60s 时间窗到期或用户激活恢复时重置。
func (g *PageRecoveryGuard) OnDidFinishLoad() {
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
	if g.cfg.OnDidFinishLoad != nil {
		g.cfg.OnDidFinishLoad()
	}
}

// EnsureRecovered 在窗口重新显示或激活时检查是否需要补偿恢复；若本次触发了重载则返回 true。
func (g *PageRecoveryGuard) EnsureRecovered() bool {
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
	if g.cfg.Reload != nil {
		log.Printf("[WebView] %s recovering deferred page on activation", g.cfg.Name)
		g.cfg.Reload()
	}
	return true
}

// NeedsReload 返回当前是否处于待恢复状态。
func (g *PageRecoveryGuard) NeedsReload() bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	needs := !g.stopped && g.needsReload
	g.mu.Unlock()
	return needs
}

// Stop 终止守卫并取消所有挂起定时器（窗口销毁或关闭时调用）。
func (g *PageRecoveryGuard) Stop() {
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

// BindWindowRecovery 为桌面窗口挂载 WebContent 异常退出与主文档加载失败的自愈守卫。
func BindWindowRecovery(
	win *mygo.Window,
	name string,
	initialURL string,
	isVisible func() bool,
	isQuitting func() bool,
	onRenderGone func(),
	onDidFinishLoad func(),
) *PageRecoveryGuard {
	if win == nil {
		return nil
	}
	page := win.Page()
	if page == nil {
		return nil
	}

	guard := NewPageRecoveryGuard(PageRecoveryConfig{
		Name:            name,
		IsVisible:       isVisible,
		IsQuitting:      isQuitting,
		OnRenderGone:    onRenderGone,
		OnDidFinishLoad: onDidFinishLoad,
		Reload: func() {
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
