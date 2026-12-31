package model

import (
	"encoding/json"
	"strings"
)

const (
	ThemeSourceBuiltin           = "builtin"
	ThemeSourcePreset            = "preset" // 仅兼容旧版主题配置
	ThemeSourcePack              = "pack"
	ThemeSourceAntigravityPlugin = "antigravity_plugin"
	ThemeSourceCommunity         = "community"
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
	case ThemeSourcePreset:
		cfg.Source = ThemeSourcePreset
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

// ThemeLocaleEntry 描述主题包在某一 BCP 47 语言标签下的本地化展示文案、变体标签与可选壁纸覆写。
// DisplayName / Description 用于 Studio 内各列表与详情展示；
// Labels 支持按变体 mode（"light" / "dark"）、变体 id 或 "*" 默认键为 Antigravity 宿主写入单语 preset label；
// Wallpapers 支持按变体 mode / id / "*" 覆写特定槽位（home / chat / chatColumn）的相对壁纸路径。
type ThemeLocaleEntry struct {
	DisplayName string                       `json:"displayName,omitempty"`
	Description string                       `json:"description,omitempty"`
	Labels      map[string]string            `json:"labels,omitempty"`
	Wallpapers  map[string]map[string]string `json:"wallpapers,omitempty"`
}

// ThemePackManifest 对应规范化后的 plugin.json 元信息。
type ThemePackManifest struct {
	Name        string                      `json:"name"`
	UID         string                      `json:"uid,omitempty"`
	Slug        string                      `json:"slug,omitempty"`
	DisplayName string                      `json:"display_name"`
	Description string                      `json:"description,omitempty"`
	Version     string                      `json:"version,omitempty"`
	AuthorName  string                      `json:"author_name,omitempty"`
	AuthorURL   string                      `json:"author_url,omitempty"`
	Homepage    string                      `json:"homepage,omitempty"`
	Repository  string                      `json:"repository,omitempty"`
	Logo        string                      `json:"logo,omitempty"`
	Tags        []string                    `json:"tags,omitempty"`
	I18n        map[string]ThemeLocaleEntry `json:"i18n,omitempty"`
	ComposerPet *ThemeComposerPet           `json:"composerPet,omitempty"`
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
// OpacityDefault / OpacityStrong 为可选对比度适配声明：Studio 随宿主「默认 / 增强」对比度自动同步 Opacity。
type ThemeWallpaperSpec struct {
	Src            string  `json:"src,omitempty"`
	Rendering      string  `json:"rendering,omitempty"`      // "auto" | "pixelated"
	Opacity        float64 `json:"opacity,omitempty"`        // (0, 1]
	OpacityDefault float64 `json:"opacityDefault,omitempty"` // (0, 1]
	OpacityStrong  float64 `json:"opacityStrong,omitempty"`  // (0, 1]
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

// ThemePackSummary 主题包轻量索引项（仅对 <= 64 KiB SVG 或 <= 260 KiB 轻量位图内联封面，杜绝大图进入列表）。
type ThemePackSummary struct {
	Source           string                      `json:"source"`
	PackID           string                      `json:"pack_id"`
	UID              string                      `json:"uid,omitempty"`
	Slug             string                      `json:"slug,omitempty"`
	Name             string                      `json:"name"`
	DisplayName      string                      `json:"display_name"`
	Description      string                      `json:"description,omitempty"`
	Version          string                      `json:"version,omitempty"`
	AuthorName       string                      `json:"author_name,omitempty"`
	AuthorURL        string                      `json:"author_url,omitempty"`
	Homepage         string                      `json:"homepage,omitempty"`
	Repository       string                      `json:"repository,omitempty"`
	Tags             []string                    `json:"tags,omitempty"`
	Directory        string                      `json:"directory"`
	HasDark          bool                        `json:"has_dark"`
	HasLight         bool                        `json:"has_light"`
	HasWallpaper     bool                        `json:"has_wallpaper"`
	InstalledInApp   bool                        `json:"installed_in_app"`
	InstalledVersion string                      `json:"installed_version,omitempty"`
	HasUpdate        bool                        `json:"has_update,omitempty"`
	ActiveInHost     bool                        `json:"active_in_host,omitempty"`
	ActiveHostMode   string                      `json:"active_host_mode,omitempty"`
	CanUninstall     bool                        `json:"can_uninstall"`
	CoverDataURL     string                      `json:"cover_data_url,omitempty"`
	CoverRendering   string                      `json:"cover_rendering,omitempty"`
	CoverBackground  string                      `json:"cover_background,omitempty"`
	I18n             map[string]ThemeLocaleEntry `json:"i18n,omitempty"`
	SearchAliases    []string                    `json:"search_aliases,omitempty"`
	Themes           []ThemeVariantSummary       `json:"themes"`
}

// ThemeCatalogSnapshot 汇总本地与 Antigravity 插件中发现的全部可插拔主题包。
type ThemeCatalogSnapshot struct {
	Packs                 []ThemePackSummary `json:"packs"`
	StudioThemesDir       string             `json:"studio_themes_dir"`
	AppPluginsDir         string             `json:"app_plugins_dir"`
	DiscoverAppPlugins    bool               `json:"discover_app_plugins"`
	HostThemeMode         string             `json:"host_theme_mode,omitempty"`
	HostActiveLightPreset string             `json:"host_active_light_preset,omitempty"`
	HostActiveDarkPreset  string             `json:"host_active_dark_preset,omitempty"`
	Warnings              []string           `json:"warnings,omitempty"`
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

// ThemeActivateHostResult 将主题插件直接设为 Antigravity 宿主当前生效主题的执行结果。
type ThemeActivateHostResult struct {
	PackID            string `json:"pack_id"`
	DisplayName       string `json:"display_name,omitempty"`
	AppliedLightLabel string `json:"applied_light_label,omitempty"`
	AppliedDarkLabel  string `json:"applied_dark_label,omitempty"`
	AppliedThemeMode  string `json:"applied_theme_mode,omitempty"`
	ConfigPath        string `json:"config_path,omitempty"`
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

// ThemeWallpapersSpec 完整对应 /theme 规范的四个壁纸槽位，供主题工坊无损编辑与双端预览。
type ThemeWallpapersSpec struct {
	Background *ThemeWallpaperSpec `json:"background,omitempty"`
	Home       *ThemeWallpaperSpec `json:"home,omitempty"`
	Chat       *ThemeWallpaperSpec `json:"chat,omitempty"`
	ChatColumn *ThemeWallpaperSpec `json:"chatColumn,omitempty"`
}

// EditableThemeVariant 供主题预览工坊加载与保存的完整单变体结构。
type EditableThemeVariant struct {
	FileName   string              `json:"file_name"`
	ID         string              `json:"id"`
	Label      string              `json:"label"`
	Mode       string              `json:"mode"`
	Seeds      ThemeSeeds          `json:"seeds"`
	Syntax     ThemeSyntax         `json:"syntax"`
	Wallpapers ThemeWallpapersSpec `json:"wallpapers"`
	Studio     *ThemeStudioOptions `json:"studio,omitempty"`
}

// EditableThemePack 供主题工坊读取的完整包信息（含按需解码后的预览壁纸 DataURL 映射）。
type EditableThemePack struct {
	Source        string                 `json:"source"`
	PackID        string                 `json:"pack_id"`
	Directory     string                 `json:"directory,omitempty"`
	ReadOnly      bool                   `json:"read_only"`
	Manifest      ThemePackManifest      `json:"manifest"`
	Variants      []EditableThemeVariant `json:"variants"`
	WallpaperURLs map[string]string      `json:"wallpaper_urls,omitempty"`
	PetSpriteURLs map[string]string      `json:"pet_sprite_urls,omitempty"` // 广场预览目录释放后仍可用的精灵图
	Warnings      []string               `json:"warnings,omitempty"`
}

// PickedThemeWallpaper 表示经后端安全校验通过的本地壁纸预览结果。
type PickedThemeWallpaper struct {
	FilePath  string `json:"file_path"`
	FileName  string `json:"file_name"`
	MimeType  string `json:"mime_type"`
	DataURL   string `json:"data_url"`
	SizeBytes int64  `json:"size_bytes"`
}

// PresetWallpaperOption 保留旧版主题工坊的壁纸数据契约。
type PresetWallpaperOption struct {
	Key       string `json:"key"`       // "<presetPackID>/<relPath>"
	PackID    string `json:"pack_id"`   // 来源精选包 ID
	PackName  string `json:"pack_name"` // 展示名称
	RelPath   string `json:"rel_path"`  // 包内相对路径
	Label     string `json:"label"`     // 变体或画幅名
	Mode      string `json:"mode"`      // "dark" | "light"
	Rendering string `json:"rendering"` // "auto" | "pixelated"
	DataURL   string `json:"data_url"`  // 安全解码后的 SVG DataURL
}

// SaveThemePackDraftRequest 用于从宿主主题工坊原子保存至 Antigravity 插件目录或本地主题库。
type SaveThemePackDraftRequest struct {
	PackID              string                 `json:"pack_id"`
	Target              string                 `json:"target,omitempty"` // "antigravity_plugin" | "pack"
	SourcePackID        string                 `json:"source_pack_id,omitempty"`
	SourceType          string                 `json:"source_type,omitempty"`
	Manifest            ThemePackManifest      `json:"manifest"`
	Variants            []EditableThemeVariant `json:"variants"`
	LocalWallpaperFiles map[string]string      `json:"local_wallpaper_files,omitempty"` // relSrc -> absFilePath
	PresetWallpapers    map[string]string      `json:"preset_wallpapers,omitempty"`     // relSrc -> "presetPackID/relPath"
	InlineWallpapers    map[string]string      `json:"inline_wallpapers,omitempty"`     // relSrc -> data:image/...;base64,...
	Apply               bool                   `json:"apply"`
	ActiveLabel         string                 `json:"active_label,omitempty"`
	ActiveThemeID       string                 `json:"active_theme_id,omitempty"`
}

// ValidGitHubHandle 校验社区作者标识。去除 @ 和解析链接由各入口处理。
func ValidGitHubHandle(raw string) bool {
	if len(raw) == 0 || len(raw) > 39 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || (c == '-' && i > 0 && i < len(raw)-1)
		if !ok {
			return false
		}
	}
	return true
}

// CommunityThemeContributor 描述公开社区主题仓库的创作者排行榜条目。
type CommunityThemeContributor struct {
	Rank          int      `json:"rank"`
	CommunityRank int      `json:"community_rank,omitempty"`
	IsOfficial    bool     `json:"is_official,omitempty"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	GitHub        string   `json:"github,omitempty"`
	URL           string   `json:"url,omitempty"`
	AvatarURL     string   `json:"avatar_url,omitempty"`
	ThemeCount    int      `json:"theme_count"`
	Downloads     int64    `json:"downloads,omitempty"`
	Likes         int64    `json:"likes,omitempty"`
	Favorites     int64    `json:"favorites,omitempty"`
	Score         int64    `json:"score"`
	Themes        []string `json:"themes"`
}

// ThemeReactionCounts 是单个社区主题的匿名互动总数，取消操作也会推进版本号。
type ThemeReactionCounts struct {
	Likes     int64 `json:"likes"`
	Favorites int64 `json:"favorites"`
	Revision  int64 `json:"revision"`
}

// CommunityThemeItem 描述公开社区主题仓库（antigravity-themes）中的单个主题条目。
type CommunityThemeItem struct {
	ID                   string                      `json:"id"`
	UID                  string                      `json:"uid,omitempty"`
	Slug                 string                      `json:"slug,omitempty"`
	LegacyID             string                      `json:"legacy_id,omitempty"`
	AuthorKey            string                      `json:"author_key,omitempty"`
	Name                 string                      `json:"name"`
	DisplayName          string                      `json:"display_name"`
	Description          string                      `json:"description,omitempty"`
	Version              string                      `json:"version,omitempty"`
	AuthorName           string                      `json:"author_name,omitempty"`
	AuthorURL            string                      `json:"author_url,omitempty"`
	AuthorGitHub         string                      `json:"author_github,omitempty"`
	AuthorAvatar         string                      `json:"author_avatar,omitempty"`
	AuthorRank           int                         `json:"author_rank,omitempty"`
	IsOfficial           bool                        `json:"is_official,omitempty"`
	Homepage             string                      `json:"homepage,omitempty"`
	Repository           string                      `json:"repository,omitempty"`
	Tags                 []string                    `json:"tags,omitempty"`
	HasLight             bool                        `json:"has_light"`
	HasDark              bool                        `json:"has_dark"`
	HasWallpaper         bool                        `json:"has_wallpaper"`
	HasAnimatedWallpaper bool                        `json:"has_animated_wallpaper,omitempty"`
	HasComposerPet       bool                        `json:"has_composer_pet,omitempty"`
	InstalledInApp       bool                        `json:"installed_in_app"`
	InstalledPackID      string                      `json:"installed_pack_id,omitempty"`
	InstalledVersion     string                      `json:"installed_version,omitempty"`
	HasUpdate            bool                        `json:"has_update,omitempty"`
	ActiveInHost         bool                        `json:"active_in_host,omitempty"`
	ActiveHostMode       string                      `json:"active_host_mode,omitempty"`
	CoverURL             string                      `json:"cover_url,omitempty"`
	CoverFallback        string                      `json:"cover_fallback_url,omitempty"`
	CoverRendering       string                      `json:"cover_rendering,omitempty"`
	CoverBackground      string                      `json:"cover_background,omitempty"`
	ArchiveURL           string                      `json:"archive_url,omitempty"`
	ArchiveFallback      string                      `json:"archive_fallback_url,omitempty"`
	SHA256               string                      `json:"sha256,omitempty"`
	SizeBytes            int64                       `json:"size_bytes,omitempty"`
	Downloads            int64                       `json:"downloads,omitempty"`
	RecentDownloads      int64                       `json:"recent_downloads,omitempty"`
	PublishedAt          string                      `json:"published_at,omitempty"`
	UpdatedAt            string                      `json:"updated_at,omitempty"`
	Reactions            *ThemeReactionCounts        `json:"reactions,omitempty"`
	I18n                 map[string]ThemeLocaleEntry `json:"i18n,omitempty"`
	SearchAliases        []string                    `json:"search_aliases,omitempty"`
	Variants             []ThemeVariantSummary       `json:"variants"`
}

// CommunityThemeCatalog 汇总远程社区主题广场的拉取结果、仓库元数据与创作者榜。
type CommunityThemeCatalog struct {
	Repository       string                      `json:"repository"`
	SubmitURL        string                      `json:"submit_url"`
	SourceBase       string                      `json:"source_base,omitempty"`
	GeneratedAt      string                      `json:"generated_at,omitempty"`
	FetchedAt        string                      `json:"fetched_at,omitempty"`
	FromCache        bool                        `json:"from_cache,omitempty"`
	Error            string                      `json:"error,omitempty"`
	AvailableLocales []string                    `json:"available_locales,omitempty"`
	LiveDownloads    map[string]int64            `json:"live_downloads,omitempty"`
	MarksLocalOnly   bool                        `json:"-"`
	Contributors     []CommunityThemeContributor `json:"contributors,omitempty"`
	Themes           []CommunityThemeItem        `json:"themes"`
}
