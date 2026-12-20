package model

import (
	"encoding/json"
	"strings"
)

const (
	ThemeSourceBuiltin           = "builtin"
	ThemeSourcePack              = "pack"
	ThemeSourceAntigravityPlugin = "antigravity_plugin"
)

// ThemeProfileConfig 记录用户当前选中的外部主题包与壁纸覆写偏好。
// 留空或 Source == "builtin" 时回退使用 AppConfig.ThemePalette 内置四套色板。
type ThemeProfileConfig struct {
	Source             string   `json:"source,omitempty"`
	PackID             string   `json:"pack_id,omitempty"`
	ThemeLabel         string   `json:"theme_label,omitempty"`
	ThemeID            string   `json:"theme_id,omitempty"`
	WallpaperEnabled   *bool    `json:"wallpaper_enabled,omitempty"`
	WallpaperOpacity   *float64 `json:"wallpaper_opacity,omitempty"`
	DiscoverAppPlugins *bool    `json:"discover_app_plugins,omitempty"`
}

// IsDiscoverAppPluginsEnabled 返回是否启用 Antigravity 插件目录只读发现（nil 默认开启）。
func (c ThemeProfileConfig) IsDiscoverAppPluginsEnabled() bool {
	return c.DiscoverAppPlugins == nil || *c.DiscoverAppPlugins
}

// IsWallpaperEnabled 返回是否允许渲染主题自带壁纸（nil 默认开启）。
func (c ThemeProfileConfig) IsWallpaperEnabled() bool {
	return c.WallpaperEnabled == nil || *c.WallpaperEnabled
}

// NormalizeThemeProfileConfig 归一主题来源与壁纸透明度边界。
func NormalizeThemeProfileConfig(cfg ThemeProfileConfig) ThemeProfileConfig {
	switch strings.ToLower(strings.TrimSpace(cfg.Source)) {
	case ThemeSourcePack:
		cfg.Source = ThemeSourcePack
	case ThemeSourceAntigravityPlugin:
		cfg.Source = ThemeSourceAntigravityPlugin
	default:
		cfg.Source = ThemeSourceBuiltin
		cfg.PackID = ""
		cfg.ThemeLabel = ""
		cfg.ThemeID = ""
	}
	cfg.PackID = strings.TrimSpace(cfg.PackID)
	cfg.ThemeLabel = strings.TrimSpace(cfg.ThemeLabel)
	cfg.ThemeID = strings.TrimSpace(cfg.ThemeID)
	if cfg.Source != ThemeSourceBuiltin && cfg.PackID == "" {
		cfg.Source = ThemeSourceBuiltin
		cfg.ThemeLabel = ""
		cfg.ThemeID = ""
	}
	if cfg.WallpaperOpacity != nil {
		op := *cfg.WallpaperOpacity
		if op <= 0 {
			op = 0.05
		} else if op > 1 {
			op = 1
		}
		cfg.WallpaperOpacity = &op
	}
	return cfg
}

// ThemeAuthorField 兼容 /theme plugin.json 中 author 既可为字符串也可为 {name, url} 对象。
type ThemeAuthorField struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
}

// UnmarshalJSON 解析字符串或对象形态的 author 字段。
func (a *ThemeAuthorField) UnmarshalJSON(data []byte) error {
	var plain string
	if err := json.Unmarshal(data, &plain); err == nil {
		a.Name = strings.TrimSpace(plain)
		a.URL = ""
		return nil
	}
	type alias struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	var obj alias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	a.Name = strings.TrimSpace(obj.Name)
	a.URL = strings.TrimSpace(obj.URL)
	return nil
}

// ThemeRepositoryField 兼容 /theme plugin.json 中 repository 既可为字符串也可为 {type, url} 对象。
type ThemeRepositoryField struct {
	URL string `json:"url,omitempty"`
}

// UnmarshalJSON 解析字符串或对象形态的 repository 字段。
func (r *ThemeRepositoryField) UnmarshalJSON(data []byte) error {
	var plain string
	if err := json.Unmarshal(data, &plain); err == nil {
		r.URL = strings.TrimSpace(plain)
		return nil
	}
	type alias struct {
		URL string `json:"url"`
	}
	var obj alias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	r.URL = strings.TrimSpace(obj.URL)
	return nil
}

