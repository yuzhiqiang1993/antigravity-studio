package main

import (
	"errors"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const globalShortcutDebounce = 250 * time.Millisecond

type globalShortcutBackend interface {
	RegisterWith(acc string, opts mygo.GlobalShortcutOptions, fn func()) error
	Unregister(acc string)
	UnregisterAll()
}

type mygoGlobalShortcutBackend struct{}

func (mygoGlobalShortcutBackend) RegisterWith(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
	return mygo.GlobalShortcut.RegisterWith(acc, opts, fn)
}

func (mygoGlobalShortcutBackend) Unregister(acc string) { mygo.GlobalShortcut.Unregister(acc) }

func (mygoGlobalShortcutBackend) UnregisterAll() { mygo.GlobalShortcut.UnregisterAll() }

type globalShortcutSlot struct {
	id         string
	configured string
	registered string
	generation uint64
	status     model.GlobalShortcutSlotStatus
	lastFired  time.Time
}

// globalShortcutManager 统一管理主窗口与托盘面板两个桌面全局快捷键的注册、暂停、防抖与状态回传。
// 所有底层注册与注销统一经 runOnMain 串行执行，避免与主线程 UI 回调交叉持锁。
type globalShortcutManager struct {
	mu            sync.Mutex
	backend       globalShortcutBackend
	runOnMain     func(func())
	goos          string
	now           func() time.Time
	trayAvailable func() bool
	onToggleWin   func()
	onToggleTray  func()
	onChange      func()

	ready      bool
	paused     bool
	lang       string
	windowSlot globalShortcutSlot
	traySlot   globalShortcutSlot
}

func newGlobalShortcutManager(
	backend globalShortcutBackend,
	trayAvailable func() bool,
	onToggleWin func(),
	onToggleTray func(),
	onChange func(),
) *globalShortcutManager {
	if backend == nil {
		backend = mygoGlobalShortcutBackend{}
	}
	return &globalShortcutManager{
		backend:       backend,
		runOnMain:     mygo.RunOnMain,
		goos:          runtime.GOOS,
		now:           time.Now,
		trayAvailable: trayAvailable,
		onToggleWin:   onToggleWin,
		onToggleTray:  onToggleTray,
		onChange:      onChange,
		windowSlot:    globalShortcutSlot{id: model.GlobalShortcutIDToggleWindow, status: disabledSlotStatus(model.GlobalShortcutIDToggleWindow, "")},
		traySlot:      globalShortcutSlot{id: model.GlobalShortcutIDToggleTray, status: disabledSlotStatus(model.GlobalShortcutIDToggleTray, "")},
	}
}

func disabledSlotStatus(id, configured string) model.GlobalShortcutSlotStatus {
	return model.GlobalShortcutSlotStatus{
		ID:         id,
		Configured: configured,
		State:      model.GlobalShortcutStateDisabled,
	}
}

func (m *globalShortcutManager) Start(windowAcc, trayAcc, lang string) {
	m.mu.Lock()
	m.ready = true
	m.lang = lang
	m.windowSlot.configured = strings.TrimSpace(windowAcc)
	m.traySlot.configured = strings.TrimSpace(trayAcc)
	m.mu.Unlock()
	m.dispatchReconcile(true)
}

func (m *globalShortcutManager) Apply(windowAcc, trayAcc, lang string) model.GlobalShortcutsStatus {
	m.mu.Lock()
	m.lang = lang
	m.windowSlot.configured = strings.TrimSpace(windowAcc)
	m.traySlot.configured = strings.TrimSpace(trayAcc)
	ready := m.ready
	m.mu.Unlock()
	if ready {
		m.dispatchReconcile(false)
	}
	return m.Status()
}

func (m *globalShortcutManager) Retry() model.GlobalShortcutsStatus {
	m.mu.Lock()
	ready := m.ready
	m.mu.Unlock()
	if ready {
		m.dispatchReconcile(true)
	}
	return m.Status()
}

func (m *globalShortcutManager) SetPaused(paused bool) {
	m.mu.Lock()
	if m.paused == paused {
		m.mu.Unlock()
		return
	}
	m.paused = paused
	ready := m.ready
	m.mu.Unlock()
	if ready {
		m.dispatchReconcile(false)
	}
}

func (m *globalShortcutManager) Close() {
	m.mu.Lock()
	wasReady := m.ready
	m.ready = false
	m.windowSlot.registered = ""
	m.traySlot.registered = ""
	m.windowSlot.generation++
	m.traySlot.generation++
	m.mu.Unlock()
	if wasReady {
		m.runOnMain(func() { m.backend.UnregisterAll() })
	}
}

func (m *globalShortcutManager) Status() model.GlobalShortcutsStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return model.GlobalShortcutsStatus{
		TrayAvailable: m.isTrayAvailable(),
		Window:        m.windowSlot.status,
		Tray:          m.traySlot.status,
	}
}

