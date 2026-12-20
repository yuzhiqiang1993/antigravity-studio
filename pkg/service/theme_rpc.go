package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/thememgr"
)

func (s *StudioService) themeManager() *thememgr.Service {
	svc := &thememgr.Service{
		Paths:        s.paths,
		Config:       s.configStore,
		UpdateConfig: s.updateConfig,
	}
	if s.eventBus != nil {
		svc.EmitThemesChanged = s.eventBus.EmitThemesUpdated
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