// ThemePackManifest 对应规范化后的 plugin.json 元信息。
type ThemePackManifest struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"display_name"`
	Description string   `json:"description,omitempty"`
	Version     string   `json:"version,omitempty"`
	AuthorName  string   `json:"author_name,omitempty"`
	AuthorURL   string   `json:"author_url,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Repository  string   `json:"repository,omitempty"`
	Logo        string   `json:"logo,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// ThemeSeeds 对应 /theme 规范的 Core 与 Extra 色彩种子。
type ThemeSeeds struct {
	Background        string `json:"background,omitempty"`
	Foreground        string `json:"foreground,omitempty"`
	Primary           string `json:"primary,omitempty"`
	PrimaryForeground string `json:"primaryForeground,omitempty"`
	CodeForeground    string `json:"codeForeground,omitempty"`
	Sidebar           string `json:"sidebar,omitempty"`
	Card              string `json:"card,omitempty"`
	HomeGlow          string `json:"homeGlow,omitempty"`
	Border            string `json:"border,omitempty"`
	CardBorder        string `json:"cardBorder,omitempty"`
	Link              string `json:"link,omitempty"`
	Success           string `json:"success,omitempty"`
	Warning           string `json:"warning,omitempty"`
	Error             string `json:"error,omitempty"`
	SidebarStrong     string `json:"sidebarStrong,omitempty"`
	CardStrong        string `json:"cardStrong,omitempty"`
	BorderStrong      string `json:"borderStrong,omitempty"`
	CardBorderStrong  string `json:"cardBorderStrong,omitempty"`
}

// ThemeSyntax 对应 /theme 规范的可选代码语法高亮覆写。
type ThemeSyntax struct {
	Comment     string `json:"comment,omitempty"`
	Punctuation string `json:"punctuation,omitempty"`
	Property    string `json:"property,omitempty"`
	Deleted     string `json:"deleted,omitempty"`
	Inserted    string `json:"inserted,omitempty"`
	Tag         string `json:"tag,omitempty"`
	Constant    string `json:"constant,omitempty"`
	Number      string `json:"number,omitempty"`
	String      string `json:"string,omitempty"`
	AttrName    string `json:"attrName,omitempty"`
	Builtin     string `json:"builtin,omitempty"`
	Operator    string `json:"operator,omitempty"`
	Variable    string `json:"variable,omitempty"`
	AttrValue   string `json:"attrValue,omitempty"`
	Keyword     string `json:"keyword,omitempty"`
	Function    string `json:"function,omitempty"`
	ClassName   string `json:"className,omitempty"`
	Regex       string `json:"regex,omitempty"`
}

// ThemeWallpaperSpec 描述单张壁纸的相对路径、渲染算法与不透明度。
type ThemeWallpaperSpec struct {
	Src       string  `json:"src,omitempty"`
	Rendering string  `json:"rendering,omitempty"` // "auto" | "pixelated"
	Opacity   float64 `json:"opacity,omitempty"`   // (0, 1]
}

// ThemeStudioOptions 为 Studio 专属的可选视觉微调块（Antigravity App 按规范静默忽略未知字段）。
type ThemeStudioOptions struct {
	AmbientGlow   *bool    `json:"ambientGlow,omitempty"`
	SurfaceBlur   string   `json:"surfaceBlur,omitempty"`   // "none" | "subtle" | "frosted"
	CardOpacity   *float64 `json:"cardOpacity,omitempty"`   // [0.65, 1.0]
	WallpaperSlot string   `json:"wallpaperSlot,omitempty"` // "background" | "home" | "none"
}

// ThemePreviewPalette 仅包含用于主题卡片迷你窗口骨架预览的核心 5 色，不携带壁纸数据。
type ThemePreviewPalette struct {
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Sidebar    string `json:"sidebar"`
	Primary    string `json:"primary"`
	Foreground string `json:"foreground"`
}

// ThemeVariantSummary 轻量主题变体摘要，供主题列表展示与预览使用。
type ThemeVariantSummary struct {
	ID           string              `json:"id"`
	Label        string              `json:"label"`
	Mode         string              `json:"mode"` // "dark" | "light"
	HasWallpaper bool                `json:"has_wallpaper"`
	Preview      ThemePreviewPalette `json:"preview"`
}

// ThemeVariant 完整单变体主题定义（含全部种子、语法与壁纸元信息，不含壁纸二进制数据）。
type ThemeVariant struct {
	ID                 string              `json:"id"`
	Label              string              `json:"label"`
	Mode               string              `json:"mode"`
	Seeds              ThemeSeeds          `json:"seeds"`
	Syntax             ThemeSyntax         `json:"syntax"`
	HasWallpaper       bool                `json:"has_wallpaper"`
	WallpaperSlot      string              `json:"wallpaper_slot,omitempty"`
	WallpaperRendering string              `json:"wallpaper_rendering,omitempty"`
	WallpaperOpacity   float64             `json:"wallpaper_opacity,omitempty"`
	Studio             *ThemeStudioOptions `json:"studio,omitempty"`
}

// ThemePackSummary 主题包轻量索引项（列表 RPC 仅返回该结构，严禁携带壁纸二进制内容）。
type ThemePackSummary struct {
	Source       string                `json:"source"`
	PackID       string                `json:"pack_id"`
	Name         string                `json:"name"`
	DisplayName  string                `json:"display_name"`
	Description  string                `json:"description,omitempty"`
	Version      string                `json:"version,omitempty"`
	AuthorName   string                `json:"author_name,omitempty"`
	AuthorURL    string                `json:"author_url,omitempty"`
	Homepage     string                `json:"homepage,omitempty"`
	Repository   string                `json:"repository,omitempty"`
	Tags         []string              `json:"tags,omitempty"`
	Directory    string                `json:"directory"`
	HasDark      bool                  `json:"has_dark"`
	HasLight     bool                  `json:"has_light"`
	HasWallpaper bool                  `json:"has_wallpaper"`
	Themes       []ThemeVariantSummary `json:"themes"`
}

// ThemeCatalogSnapshot 汇总本地与 Antigravity 插件中发现的全部可插拔主题包。
type ThemeCatalogSnapshot struct {
	Packs              []ThemePackSummary `json:"packs"`
	StudioThemesDir    string             `json:"studio_themes_dir"`
	AppPluginsDir      string             `json:"app_plugins_dir"`
	DiscoverAppPlugins bool               `json:"discover_app_plugins"`
	Warnings           []string           `json:"warnings,omitempty"`
}

// ActiveThemeWallpaper 当前激活变体按需加载的壁纸载荷（仅通过 <img src="data:..."> 安全渲染）。
type ActiveThemeWallpaper struct {
	DataURL   string  `json:"data_url"`
	MimeType  string  `json:"mime_type"`
	Rendering string  `json:"rendering"`
	Opacity   float64 `json:"opacity"`
	Slot      string  `json:"slot"`
}

// ActiveThemePayload 前端按需拉取的当前激活外部主题完整数据。
type ActiveThemePayload struct {
	Found          bool                  `json:"found"`
	Source         string                `json:"source,omitempty"`
	PackID         string                `json:"pack_id,omitempty"`
	DisplayName    string                `json:"display_name,omitempty"`
	Variant        ThemeVariant          `json:"variant"`
	Wallpaper      *ActiveThemeWallpaper `json:"wallpaper,omitempty"`
	FallbackReason string                `json:"fallback_reason,omitempty"`
}

// ThemeValidationReport 主题目录或 .agtheme 归档的静态校验报告。
type ThemeValidationReport struct {
	Valid      bool                  `json:"valid"`
	PackID     string                `json:"pack_id,omitempty"`
	Manifest   ThemePackManifest     `json:"manifest"`
	ThemeCount int                   `json:"theme_count"`
	Themes     []ThemeVariantSummary `json:"themes,omitempty"`
	Errors     []string              `json:"errors,omitempty"`
	Warnings   []string              `json:"warnings,omitempty"`
}

// ThemePackActionResult 主题安装、打包或复制操作的统一结果。
type ThemePackActionResult struct {
	PackID     string   `json:"pack_id"`
	Source     string   `json:"source,omitempty"`
	Directory  string   `json:"directory,omitempty"`
	OutputPath string   `json:"output_path,omitempty"`
	ThemeCount int      `json:"theme_count"`
	Warnings   []string `json:"warnings,omitempty"`
}

// ThemeExportToAppResult 导出主题包至 Antigravity 插件目录的执行结果。
type ThemeExportToAppResult struct {
	PackID      string `json:"pack_id"`
	TargetDir   string `json:"target_dir"`
	Overwritten bool   `json:"overwritten"`
}

// ApplyThemeRequest 用于 UI、CLI 与 MCP 统一应用主题或调整外观偏好。
type ApplyThemeRequest struct {
	ThemeMode          *string  `json:"theme_mode,omitempty"`
	ThemePalette       *string  `json:"theme_palette,omitempty"`
	Source             *string  `json:"source,omitempty"`
	PackID             *string  `json:"pack_id,omitempty"`
	ThemeLabel         *string  `json:"theme_label,omitempty"`
	ThemeID            *string  `json:"theme_id,omitempty"`
	WallpaperEnabled   *bool    `json:"wallpaper_enabled,omitempty"`
	WallpaperOpacity   *float64 `json:"wallpaper_opacity,omitempty"`
	DiscoverAppPlugins *bool    `json:"discover_app_plugins,omitempty"`
}
