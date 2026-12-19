package desktop

import (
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

func (s *Service) PickWorkspaceImportFile(title string) (string, error) {
	return s.pick(title, "选择 .code-workspace 工作区文件", []mygo.FileFilter{{Name: "VS Code Workspace", Extensions: []string{"code-workspace"}}})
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
