package host

import (
	"embed"
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ComposerHUDJS 保存编译期嵌入的 Composer HUD 核心注入脚本源码（仅内嵌 en-US 基线词典），供 pkg/host/cdp 使用。
//
//go:embed composer_hud.js
var ComposerHUDJS string

//go:embed hud/hud_messages_*.js
var hudMessagesFS embed.FS

// ComposerHUDLocaleBootstrapJS 返回指定语言（非 en-US）的词典引导脚本；
// 既可在首次注入前写入 window.__studioHudLocaleBundles，也可在运行期热切语言时直接调用 __studioRegisterHudLocale。
func ComposerHUDLocaleBootstrapJS(lang string) string {
	norm := model.NormalizeStudioLanguage(lang)
	if norm == "" || norm == "en-US" {
		return ""
	}
	file := "hud/hud_messages_" + strings.ReplaceAll(strings.ToLower(norm), "-", "_") + ".js"
	raw, err := hudMessagesFS.ReadFile(file)
	if err != nil || len(raw) == 0 {
		return ""
	}
	langLit, err := json.Marshal(norm)
	if err != nil {
		return ""
	}
	return "(function(){var HUD_I18N={},HUD_PLURALS={};" + string(raw) +
		"\nvar m=HUD_I18N[" + string(langLit) + "],p=HUD_PLURALS[" + string(langLit) + "]||null;" +
		"if(!m)return;" +
		"window.__studioHudLocaleBundles=window.__studioHudLocaleBundles||{};" +
		"window.__studioHudLocaleBundles[" + string(langLit) + "]={messages:m,plurals:p};" +
		"if(typeof window.__studioRegisterHudLocale==='function')window.__studioRegisterHudLocale(" + string(langLit) + ",m,p);" +
		"})();"
}

// ComposerHUDJSForLanguage 按目标语言拼装完整 HUD 注入脚本（仅附加当前目标语种词典，避免一次注入全部 10 语词典）。
func ComposerHUDJSForLanguage(lang string) string {
	norm := model.NormalizeStudioLanguage(lang)
	if strings.TrimSpace(norm) == "" {
		return ComposerHUDJS
	}
	lit, err := json.Marshal(norm)
	if err != nil {
		return ComposerHUDJS
	}
	prefix := "window.__studioHudLang=" + string(lit) + ";\n"
	if localeJS := ComposerHUDLocaleBootstrapJS(norm); localeJS != "" {
		prefix += localeJS + "\n"
	}
	return prefix + ComposerHUDJS
}
