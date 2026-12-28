package settings

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestGlobalShortcutsUIStatesAndValidation(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1160, 760)
	defer tt.Close()

	cfg := model.AppConfig{
		ConfigRevision:           1,
		Language:                 "zh-CN",
		GlobalShowWindowShortcut: "Alt+Shift+A",
		GlobalToggleTrayShortcut: "Alt+Shift+T",
	}
	e.accept(cfg)
	e.shortcuts.Set(&model.GlobalShortcutsStatus{
		TrayAvailable: true,
		Window: model.GlobalShortcutSlotStatus{
			ID:         model.GlobalShortcutIDToggleWindow,
			Configured: "Alt+Shift+A",
			State:      model.GlobalShortcutStateActive,
			BoundKeys:  "Ctrl+Alt+S",
		},
		Tray: model.GlobalShortcutSlotStatus{
			ID:         model.GlobalShortcutIDToggleTray,
			Configured: "Alt+Shift+T",
			State:      model.GlobalShortcutStateError,
			Reason:     model.GlobalShortcutReasonConflict,
		},
	})
	e.tab.Set(generalTab)
	tt.Frame()

	if !tt.HasText(e.T("settingsGlobalShortcutsTitle")) ||
		!tt.HasText(e.T("settingsGlobalShortcutWindowTitle")) ||
		!tt.HasText(e.T("settingsGlobalShortcutTrayTitle")) {
		t.Fatal("全局快捷键卡片或条目未呈现")
	}
	if !tt.HasText(e.T("settingsGlobalShortcutActive")) ||
		!tt.HasText(e.T("settingsGlobalShortcutBoundBySystem", "keys", "Ctrl+Alt+S")) {
		t.Fatal("未展示 Wayland 系统实际绑定键或已生效状态")
	}
	if !tt.HasText(e.T("settingsGlobalShortcutFailedBadge")) ||
		!tt.HasText(e.T("settingsGlobalShortcutReasonConflict")) {
		t.Fatal("未展示快捷键冲突失败原因")
	}

	// 校验拒绝与另一条全局快捷键重复以及内置快捷键冲突。
	if err := e.validateGlobalShortcut(ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.KeyT}, func(c *model.AppConfig) string { return c.GlobalToggleTrayShortcut }); err == nil {
		t.Fatal("未拦截与托盘快捷键重复的组合")
	}
	if err := e.validateGlobalShortcut(ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyR}, func(*model.AppConfig) string { return "" }); err == nil {
		t.Fatal("未拦截应用内置快捷键 Cmd+R")
	}

	// 托盘不可用时应展示提示。
	e.shortcuts.Set(&model.GlobalShortcutsStatus{
		TrayAvailable: false,
		Window:        model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleWindow, State: model.GlobalShortcutStateActive},
		Tray:          model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleTray, State: model.GlobalShortcutStateUnsupported, Reason: model.GlobalShortcutReasonNoTray},
	})
	tt.Frame()
	if !tt.HasText(e.T("settingsGlobalShortcutReasonNoTray")) {
		t.Fatal("托盘不可用时未展示降级提示")
	}

	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("全局快捷键视图存在响应式违规，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}