func (m *globalShortcutManager) isTrayAvailable() bool {
	return m.trayAvailable != nil && m.trayAvailable()
}

func (m *globalShortcutManager) dispatchReconcile(force bool) {
	m.runOnMain(func() { m.reconcileOnMain(force) })
}

type slotPlan struct {
	id        string
	target    string
	prev      string
	available bool
	keep      bool
	gen       uint64
}

func (m *globalShortcutManager) buildPlan(force bool) (paused bool, lang string, plans [2]slotPlan, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return false, "", plans, false
	}
	paused = m.paused
	lang = m.lang
	trayAvail := m.isTrayAvailable()
	slots := [2]*globalShortcutSlot{&m.windowSlot, &m.traySlot}
	avails := [2]bool{true, trayAvail}
	for i, s := range slots {
		target := ""
		if !paused && s.configured != "" && avails[i] {
			if norm, err := model.ValidateGlobalShortcutForPlatform(s.configured, m.goos); err == nil {
				target = norm
			}
		}
		keep := !force && !paused && target != "" && s.registered == target && s.status.State == model.GlobalShortcutStateActive
		if !keep {
			s.generation++
		}
		plans[i] = slotPlan{
			id:        s.id,
			target:    s.configured,
			prev:      s.registered,
			available: avails[i],
			keep:      keep,
			gen:       s.generation,
		}
	}
	return paused, lang, plans, true
}

func (m *globalShortcutManager) reconcileOnMain(force bool) {
	paused, lang, plans, ok := m.buildPlan(force)
	if !ok {
		return
	}
	// 先统一注销需要变更或暂停的旧热键，避免双热键互换键位时发生假冲突。
	unregistered := map[string]bool{}
	for _, p := range plans {
		if !p.keep && p.prev != "" && !unregistered[p.prev] {
			m.backend.Unregister(p.prev)
			unregistered[p.prev] = true
		}
	}
	if paused {
		m.mu.Lock()
		m.windowSlot.registered = ""
		m.traySlot.registered = ""
		m.mu.Unlock()
		return
	}

	var nextReg [2]string
	var nextStatus [2]model.GlobalShortcutSlotStatus
	for i, p := range plans {
		if p.keep {
			nextReg[i] = p.prev
			continue
		}
		id := p.id
		gen := p.gen
		st, reg := m.registerSlot(id, p.target, lang, p.available, gen, func() { m.fire(id) })
		nextReg[i], nextStatus[i] = reg, st
	}

	m.mu.Lock()
	slots := [2]*globalShortcutSlot{&m.windowSlot, &m.traySlot}
	for i, p := range plans {
		if p.keep || slots[i].generation != p.gen {
			continue
		}
		slots[i].registered = nextReg[i]
		// 若 Linux Portal 在 RegisterWith 期间已同步或先到回调 OnKeys（填入 BoundKeys 或 PortalDenied），
		// 不得用初始无 BoundKeys 的 Active 状态覆盖掉真实结果。
		existing := slots[i].status
		portalUpdated := existing.ID == p.id && existing.Configured == nextStatus[i].Configured &&
			(existing.BoundKeys != "" || existing.Reason == model.GlobalShortcutReasonPortalDenied)
		if !(portalUpdated && nextStatus[i].State == model.GlobalShortcutStateActive) {
			slots[i].status = nextStatus[i]
		}
	}
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange()
	}
}

func (m *globalShortcutManager) registerSlot(
	id, configured, lang string,
	available bool,
	gen uint64,
	trigger func(),
) (model.GlobalShortcutSlotStatus, string) {
	if configured == "" {
		return disabledSlotStatus(id, ""), ""
	}
	if !available {
		return model.GlobalShortcutSlotStatus{
			ID:         id,
			Configured: configured,
			State:      model.GlobalShortcutStateUnsupported,
			Reason:     model.GlobalShortcutReasonNoTray,
		}, ""
	}
	acc, err := model.ValidateGlobalShortcutForPlatform(configured, m.goos)
	if err != nil {
		return model.GlobalShortcutSlotStatus{
			ID:           id,
			Configured:   configured,
			State:        model.GlobalShortcutStateError,
			ErrorMessage: err.Error(),
		}, ""
	}
	opts := mygo.GlobalShortcutOptions{
		ID:          id,
		Description: model.GlobalShortcutDescription(id, lang),
		OnKeys: func(keys string) {
			m.handlePortalBoundKeys(id, acc, gen, keys)
		},
	}
	if err := m.backend.RegisterWith(acc, opts, trigger); err != nil {
		log.Printf("[Hotkey] register %s (%s) failed: %v", id, acc, err)
		return classifyRegisterError(id, acc, err), ""
	}
	return model.GlobalShortcutSlotStatus{
		ID:         id,
		Configured: acc,
		State:      model.GlobalShortcutStateActive,
	}, acc
}

