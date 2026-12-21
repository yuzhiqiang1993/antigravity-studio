package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
)

// SessionWorkspaceMoveResult separates committed metadata from runtime confirmation.
type SessionWorkspaceMoveResult sessions.SessionWorkspaceMoveResult

func (s *StudioService) sessions() *sessions.Service {
	if s == nil {
		return nil
	}
	var onDeleteProgress func(model.SessionDeleteProgress)
	if s.eventBus != nil {
		onDeleteProgress = s.eventBus.EmitSessionDeleteProgress
	}
	return &sessions.Service{
		State: &s.sessionMgr, Tasks: &s.lifecycle, Paths: s.paths, RootsOverride: s.sessionRootsOverride,
		Hosts: s.hostManager, VSCode: s.vsCodeSessionHelper, ActivityStore: s.activityStore,
		Config: s.configStore, Proxy: s.proxyServer, Identities: s.identities, Pricing: &s.pricing,
		ParentSessionResolver: s.parentSessionResolver, OnDeleteProgress: onDeleteProgress,
	}
}

func (s *StudioService) sessionsWithHUD() *sessions.Service {
	svc := s.sessions()
	if svc != nil {
		svc.HUD = s.hudDeps()
	}
	return svc
}

// EnrichActivityLogsSessionTitles 由桌面组合根调用，为单条或批量日志回填会话标题。
func EnrichActivityLogsSessionTitles(s *StudioService, logs []model.ActivityLog) {
	s.sessions().EnrichActivityLogs(logs)
}

// GetSessions 条件筛选并返回跨端会话列表。
// 三端物理根目录独立扫描后合并，已剔除子代理、删除墓碑与幽灵行。
func (s *StudioService) GetSessions(filter model.SessionFilter) ([]model.SessionItem, error) {
	return s.sessionsWithHUD().GetSessions(filter)
}

// GetSessionsWithStatus 返回筛选结果及同一次来源扫描的完整性状态。
func (s *StudioService) GetSessionsWithStatus(filter model.SessionFilter) (model.SessionCatalogResult, error) {
	return s.sessionsWithHUD().GetSessionsWithStatus(filter)
}

// DeleteSession 删除会话所属物理根中的数据，并定向清理宿主索引。
func (s *StudioService) DeleteSession(sessionID string) error {
	return s.sessions().DeleteSession(sessionID)
}

// DeleteSessions 清理各会话所属的物理根目录、汇总库、墓碑及宿主索引。
// 文件、汇总库、墓碑和宿主索引不构成跨资源事务，失败时报告本地已提交数量。
func (s *StudioService) DeleteSessions(sessionIDs []string) (int, error) {
	return s.sessions().DeleteSessions(sessionIDs)
}

// ListSessionHandoffProjects 列出当前所有 Antigravity App 原生多目录项目，供跨端接力弹窗选择归属项目。
func (s *StudioService) ListSessionHandoffProjects() []model.SessionHandoffProjectOption {
	return s.sessions().ListSessionHandoffProjects()
}

// HandoffSession 将指定会话以全新双 UUID 只读克隆至目标宿主池（App/IDE/VS Code 共享库或 CLI），
// 原会话保持完全只读不被修改，确保跨端续聊上下文完整且互不覆盖。
func (s *StudioService) HandoffSession(req model.SessionHandoffRequest) (*model.SessionHandoffResult, error) {
	return s.sessions().HandoffSession(req)
}

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	return s.sessions().TogglePinSession(sessionID)
}

// RenameSession 重命名会话标题并更新 SQLite 数据库，同时回写宿主物理索引。
// 若会话在多个物理根目录存在，将所有存在的物理位置及其宿主索引全部更新。
func (s *StudioService) RenameSession(sessionID string, newTitle string) error {
	return s.sessions().RenameSession(sessionID, newTitle)
}

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	return s.sessions().MoveSessionWorkspace(sessionID, newWorkspace)
}

// GetSessionSubagents 按需聚合指定主会话下的完整子代理谱系树（含多级子代理、策略模型改写痕迹及父子分摊统计）。
func (s *StudioService) GetSessionSubagents(sessionID string) (*model.SessionSubagentTree, error) {
	return s.sessionsWithHUD().GetSessionSubagents(sessionID)
}

// MoveSessionWorkspaceWithStatus 将会话迁移至目标工作区目录，并回写宿主物理库与索引。
func (s *StudioService) MoveSessionWorkspaceWithStatus(sessionID, newWorkspace string) (*SessionWorkspaceMoveResult, error) {
	result, err := s.sessions().MoveSessionWorkspaceWithStatus(sessionID, newWorkspace)
	return (*SessionWorkspaceMoveResult)(result), err
}

// PickWorkspaceImportDirectory 打开系统目录选择器，选取包含 .code-workspace 文件的目录。
// 用户取消选择时返回空字符串与 nil 错误。
func (s *StudioService) PickWorkspaceImportDirectory(title string) (string, error) {
	return s.desktop().PickWorkspaceImportDirectory(title)
}

// PickWorkspaceImportFile 打开系统文件选择器，选取单个 .code-workspace 工作区文件。
// 用户取消选择时返回空字符串与 nil 错误。
func (s *StudioService) PickWorkspaceImportFile(title string) (string, error) {
	return s.desktop().PickWorkspaceImportFile(title)
}

// ScanWorkspaceImportSource 扫描单个 .code-workspace 文件或目录下的所有工作区文件，
// 并匹配本机 Antigravity App 原生项目与历史会话数，返回预览推荐方案。
func (s *StudioService) ScanWorkspaceImportSource(sourcePath string) (model.WorkspaceImportScanResult, error) {
	return s.sessions().ScanWorkspaceImportSource(sourcePath)
}

// ApplyWorkspaceImport 将用户确认的工作区列表同步写入 Antigravity App 原生项目配置。
// 更新已有项目前自动在 Studio 数据目录保留原文件备份，写入后 App 自动热刷新生效。
func (s *StudioService) ApplyWorkspaceImport(items []model.WorkspaceImportItemRequest) (model.WorkspaceImportApplyResult, error) {
	return s.sessions().ApplyWorkspaceImport(items)
}
