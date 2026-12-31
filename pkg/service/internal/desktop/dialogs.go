package desktop

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const backupExtension = "agysync"

func backupFilters() []mygo.FileFilter {
	return []mygo.FileFilter{{Name: "Antigravity Encrypted Backup", Extensions: []string{backupExtension}}}
}

func (s *Service) pick(title, fallback string, filters []mygo.FileFilter) (string, error) {
	win := s.Window()
	if strings.TrimSpace(title) == "" {
		title = fallback
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: len(filters) == 0, Filters: filters})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

func (s *Service) PickSyncLocalDirectory(title string) (string, error) {
	return s.pick(title, "选择本地同步目录", nil)
}

func (s *Service) PickEncryptedBackupFile(title string) (string, error) {
	return s.pick(title, "选择加密备份文件 (.agysync)", backupFilters())
}

func (s *Service) PickWorkspaceImportDirectory(title string) (string, error) {
	return s.pick(title, "选择工作区目录", nil)
}

func (s *Service) PickCustomPricingFile(title string) (string, error) {
	return s.pick(title, "选择自定义费率 JSON 文件", []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}})
}

// PickAccountImportFiles 弹出原生多选文件框，挑选一个或多个包含 Refresh Token 的 JSON / TXT 凭据文件。
func (s *Service) PickAccountImportFiles(title string) ([]string, error) {
	win := s.Window()
	if strings.TrimSpace(title) == "" {
		title = "选择凭据文件 (.json / .txt)"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    win,
		Title:     title,
		Directory: false,
		Multiple:  true,
		Filters:   []mygo.FileFilter{{Name: "JSON / TXT", Extensions: []string{"json", "txt"}}},
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}

func (s *Service) PickWorkspaceImportFile(title string) (string, error) {
	return s.pick(title, "选择 .code-workspace 工作区文件", []mygo.FileFilter{{Name: "VS Code Workspace", Extensions: []string{"code-workspace"}}})
}

// PickBrowserExecutable 弹出文件选择框挑选本机浏览器可执行文件（Windows .exe / macOS .app / Linux 可执行程序）。
func (s *Service) PickBrowserExecutable(title string) (string, error) {
	win := s.Window()
	if strings.TrimSpace(title) == "" {
		title = "选择浏览器可执行文件"
	}
	var filters []mygo.FileFilter
	switch runtime.GOOS {
	case "windows":
		filters = []mygo.FileFilter{{Name: "Browser Executable", Extensions: []string{"exe"}}}
	case "darwin":
		filters = []mygo.FileFilter{{Name: "Applications", Extensions: []string{"app"}}}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: false, Filters: filters})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// PickBrowserProfilesDirectory 弹出目录选择框挑选浏览器 Profile 存储根目录或已有外部独立 Profile 目录。
func (s *Service) PickBrowserProfilesDirectory(title string) (string, error) {
	return s.pick(title, "选择浏览器 Profile 目录", nil)
}

// ExportEncryptedBackup 弹出保存对话框并导出单文件端到端加密备份 (.agysync)。
func (s *Service) ExportEncryptedBackup(req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	win := s.Window()
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "导出加密备份 (.agysync)"
	}
	defaultName := "antigravity-studio-backup-" + time.Now().Format(model.ExportTimestampLayout) + "." + backupExtension
	targetPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       title,
		DefaultPath: defaultName,
		Filters:     backupFilters(),
	})
	if err != nil || strings.TrimSpace(targetPath) == "" {
		return model.EncryptedBackupExportResult{}, err
	}
	if !strings.HasSuffix(strings.ToLower(targetPath), "."+backupExtension) {
		targetPath += "." + backupExtension
	}
	return s.Export(targetPath, req)
}

const themeArchiveExtension = "agtheme"

func themeArchiveFilters() []mygo.FileFilter {
	return []mygo.FileFilter{{Name: "Antigravity Theme Pack", Extensions: []string{themeArchiveExtension, "zip"}}}
}

func (s *Service) PickThemeArchiveFile(title string) (string, error) {
	return s.pick(title, "选择主题包文件 (.agtheme)", themeArchiveFilters())
}

func (s *Service) PickThemeDirectory(title string) (string, error) {
	return s.pick(title, "选择主题目录", nil)
}

func (s *Service) PickThemeWallpaperFile(title string) (model.PickedThemeWallpaper, error) {
	filters := []mygo.FileFilter{{Name: "Theme Wallpaper", Extensions: []string{"svg", "webp", "png", "jpg", "jpeg"}}}
	pickedPath, err := s.pick(title, "选择主题壁纸 (SVG / WebP / PNG / JPG)", filters)
	if err != nil || pickedPath == "" {
		return model.PickedThemeWallpaper{}, err
	}
	return s.PreviewWallpaper(pickedPath)
}

// ExportThemeArchive 弹出保存对话框并将指定主题包打包导出为单文件 .agtheme。
func (s *Service) ExportThemeArchive(source, packID, title string) (model.ThemePackActionResult, error) {
	win := s.Window()
	dialogTitle := strings.TrimSpace(title)
	if dialogTitle == "" {
		dialogTitle = "导出主题包 (.agtheme)"
	}
	defaultName := strings.TrimSpace(packID)
	if defaultName == "" {
		defaultName = "theme-pack"
	}
	defaultName += "." + themeArchiveExtension
	targetPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       dialogTitle,
		DefaultPath: defaultName,
		Filters:     []mygo.FileFilter{{Name: "Antigravity Theme Pack", Extensions: []string{themeArchiveExtension}}},
	})
	if err != nil || strings.TrimSpace(targetPath) == "" {
		return model.ThemePackActionResult{}, err
	}
	if !strings.HasSuffix(strings.ToLower(targetPath), "."+themeArchiveExtension) {
		targetPath += "." + themeArchiveExtension
	}
	return s.ExportTheme(source, packID, targetPath)
}
