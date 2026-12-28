package model

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// GlobalShortcutIDToggleWindow 是拉起/隐藏主窗口的语义化全局快捷键 ID（Linux Wayland Portal 依赖此 ID 持久化用户改绑）。
	GlobalShortcutIDToggleWindow = "toggle-window"
	// GlobalShortcutIDToggleTray 是打开/收起托盘面板的语义化全局快捷键 ID。
	GlobalShortcutIDToggleTray = "toggle-tray"

	GlobalShortcutStateDisabled    = "disabled"
	GlobalShortcutStateActive      = "active"
	GlobalShortcutStateUnsupported = "unsupported"
	GlobalShortcutStateError       = "error"

	GlobalShortcutReasonConflict           = "conflict"
	GlobalShortcutReasonNoTray             = "no_tray"
	GlobalShortcutReasonPortalDenied       = "portal_denied"
	GlobalShortcutReasonPortalDesktopEntry = "portal_desktop_entry"
	GlobalShortcutReasonUnsupported        = "unsupported"
)

var (
	ErrGlobalShortcutInvalid       = errors.New("invalid global shortcut")
	ErrGlobalShortcutReserved      = errors.New("reserved global shortcut")
	ErrGlobalShortcutMacOptionOnly = errors.New("macOS requires Cmd, Ctrl, or Shift with Option")
	ErrGlobalShortcutDuplicate     = errors.New("duplicate global shortcut")
)

