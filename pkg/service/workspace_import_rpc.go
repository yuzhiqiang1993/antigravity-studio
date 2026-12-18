package service

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// PickWorkspaceImportDirectory 打开系统目录选择器，选取包含 .code-workspace 文件的目录。
// 用户取消选择时返回空字符串与 nil 错误。
func (s *StudioService) PickWorkspaceImportDirectory(title string) (string, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if strings.TrimSpace(title) == "" {
		title = "选择工作区目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    win,
		Title:     title,
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// PickWorkspaceImportFile 打开系统文件选择器，选取单个 .code-workspace 工作区文件。
// 用户取消选择时返回空字符串与 nil 错误。
func (s *StudioService) PickWorkspaceImportFile(title string) (string, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if strings.TrimSpace(title) == "" {
		title = "选择 .code-workspace 工作区文件"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "VS Code Workspace", Extensions: []string{"code-workspace"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// ScanWorkspaceImportSource 扫描单个 .code-workspace 文件或目录下的所有工作区文件，
// 并匹配本机 Antigravity App 原生项目与历史会话数，返回预览推荐方案。
func (s *StudioService) ScanWorkspaceImportSource(sourcePath string) (model.WorkspaceImportScanResult, error) {
	sharedDir := s.workspaceImportSharedDir()
	if sharedDir == "" {
		return model.WorkspaceImportScanResult{}, fmt.Errorf("未配置共享运行时目录")
	}
	return session.ScanCodeWorkspaceImport(sharedDir, sourcePath)
}

// ApplyWorkspaceImport 将用户确认的工作区列表同步写入 Antigravity App 原生项目配置。
// 更新已有项目前自动在 Studio 数据目录保留原文件备份，写入后 App 自动热刷新生效。
func (s *StudioService) ApplyWorkspaceImport(items []model.WorkspaceImportItemRequest) (model.WorkspaceImportApplyResult, error) {
	sharedDir := s.workspaceImportSharedDir()
	if sharedDir == "" {
		return model.WorkspaceImportApplyResult{}, fmt.Errorf("未配置共享运行时目录")
	}
	backupDir := ""
	if s.paths != nil {
		backupDir = s.paths.WorkspaceImportBackupsDir()
	}
	res, err := session.ApplyCodeWorkspaceImports(sharedDir, backupDir, items, store.WriteFileAtomically)
	if err == nil && res.Succeeded > 0 {
		s.sessionMgr.ClearWorkspaceState()
	}
	return res, err
}

func (s *StudioService) workspaceImportSharedDir() string {
	for _, r := range s.sessionRootsOverride {
		if r.sourceType == model.SessionSourceStandaloneApp && strings.TrimSpace(r.rootDir) != "" {
			return r.rootDir
		}
	}
	if s.paths != nil {
		return s.paths.SharedRuntimeDir()
	}
	return ""
}
