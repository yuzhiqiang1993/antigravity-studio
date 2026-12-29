package controlplane

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func normalizeSettingsPreset(raw string) (string, error) {
	preset := strings.ToLower(strings.TrimSpace(raw))
	switch preset {
	case model.SettingsPresetLight, model.SettingsPresetSaver, model.SettingsPresetDefault:
		return preset, nil
	default:
		return "", fmt.Errorf("不支持的场景预设 %q，仅支持 light（轻驻留）、saver（省额度）或 default（恢复默认）", raw)
	}
}

func formatGlobalShortcutError(err error) error {
	switch {
	case errors.Is(err, model.ErrGlobalShortcutDuplicate):
		return fmt.Errorf("显示主窗口与切换托盘不能使用相同快捷键")
	case errors.Is(err, model.ErrGlobalShortcutMacOptionOnly):
		return fmt.Errorf("macOS 下 Option 不能单独搭配非功能键，请同时包含 Cmd、Ctrl 或 Shift")
	case errors.Is(err, model.ErrGlobalShortcutReserved):
		return fmt.Errorf("该快捷键属于系统或应用保留组合，请换用其他快捷键")
	default:
		return fmt.Errorf("全局快捷键格式无效（示例 CmdOrCtrl+Shift+Space，传空字符串可关闭）: %v", err)
	}
}

// 合并未指定的旧值后一次性校验两组快捷键。
func applyGlobalShortcutsLocked(c *model.AppConfig, winPtr, trayPtr *string) error {
	if winPtr == nil && trayPtr == nil {
		return nil
	}
	winRaw := c.GlobalShowWindowShortcut
	if winPtr != nil {
		winRaw = *winPtr
	}
	trayRaw := c.GlobalToggleTrayShortcut
	if trayPtr != nil {
		trayRaw = *trayPtr
	}
	winAcc, trayAcc, err := model.NormalizeGlobalShortcutPair(winRaw, trayRaw, runtime.GOOS)
	if err != nil {
		return formatGlobalShortcutError(err)
	}
	c.GlobalShowWindowShortcut = winAcc
	c.GlobalToggleTrayShortcut = trayAcc
	return nil
}
