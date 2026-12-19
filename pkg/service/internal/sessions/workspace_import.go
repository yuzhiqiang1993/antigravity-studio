package sessions

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// ScanWorkspaceImportSource 扫描单个 .code-workspace 文件或目录下的所有工作区文件，
// 并匹配本机 Antigravity App 原生项目与历史会话数，返回预览推荐方案。
func (s *Service) ScanWorkspaceImportSource(sourcePath string) (model.WorkspaceImportScanResult, error) {
	sharedDir := s.workspaceImportSharedDir()
	if sharedDir == "" {
		return model.WorkspaceImportScanResult{}, fmt.Errorf("未配置共享运行时目录")
	}
	return session.ScanCodeWorkspaceImport(sharedDir, sourcePath)
}

// ApplyWorkspaceImport 将用户确认的工作区列表同步写入 Antigravity App 原生项目配置。
// 更新已有项目前自动在 Studio 数据目录保留原文件备份，写入后 App 自动热刷新生效。
func (s *Service) ApplyWorkspaceImport(items []model.WorkspaceImportItemRequest) (model.WorkspaceImportApplyResult, error) {
	sharedDir := s.workspaceImportSharedDir()
	if sharedDir == "" {
		return model.WorkspaceImportApplyResult{}, fmt.Errorf("未配置共享运行时目录")
	}
	backupDir := ""
	if s.Paths != nil {
		backupDir = s.Paths.WorkspaceImportBackupsDir()
	}
	res, err := session.ApplyCodeWorkspaceImports(sharedDir, backupDir, items, store.WriteFileAtomically)
	if err == nil && res.Succeeded > 0 {
		s.State.ClearWorkspaceState()
	}
	return res, err
}

func (s *Service) workspaceImportSharedDir() string {
	for _, r := range s.RootsOverride {
		if r.SourceType == model.SessionSourceStandaloneApp && strings.TrimSpace(r.RootDir) != "" {
			return r.RootDir
		}
	}
	if s.Paths != nil {
		return s.Paths.SharedRuntimeDir()
	}
	return ""
}
