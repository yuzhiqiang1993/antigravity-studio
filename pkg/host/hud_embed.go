package host

import (
	"embed"
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ComposerHUDJS 保存编译期嵌入的 Composer HUD 核心注入脚本源码（仅内嵌 en-US 基线词典，不含可选扩展模块），供 pkg/host/cdp 使用。
//
//go:embed composer_hud.js
var ComposerHUDJS string

//go:embed composer_hud_octopus.chunk.js
var composerHUDOctopusChunk string

//go:embed composer_hud_prediction.chunk.js
var composerHUDPredictionChunk string

//go:embed composer_hud_file_actions.chunk.js
var composerHUDFileActionsChunk string

//go:embed hud/hud_messages_*.js
var hudMessagesFS embed.FS

const (
	hudModuleMarkerOctopus     = "  /*__STUDIO_HUD_MODULE:octopus__*/"
	hudModuleMarkerPrediction  = "  /*__STUDIO_HUD_MODULE:prediction__*/"
	hudModuleMarkerFileActions = "  /*__STUDIO_HUD_MODULE:file_actions__*/"
)

// ComposerHUDFeatures 控制注入宿主页面的可选 HUD 扩展模块集合。
type ComposerHUDFeatures struct {
	Octopus     bool
	Prediction  bool
	FileActions bool
}

// AllComposerHUDFeatures 返回包含全部可选 HUD 模块的完整开关集合。
func AllComposerHUDFeatures() ComposerHUDFeatures {
	return ComposerHUDFeatures{
		Octopus:     true,
		Prediction:  true,
		FileActions: true,
	}
}

// ComposerHUDFeaturesFromConfig 根据当前配置计算应按需拼装的 HUD 可选模块集合。
func ComposerHUDFeaturesFromConfig(cfg *model.AppConfig) ComposerHUDFeatures {
	if cfg == nil {
		return AllComposerHUDFeatures()
	}
	return ComposerHUDFeatures{
		Octopus:     !cfg.ComposerHUD.HideOctopus && cfg.ThemeProfile.IsDiscoverAppPluginsEnabled(),
		Prediction:  !cfg.ComposerHUD.DisablePromptPrediction,
		FileActions: !cfg.ComposerHUD.HideFileActions,
	}
}

// ComposerHUDFeaturesForHost 按目标宿主能力裁剪可选模块（精灵与下一句预测仅 Antigravity App 支持）。
func ComposerHUDFeaturesForHost(hostType model.HostType, base ComposerHUDFeatures) ComposerHUDFeatures {
	if hostType != model.HostTypeApp {
		base.Octopus = false
		base.Prediction = false
	}
	return base
}

// MissingAny 判断 want 中是否包含当前已注入特性集合尚未加载的新模块。
func (have ComposerHUDFeatures) MissingAny(want ComposerHUDFeatures) bool {
	return (want.Octopus && !have.Octopus) ||
		(want.Prediction && !have.Prediction) ||
		(want.FileActions && !have.FileActions)
}

// ComposerHUDJSForFeatures 按功能开关将所需的可选模块拼入核心脚本，未启用模块零字节注入。
func ComposerHUDJSForFeatures(features ComposerHUDFeatures) string {
	octo := ""
	if features.Octopus {
		octo = strings.TrimRight(composerHUDOctopusChunk, "\n")
	}
	pred := ""
	if features.Prediction {
		pred = strings.TrimRight(composerHUDPredictionChunk, "\n")
	}
	fileAct := ""
	if features.FileActions {
		fileAct = strings.TrimRight(composerHUDFileActionsChunk, "\n")
	}
	replacer := strings.NewReplacer(
		hudModuleMarkerOctopus, octo,
		hudModuleMarkerPrediction, pred,
		hudModuleMarkerFileActions, fileAct,
	)
	return replacer.Replace(ComposerHUDJS)
}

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

// ComposerHUDJSForTarget 按目标语言与已启用的可选功能模块拼装精简 HUD 注入脚本。
func ComposerHUDJSForTarget(lang string, features ComposerHUDFeatures) string {
	body := ComposerHUDJSForFeatures(features)
	norm := model.NormalizeStudioLanguage(lang)
	if strings.TrimSpace(norm) == "" {
		return body
	}
	lit, err := json.Marshal(norm)
	if err != nil {
		return body
	}
	prefix := "window.__studioHudLang=" + string(lit) + ";\n"
	if localeJS := ComposerHUDLocaleBootstrapJS(norm); localeJS != "" {
		prefix += localeJS + "\n"
	}
	return prefix + body
}

// ComposerHUDJSForLanguage 按目标语言拼装完整 HUD 注入脚本（仅附加当前目标语种词典，含全部可选模块）。
func ComposerHUDJSForLanguage(lang string) string {
	return ComposerHUDJSForTarget(lang, AllComposerHUDFeatures())
}
