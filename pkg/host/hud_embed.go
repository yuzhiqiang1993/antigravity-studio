package host

import _ "embed"

// ComposerHUDJS 保存编译期嵌入的 Composer HUD 注入脚本源码，供 pkg/host/cdp 使用。
//
//go:embed composer_hud.js
var ComposerHUDJS string
