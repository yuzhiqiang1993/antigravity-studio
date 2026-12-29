package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/thememgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (s *StudioService) themeManager() *thememgr.Service {
	if s != nil && s.themeSvc != nil {
		return s.themeSvc
	}
	return s.buildThemeService()
}

func (s *StudioService) buildThemeService() *thememgr.Service {
	svc := &thememgr.Service{
		Paths:        s.paths,
		Config:       s.configStore,
		UpdateConfig: s.updateConfig,
		OpContext:    s.lifecycle.OperationContext,
		HostAppStoragePath: func() string {
			if s.paths != nil && s.paths.RootDir() != store.DefaultAppDataDir() {
				return ""
			}
			p, err := statedb.ResolveAppStoragePath()
			if err != nil {
				return ""
			}
			return p
		},
	}
	if s.clientRegistry != nil {
		svc.HTTPTransport = s.clientRegistry.GlobalTransport()
	}
	svc.EmitThemesChanged = func() {
		if s.eventBus != nil {
			s.eventBus.EmitThemesUpdated()
		}
		s.hud.EnqueuePush(s.cdpManager, "")
	}
	return svc
}

// ListThemes 返回 Studio 本地主题库与 Antigravity 插件目录中发现的全部可插拔主题摘要。
func (s *StudioService) ListThemes() model.ThemeCatalogSnapshot {
	return s.themeManager().ListThemes()
}

// GetActiveTheme 按需加载当前激活外部主题的完整变体与壁纸资产（内置色板返回 Found=false）。
func (s *StudioService) GetActiveTheme(resolvedMode string) model.ActiveThemePayload {
	return s.themeManager().GetActiveTheme(resolvedMode)
}

// ValidateThemePath 校验指定目录或 .agtheme 压缩包是否符合主题安全规范。
func (s *StudioService) ValidateThemePath(sourcePath string) model.ThemeValidationReport {
	return s.themeManager().ValidatePath(sourcePath)
}

// InstallThemeFromPath 安装本地主题目录或 .agtheme 压缩包到 Studio 主题目录。
func (s *StudioService) InstallThemeFromPath(sourcePath string) (model.ThemePackActionResult, error) {
	return s.themeManager().InstallFromPath(sourcePath)
}

// PackThemeDirectory 将本地主题目录打包为单文件 .agtheme 归档。
func (s *StudioService) PackThemeDirectory(sourceDir, outputPath string) (model.ThemePackActionResult, error) {
	return s.themeManager().PackDirectory(sourceDir, outputPath)
}

// UninstallThemePack 卸载 Studio 本地已安装的主题包（不影响 Antigravity 插件目录）。
func (s *StudioService) UninstallThemePack(packID string) error {
	return s.themeManager().UninstallPack(packID)
}

// ExportThemeToAntigravity 将 Studio 主题包复制导出到 Antigravity 插件目录供 App 启用。
func (s *StudioService) ExportThemeToAntigravity(source, packID string) (model.ThemeExportToAppResult, error) {
	return s.themeManager().ExportToAntigravity(source, packID)
}

// ApplyTheme 原子更新主题模式、内置色板、外部主题包及壁纸偏好。
func (s *StudioService) ApplyTheme(req model.ApplyThemeRequest) (model.AppConfig, error) {
	return s.themeManager().ApplyTheme(req)
}

// PickThemeArchiveFile 弹出系统文件选择器，选取本地 .agtheme 或 .zip 主题压缩包。
func (s *StudioService) PickThemeArchiveFile(title string) (string, error) {
	return s.desktop().PickThemeArchiveFile(title)
}

// PickThemeDirectory 弹出系统目录选择器，选取本地主题文件夹。
func (s *StudioService) PickThemeDirectory(title string) (string, error) {
	return s.desktop().PickThemeDirectory(title)
}

// ExportThemeArchive 弹出保存对话框并将指定主题包导出为单文件 .agtheme。
func (s *StudioService) ExportThemeArchive(source, packID, title string) (model.ThemePackActionResult, error) {
	return s.desktop().ExportThemeArchive(source, packID, title)
}

