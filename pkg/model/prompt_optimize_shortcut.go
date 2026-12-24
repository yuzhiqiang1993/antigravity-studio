package model

import "strings"

const (
	// DefaultPromptOptimizeShortcut 是提示词优化的默认跨平台快捷键（macOS 显示 ⌥P，Win/Linux 显示 Alt+P）。
	DefaultPromptOptimizeShortcut = "Alt+KeyP"
	// DisabledPromptOptimizeShortcut 表示显式关闭提示词优化快捷键。
	DisabledPromptOptimizeShortcut = "none"
)

var optimizeShortcutAllowedCodes = map[string]bool{
	"KeyA": true, "KeyB": true, "KeyC": true, "KeyD": true, "KeyE": true, "KeyF": true,
	"KeyG": true, "KeyH": true, "KeyI": true, "KeyJ": true, "KeyK": true, "KeyL": true,
	"KeyM": true, "KeyN": true, "KeyO": true, "KeyP": true, "KeyQ": true, "KeyR": true,
	"KeyS": true, "KeyT": true, "KeyU": true, "KeyV": true, "KeyW": true, "KeyX": true,
	"KeyY": true, "KeyZ": true,
	"Digit0": true, "Digit1": true, "Digit2": true, "Digit3": true, "Digit4": true,
	"Digit5": true, "Digit6": true, "Digit7": true, "Digit8": true, "Digit9": true,
	"F1": true, "F2": true, "F3": true, "F4": true, "F5": true, "F6": true,
	"F7": true, "F8": true, "F9": true, "F10": true, "F11": true, "F12": true,
	"Minus": true, "Equal": true, "BracketLeft": true, "BracketRight": true,
	"Backslash": true, "Semicolon": true, "Quote": true, "Comma": true,
	"Period": true, "Slash": true, "Backquote": true,
}

var optimizeShortcutForbiddenCombos = map[string]bool{
	"Mod+KeyC":       true,
	"Mod+KeyV":       true,
	"Mod+KeyX":       true,
	"Mod+KeyA":       true,
	"Mod+KeyZ":       true,
	"Mod+KeyY":       true,
	"Mod+KeyQ":       true,
	"Mod+KeyW":       true,
	"Mod+KeyH":       true,
	"Mod+KeyM":       true,
	"Mod+Shift+KeyZ": true,
	"Alt+F4":         true,
}

func isOptimizeShortcutFunctionKey(code string) bool {
	if len(code) < 2 || code[0] != 'F' {
		return false
	}
	return optimizeShortcutAllowedCodes[code]
}

// NormalizePromptOptimizeShortcut 规范化快捷键配置串。
// 空串、默认组合或非法/受保护组合均归一化为空串（表示采用默认 Mod+KeyP）；显式禁用统一归一化为 "none"。
func NormalizePromptOptimizeShortcut(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if lower == DisabledPromptOptimizeShortcut || lower == "off" || lower == "disabled" {
		return DisabledPromptOptimizeShortcut
	}
	parts := strings.Split(trimmed, "+")
	if len(parts) == 0 || len(parts) > 5 {
		return ""
	}
	var hasMod, hasCtrl, hasAlt, hasShift, hasMeta bool
	var mainCode string
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return ""
		}
		switch strings.ToLower(tok) {
		case "mod", "cmdorctrl":
			hasMod = true
		case "ctrl", "control":
			hasCtrl = true
		case "alt", "option", "opt":
			hasAlt = true
		case "shift":
			hasShift = true
		case "meta", "cmd", "command", "super", "win":
			hasMeta = true
		default:
			if mainCode != "" || !optimizeShortcutAllowedCodes[tok] {
				return ""
			}
			mainCode = tok
		}
	}
	if mainCode == "" {
		return ""
	}
	if !isOptimizeShortcutFunctionKey(mainCode) && !hasMod && !hasCtrl && !hasAlt && !hasMeta {
		return ""
	}
	ordered := make([]string, 0, 5)
	if hasMod {
		ordered = append(ordered, "Mod")
	}
	if hasCtrl {
		ordered = append(ordered, "Ctrl")
	}
	if hasAlt {
		ordered = append(ordered, "Alt")
	}
	if hasShift {
		ordered = append(ordered, "Shift")
	}
	if hasMeta {
		ordered = append(ordered, "Meta")
	}
	ordered = append(ordered, mainCode)
	normalized := strings.Join(ordered, "+")
	if optimizeShortcutForbiddenCombos[normalized] {
		return ""
	}
	if normalized == DefaultPromptOptimizeShortcut {
		return ""
	}
	return normalized
}

// EffectivePromptOptimizeShortcut 返回运行时实际生效的快捷键（空配置回落到默认 Mod+KeyP）。
func EffectivePromptOptimizeShortcut(raw string) string {
	normalized := NormalizePromptOptimizeShortcut(raw)
	if normalized == "" {
		return DefaultPromptOptimizeShortcut
	}
	return normalized
}
