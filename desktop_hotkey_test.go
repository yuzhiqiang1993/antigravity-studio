package main

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type fakeHotkeyBackend struct {
	registered map[string]mygo.GlobalShortcutOptions
	callbacks  map[string]func()
	failFor    map[string]error
	regCount   map[string]int
	unregCount map[string]int
}

func newFakeHotkeyBackend() *fakeHotkeyBackend {
	return &fakeHotkeyBackend{
		registered: map[string]mygo.GlobalShortcutOptions{},
		callbacks:  map[string]func(){},
		failFor:    map[string]error{},
		regCount:   map[string]int{},
		unregCount: map[string]int{},
	}
}

func (f *fakeHotkeyBackend) RegisterWith(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
	if err := f.failFor[acc]; err != nil {
		return err
	}
	if _, exists := f.registered[acc]; exists {
		return errors.New("mygo: shortcut " + acc + " is already registered")
	}
	f.registered[acc] = opts
	f.callbacks[acc] = fn
	f.regCount[acc]++
	return nil
}

func (f *fakeHotkeyBackend) Unregister(acc string) {
	delete(f.registered, acc)
	delete(f.callbacks, acc)
	f.unregCount[acc]++
}

func (f *fakeHotkeyBackend) UnregisterAll() {
	clear(f.registered)
	clear(f.callbacks)
}

func TestGlobalShortcutManagerLifecycleDebounceAndPortal(t *testing.T) {
	backend := newFakeHotkeyBackend()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	var winCalls, trayCalls, changes int
	trayReady := true

	mgr := newGlobalShortcutManager(
		backend,
		func() bool { return trayReady },
		func() { winCalls++ },
		func() { trayCalls++ },
		func() { changes++ },
	)
	mgr.runOnMain = func(fn func()) { fn() }
	mgr.goos = "linux"
	mgr.now = func() time.Time { return now }

	mgr.Start("Alt+Shift+A", "Alt+Shift+T", "zh-CN")
	st := mgr.Status()
	if st.Window.State != model.GlobalShortcutStateActive || st.Tray.State != model.GlobalShortcutStateActive {
		t.Fatalf("unexpected initial status: %+v", st)
	}
	if opts := backend.registered["Alt+Shift+A"]; opts.ID != model.GlobalShortcutIDToggleWindow || opts.Description == "" {
		t.Fatalf("missing semantic ID/description: %+v", opts)
	}

	// 只修改托盘热键时，未变的主窗口热键不应重复注销/注册。
	mgr.Apply("Alt+Shift+A", "Alt+Shift+Y", "zh-CN")
	if backend.regCount["Alt+Shift+A"] != 1 || backend.unregCount["Alt+Shift+A"] != 0 {
		t.Fatalf("unchanged window shortcut should not re-register: reg=%d unreg=%d", backend.regCount["Alt+Shift+A"], backend.unregCount["Alt+Shift+A"])
	}

	// 两个热键互换键位时，应先统一注销再注册，避免假冲突。
	st = mgr.Apply("Alt+Shift+Y", "Alt+Shift+A", "zh-CN")
	if st.Window.State != model.GlobalShortcutStateActive || st.Tray.State != model.GlobalShortcutStateActive {
		t.Fatalf("swapped shortcuts should both succeed: %+v", st)
	}

	// 250ms 内重复触发应防抖丢弃。
	backend.callbacks["Alt+Shift+Y"]()
	backend.callbacks["Alt+Shift+Y"]()
	if winCalls != 1 {
		t.Fatalf("winCalls = %d, want 1", winCalls)
	}
	now = now.Add(300 * time.Millisecond)
	backend.callbacks["Alt+Shift+Y"]()
	if winCalls != 2 {
		t.Fatalf("winCalls after debounce = %d, want 2", winCalls)
	}

	// 暂停期间注销系统热键，恢复后重注册。
	mgr.SetPaused(true)
	if len(backend.registered) != 0 {
		t.Fatalf("expected unregistered while paused, got %v", backend.registered)
	}
	mgr.SetPaused(false)
	if len(backend.registered) != 2 {
		t.Fatalf("expected restored after unpause, got %v", backend.registered)
	}

	// 模拟 Wayland Portal 改键与拒绝。
	backend.registered["Alt+Shift+Y"].OnKeys("Ctrl+Alt+S")
	backend.registered["Alt+Shift+A"].OnKeys("")
	st = mgr.Status()
	if st.Window.BoundKeys != "Ctrl+Alt+S" || st.Window.State != model.GlobalShortcutStateActive {
		t.Fatalf("unexpected portal rebound status: %+v", st.Window)
	}
	if st.Tray.State != model.GlobalShortcutStateError || st.Tray.Reason != model.GlobalShortcutReasonPortalDenied {
		t.Fatalf("unexpected portal denied status: %+v", st.Tray)
	}

	// 托盘不可用时，托盘热键降级为 unsupported，不影响主窗口热键。
	trayReady = false
	st = mgr.Apply("Alt+Shift+Y", "Alt+Shift+A", "en-US")
	if st.Tray.State != model.GlobalShortcutStateUnsupported || st.Tray.Reason != model.GlobalShortcutReasonNoTray {
		t.Fatalf("unexpected no-tray status: %+v", st.Tray)
	}

	// 冲突报错识别 + 解除占用后 Retry 成功。
	backend.failFor["Alt+Shift+K"] = errors.New("mygo: shortcut is already used by another application")
	st = mgr.Apply("Alt+Shift+K", "", "en-US")
	if st.Window.State != model.GlobalShortcutStateError || st.Window.Reason != model.GlobalShortcutReasonConflict {
		t.Fatalf("unexpected conflict status: %+v", st.Window)
	}
	delete(backend.failFor, "Alt+Shift+K")
	st = mgr.Retry()
	if st.Window.State != model.GlobalShortcutStateActive {
		t.Fatalf("retry should recover active status: %+v", st.Window)
	}

	if trayCalls != 0 || changes == 0 {
		t.Fatalf("unexpected counters trayCalls=%d changes=%d", trayCalls, changes)
	}
	mgr.Close()
	if len(backend.registered) != 0 {
		t.Fatalf("expected cleared on close")
	}
}