func (m *globalShortcutManager) handlePortalBoundKeys(id, acc string, gen uint64, keys string) {
	m.mu.Lock()
	slot := m.slotByID(id)
	if slot == nil || slot.generation != gen {
		m.mu.Unlock()
		return
	}
	trimmed := strings.TrimSpace(keys)
	if trimmed == "" {
		slot.status = model.GlobalShortcutSlotStatus{
			ID:         id,
			Configured: acc,
			State:      model.GlobalShortcutStateError,
			Reason:     model.GlobalShortcutReasonPortalDenied,
		}
	} else {
		slot.status = model.GlobalShortcutSlotStatus{
			ID:         id,
			Configured: acc,
			State:      model.GlobalShortcutStateActive,
			BoundKeys:  trimmed,
		}
	}
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange()
	}
}

func (m *globalShortcutManager) slotByID(id string) *globalShortcutSlot {
	switch id {
	case model.GlobalShortcutIDToggleWindow:
		return &m.windowSlot
	case model.GlobalShortcutIDToggleTray:
		return &m.traySlot
	default:
		return nil
	}
}

func (m *globalShortcutManager) fire(id string) {
	m.mu.Lock()
	if m.paused || !m.ready {
		m.mu.Unlock()
		return
	}
	slot := m.slotByID(id)
	if slot == nil {
		m.mu.Unlock()
		return
	}
	now := m.now()
	if !slot.lastFired.IsZero() && now.Sub(slot.lastFired) < globalShortcutDebounce {
		m.mu.Unlock()
		return
	}
	slot.lastFired = now
	var action func()
	if id == model.GlobalShortcutIDToggleWindow {
		action = m.onToggleWin
	} else if id == model.GlobalShortcutIDToggleTray {
		action = m.onToggleTray
	}
	m.mu.Unlock()

	if action != nil {
		action()
	}
}

func classifyRegisterError(id, acc string, err error) model.GlobalShortcutSlotStatus {
	status := model.GlobalShortcutSlotStatus{
		ID:           id,
		Configured:   acc,
		State:        model.GlobalShortcutStateError,
		ErrorMessage: err.Error(),
	}
	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, errors.ErrUnsupported) || strings.Contains(lower, "unsupported") || strings.Contains(lower, "globalshortcuts portal"):
		status.State = model.GlobalShortcutStateUnsupported
		status.Reason = model.GlobalShortcutReasonUnsupported
	case strings.Contains(lower, "desktop entry") || strings.Contains(lower, "notallowed"):
		status.Reason = model.GlobalShortcutReasonPortalDesktopEntry
	case strings.Contains(lower, "already") || strings.Contains(lower, "another app") || strings.Contains(lower, "used by") || strings.Contains(lower, "hotkey is already registered") || strings.Contains(lower, "1409"):
		status.Reason = model.GlobalShortcutReasonConflict
	}
	return status
}

// newHotkeyManager 创建绑定到当前桌面组合根的全局快捷键管理器。
func (a *desktopApp) newHotkeyManager() *globalShortcutManager {
	return newGlobalShortcutManager(
		nil,
		a.trayCreated.Load,
		a.toggleMainWindow,
		a.toggleTrayFlyout,
		func() {
			a.eventBus.EmitGlobalShortcutsChanged()
			a.requestTrayRefresh()
		},
	)
}

// toggleMainWindow 在后台/失焦/最小化/轻量态时拉起主窗口，已在前台聚焦时自动收起。
func (a *desktopApp) toggleMainWindow() {
	var shouldHide bool
	a.runOnMain(func() {
		win := a.mainWindowPtr.Load()
		shouldHide = win != nil && !win.IsDestroyed() && a.isWindowVisible.Load() && win.IsVisible() && !win.IsMinimized() && win.IsFocused()
		if shouldHide && !a.trayCreated.Load() {
			win.Minimize()
		}
	})
	if shouldHide {
		if !a.trayCreated.Load() {
			return
		}
		if a.configStore.Get().LightweightMode {
			a.applyLightweightMode(true)
			return
		}
		a.hideMainWindow()
		return
	}
	a.showMainWindow()
}

// toggleTrayFlyout 快速展开或收起系统托盘状态浮窗。
func (a *desktopApp) toggleTrayFlyout() {
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.ToggleFlyout()
	}
}