// GlobalShortcutSlotStatus 描述单个全局快捷键槽位的当前注册状态。
type GlobalShortcutSlotStatus struct {
	ID           string `json:"id"`
	Configured   string `json:"configured,omitempty"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
	BoundKeys    string `json:"bound_keys,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// GlobalShortcutsStatus 描述桌面全局快捷键的整体运行时状态。
type GlobalShortcutsStatus struct {
	TrayAvailable bool                     `json:"tray_available"`
	Window        GlobalShortcutSlotStatus `json:"window"`
	Tray          GlobalShortcutSlotStatus `json:"tray"`
}

var (
	msgGlobalShortcutToggleWindow = LocalizedMessage{
		"zh-CN": "显示或隐藏 Antigravity Studio 主窗口",
		"en-US": "Show or hide Antigravity Studio window",
		"zh-TW": "顯示或隱藏 Antigravity Studio 主視窗",
		"ja":    "Antigravity Studio ウィンドウを表示/非表示",
		"ko":    "Antigravity Studio 창 표시 또는 숨기기",
		"es":    "Mostrar u ocultar la ventana de Antigravity Studio",
		"pt-BR": "Mostrar ou ocultar a janela do Antigravity Studio",
		"id":    "Tampilkan atau sembunyikan jendela Antigravity Studio",
		"vi":    "Hiện hoặc ẩn cửa sổ Antigravity Studio",
		"ru":    "Показать или скрыть окно Antigravity Studio",
	}
	msgGlobalShortcutToggleTray = LocalizedMessage{
		"zh-CN": "打开或收起 Antigravity Studio 托盘面板",
		"en-US": "Toggle Antigravity Studio tray panel",
		"zh-TW": "開啟或收起 Antigravity Studio 系統匣面板",
		"ja":    "Antigravity Studio トレイパネルを開閉",
		"ko":    "Antigravity Studio 트레이 패널 열기 또는 닫기",
		"es":    "Abrir o cerrar el panel de la bandeja de Antigravity Studio",
		"pt-BR": "Abrir ou fechar o painel da bandeja do Antigravity Studio",
		"id":    "Buka atau tutup panel baki Antigravity Studio",
		"vi":    "Mở hoặc đóng bảng khay hệ thống Antigravity Studio",
		"ru":    "Открыть или скрыть панель трея Antigravity Studio",
	}
)

// GlobalShortcutDescription 返回供系统（如 Linux Wayland Portal）展示的本地化快捷键说明。
func GlobalShortcutDescription(id, lang string) string {
	switch id {
	case GlobalShortcutIDToggleWindow:
		return msgGlobalShortcutToggleWindow.Text(lang)
	case GlobalShortcutIDToggleTray:
		return msgGlobalShortcutToggleTray.Text(lang)
	default:
		return id
	}
}

var globalShortcutNamedKeys = map[string]string{
	"space":     "Space",
	"enter":     "Enter",
	"return":    "Enter",
	"tab":       "Tab",
	"backspace": "Backspace",
	"delete":    "Delete",
	"del":       "Delete",
	"insert":    "Insert",
	"ins":       "Insert",
	"home":      "Home",
	"end":       "End",
	"pageup":    "PageUp",
	"pagedown":  "PageDown",
	"up":        "Up",
	"down":      "Down",
	"left":      "Left",
	"right":     "Right",
	"plus":      "+",
	"numdec":    "NumDec",
	"numadd":    "NumAdd",
	"numsub":    "NumSub",
	"nummult":   "NumMult",
	"numdiv":    "NumDiv",
}

var globalShortcutPunctuation = map[byte]bool{
	'-': true, '=': true, '+': true, '[': true, ']': true, '\\': true,
	';': true, '\'': true, ',': true, '.': true, '/': true, '`': true,
}

var globalShortcutReserved = map[string]bool{
	"Alt+F4":            true,
	"Ctrl+Alt+Delete":   true,
	"Alt+Tab":           true,
	"Super+Tab":         true,
	"Super+Space":       true,
	"Ctrl+Space":        true,
	"Super+Q":           true,
	"Super+W":           true,
	"Super+H":           true,
	"Super+M":           true,
	"Super+C":           true,
	"Super+V":           true,
	"Super+X":           true,
	"Super+A":           true,
	"Super+Z":           true,
	"Super+Y":           true,
	"Super+Shift+Z":     true,
	"Ctrl+C":            true,
	"Ctrl+V":            true,
	"Ctrl+X":            true,
	"Ctrl+A":            true,
	"Ctrl+Z":            true,
	"Ctrl+Y":            true,
	"Ctrl+Shift+Z":      true,
	"CmdOrCtrl+Q":       true,
	"CmdOrCtrl+W":       true,
	"CmdOrCtrl+H":       true,
	"CmdOrCtrl+M":       true,
	"CmdOrCtrl+C":       true,
	"CmdOrCtrl+V":       true,
	"CmdOrCtrl+X":       true,
	"CmdOrCtrl+A":       true,
	"CmdOrCtrl+Z":       true,
	"CmdOrCtrl+Y":       true,
	"CmdOrCtrl+Shift+Z": true,
}

type parsedGlobalShortcut struct {
	cmdOrCtrl bool
	super     bool
	ctrl      bool
	alt       bool
	shift     bool
	key       string
	fnNum     int
}

func splitAcceleratorParts(raw string) []string {
	parts := strings.Split(raw, "+")
	if strings.HasSuffix(raw, "++") {
		return append(parts[:len(parts)-2], "+")
	}
	if raw == "+" {
		return []string{"+"}
	}
	return parts
}

func parseGlobalShortcutKey(tok string) (string, int, bool) {
	lower := strings.ToLower(tok)
	if len(tok) == 1 {
		b := tok[0]
		switch {
		case b >= 'a' && b <= 'z':
			return strings.ToUpper(tok), 0, true
		case b >= 'A' && b <= 'Z':
			return tok, 0, true
		case b >= '0' && b <= '9':
			return tok, 0, true
		case globalShortcutPunctuation[b]:
			return tok, 0, true
		}
		return "", 0, false
	}
	if named, ok := globalShortcutNamedKeys[lower]; ok {
		return named, 0, true
	}
	if strings.HasPrefix(lower, "num") && len(lower) == 4 && lower[3] >= '0' && lower[3] <= '9' {
		return "Num" + lower[3:], 0, true
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(lower[1:], "%d", &n); err == nil && n >= 1 && n <= 24 && fmt.Sprint(n) == lower[1:] {
			return fmt.Sprintf("F%d", n), n, true
		}
	}
	return "", 0, false
}

func parseGlobalShortcut(raw string) (parsedGlobalShortcut, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return parsedGlobalShortcut{}, nil
	}
	parts := splitAcceleratorParts(trimmed)
	if len(parts) == 0 || len(parts) > 5 {
		return parsedGlobalShortcut{}, fmt.Errorf("%w: %q", ErrGlobalShortcutInvalid, raw)
	}
	var p parsedGlobalShortcut
	for i, rawPart := range parts {
		tok := strings.TrimSpace(rawPart)
		if tok == "" {
			return parsedGlobalShortcut{}, fmt.Errorf("%w: %q", ErrGlobalShortcutInvalid, raw)
		}
		if i < len(parts)-1 {
			switch strings.ToLower(tok) {
			case "cmdorctrl", "commandorcontrol":
				p.cmdOrCtrl = true
			case "super", "cmd", "command", "meta", "win":
				p.super = true
			case "ctrl", "control":
				p.ctrl = true
			case "alt", "option", "opt":
				p.alt = true
			case "shift":
				p.shift = true
			default:
				return parsedGlobalShortcut{}, fmt.Errorf("%w: unknown modifier %q", ErrGlobalShortcutInvalid, tok)
			}
			continue
		}
		key, fnNum, ok := parseGlobalShortcutKey(tok)
		if !ok {
			return parsedGlobalShortcut{}, fmt.Errorf("%w: unsupported key %q", ErrGlobalShortcutInvalid, tok)
		}
		p.key, p.fnNum = key, fnNum
	}
	if p.key == "" {
		return parsedGlobalShortcut{}, fmt.Errorf("%w: missing key", ErrGlobalShortcutInvalid)
	}
	if p.fnNum == 0 && !p.cmdOrCtrl && !p.super && !p.ctrl && !p.alt {
		return parsedGlobalShortcut{}, fmt.Errorf("%w: modifier required", ErrGlobalShortcutInvalid)
	}
	return p, nil
}