// GetEditableThemePack 读取指定主题包的完整可编辑变体与预览壁纸映射，供主题工坊调校。
func (s *StudioService) GetEditableThemePack(source, packID string) (model.EditableThemePack, error) {
	return s.themeManager().GetEditablePack(source, packID)
}

// ListPresetWallpapers 兼容旧版主题工坊，始终返回空列表。
func (s *StudioService) ListPresetWallpapers() []model.PresetWallpaperOption {
	return s.themeManager().ListPresetWallpapers()
}

// PickThemeWallpaperFile 弹出图片选择器并对选中壁纸做安全校验，返回预览 DataURL。
func (s *StudioService) PickThemeWallpaperFile(title string) (model.PickedThemeWallpaper, error) {
	return s.desktop().PickThemeWallpaperFile(title)
}

// SaveThemePackDraft 将主题工坊草稿经完整校验后原子保存为 Studio 本地主题包。
func (s *StudioService) SaveThemePackDraft(req model.SaveThemePackDraftRequest) (model.ThemePackActionResult, error) {
	return s.themeManager().SaveDraftPack(req)
}

// InstallHostThemeFromPath 将 .agtheme 压缩包或 /theme 目录直接安装至 Antigravity 插件目录。
func (s *StudioService) InstallHostThemeFromPath(sourcePath string) (model.ThemePackActionResult, error) {
	return s.themeManager().InstallHostThemeFromPath(sourcePath)
}

// UninstallHostThemePlugin 安全卸载 Antigravity 插件目录中的纯主题插件（拒删含 skills/MCP/hooks 的功能插件）。
func (s *StudioService) UninstallHostThemePlugin(packID string) error {
	return s.themeManager().UninstallHostThemePlugin(packID)
}

// ListCommunityThemes 按需拉取公开社区主题仓库（antigravity-themes）清单并标注本机安装态。
func (s *StudioService) ListCommunityThemes(force bool) model.CommunityThemeCatalog {
	return s.themeManager().ListCommunityThemes(force)
}

func MergeCommunityReactions(catalog model.CommunityThemeCatalog, updates []model.CommunityThemeItem) model.CommunityThemeCatalog {
	return thememgr.MergeCommunityReactions(catalog, updates)
}

// CommunityThemeCover 只返回经壁纸校验的展示资源，不作为安装或编辑来源。
func (s *StudioService) CommunityThemeCover(ctx context.Context, id, digest string) (string, error) {
	return s.themeManager().CommunityThemeCover(ctx, id, digest)
}

// CommunityAuthorAvatar 返回经校验与缓存的 GitHub 创作者头像 DataURL，仅接受合法用户名。
func (s *StudioService) CommunityAuthorAvatar(ctx context.Context, github string) (string, error) {
	return s.themeManager().CommunityAuthorAvatar(ctx, github)
}

// SetCommunityThemeReaction 设置当前安装实例对社区主题的点赞或收藏，返回该主题最新统计。
func (s *StudioService) SetCommunityThemeReaction(uid, kind string, active bool) (model.ThemeReactionCounts, error) {
	return s.themeManager().SetCommunityThemeReaction(uid, kind, active)
}

// InstallCommunityTheme 从社区仓库下载并校验 .agtheme 后安装至 Antigravity 插件目录。
func (s *StudioService) InstallCommunityTheme(themeID string) (model.ThemePackActionResult, error) {
	return s.themeManager().InstallCommunityTheme(themeID)
}

// PreviewCommunityTheme 下载社区主题并在隔离目录加载完整预览结构，供主题工坊试看或二创。
func (s *StudioService) PreviewCommunityTheme(themeID string) (model.EditableThemePack, error) {
	return s.themeManager().PreviewCommunityTheme(themeID)
}

// ActivateHostTheme 将指定主题包直接设为 Antigravity 宿主当前生效主题（未安装时先自动导出至插件目录；preferredMode 可选 "" | "light" | "dark"）。
func (s *StudioService) ActivateHostTheme(source, packID, preferredMode string) (model.ThemeActivateHostResult, error) {
	return s.themeManager().ActivateHostTheme(source, packID, preferredMode)
}