func (p parsedGlobalShortcut) canonical(goos string) string {
	if p.key == "" {
		return ""
	}
	super, ctrl := p.super, p.ctrl
	cmdOrCtrl := p.cmdOrCtrl
	if cmdOrCtrl && goos != "" {
		cmdOrCtrl = false
		if goos == "darwin" {
			super = true
		} else {
			ctrl = true
		}
	}
	parts := make([]string, 0, 5)
	if cmdOrCtrl {
		parts = append(parts, "CmdOrCtrl")
	}
	if super {
		parts = append(parts, "Super")
	}
	if ctrl {
		parts = append(parts, "Ctrl")
	}
	if p.alt {
		parts = append(parts, "Alt")
	}
	if p.shift {
		parts = append(parts, "Shift")
	}
	return strings.Join(append(parts, p.key), "+")
}

// NormalizeGlobalShortcut 校验并规范化全局快捷键配置串（空串表示关闭）。
func NormalizeGlobalShortcut(raw string) (string, error) {
	p, err := parseGlobalShortcut(raw)
	if err != nil {
		return "", err
	}
	if p.key == "" {
		return "", nil
	}
	canonical := p.canonical("")
	if globalShortcutReserved[canonical] {
		return "", fmt.Errorf("%w: %s", ErrGlobalShortcutReserved, canonical)
	}
	return canonical, nil
}

// ValidateGlobalShortcutForPlatform 对规范化后的快捷键执行平台特定限制检查。
func ValidateGlobalShortcutForPlatform(raw, goos string) (string, error) {
	p, err := parseGlobalShortcut(raw)
	if err != nil {
		return "", err
	}
	if p.key == "" {
		return "", nil
	}
	canonical := p.canonical("")
	if globalShortcutReserved[canonical] || (goos != "" && globalShortcutReserved[p.canonical(goos)]) {
		return "", fmt.Errorf("%w: %s", ErrGlobalShortcutReserved, canonical)
	}
	if goos == "darwin" {
		if p.fnNum > 20 {
			return "", fmt.Errorf("%w: %s is unsupported on macOS", ErrGlobalShortcutInvalid, p.key)
		}
		// macOS 15+ 禁止单独 Option + 非功能键注册全局热键。
		if p.fnNum == 0 && p.alt && !p.super && !p.ctrl && !p.shift && !p.cmdOrCtrl {
			return "", fmt.Errorf("%w: %s", ErrGlobalShortcutMacOptionOnly, canonical)
		}
	}
	return canonical, nil
}

// NormalizeGlobalShortcutPair 同时规范化主窗口与托盘面板两个全局快捷键，并阻止两者冲突。
func NormalizeGlobalShortcutPair(windowRaw, trayRaw, goos string) (string, string, error) {
	winAcc, err := ValidateGlobalShortcutForPlatform(windowRaw, goos)
	if err != nil {
		return "", "", err
	}
	trayAcc, err := ValidateGlobalShortcutForPlatform(trayRaw, goos)
	if err != nil {
		return "", "", err
	}
	if winAcc != "" && trayAcc != "" {
		wp, _ := parseGlobalShortcut(winAcc)
		tp, _ := parseGlobalShortcut(trayAcc)
		if wp.canonical(goos) == tp.canonical(goos) {
			return "", "", fmt.Errorf("%w: %s", ErrGlobalShortcutDuplicate, winAcc)
		}
	}
	return winAcc, trayAcc, nil
}
