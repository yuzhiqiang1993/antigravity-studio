package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ListSessionHandoffProjects 列出当前所有 Antigravity App 原生多目录项目，供跨端接力弹窗选择归属项目。
func (s *StudioService) ListSessionHandoffProjects() []model.SessionHandoffProjectOption {
	sharedDir := s.workspaceImportSharedDir()
	if sharedDir == "" {
		return []model.SessionHandoffProjectOption{}
	}
	projects := session.ListAppHandoffProjects(sharedDir)
	if projects == nil {
		return []model.SessionHandoffProjectOption{}
	}
	return projects
}

// HandoffSession 将指定会话以全新双 UUID 只读克隆至目标宿主池（App/IDE/VS Code 共享库或 CLI），
// 原会话保持完全只读不被修改，确保跨端续聊上下文完整且互不覆盖。
func (s *StudioService) HandoffSession(req model.SessionHandoffRequest) (*model.SessionHandoffResult, error) {
	sessionID := strings.TrimSpace(req.SessionID)
	if !session.IsValidSessionID(sessionID) || len(sessionID) != 36 {
		return nil, fmt.Errorf("跨端接力仅支持标准 UUID 会话: %q", sessionID)
	}
	if req.Target != model.SessionHandoffTargetCLI && req.Target != model.SessionHandoffTargetSharedApp {
		return nil, fmt.Errorf("不支持的接力目标: %q", req.Target)
	}
	sharedDir, cliDir, err := s.handoffRuntimeDirs()
	if err != nil {
		return nil, err
	}
	srcRoot, srcDBPath, err := locateSourceConversationDB(sessionID, sessionRoots(s))
	if err != nil {
		return nil, err
	}

	targetCfg := resolveHandoffTargetConfig(req.Target, sharedDir, cliDir)
	srcSummary := loadHandoffSourceSummary(srcRoot, sharedDir, sessionID)
	targetProjectID, targetProjectName, targetFolders := resolveHandoffTargetProject(sharedDir, req.TargetProjectID, srcSummary)
	title := resolveHandoffTitle(req.NewTitle, srcSummary)

	newCID, newTID := uuid.NewString(), uuid.NewString()
	dstDBPath := filepath.Join(targetCfg.rootDir, "conversations", newCID+".db")
	dstBrainDir := filepath.Join(targetCfg.rootDir, "brain", newCID)
	cleanupOnFail := func() {
		_ = os.Remove(dstDBPath)
		_ = os.Remove(dstDBPath + "-wal")
		_ = os.Remove(dstDBPath + "-shm")
		_ = os.RemoveAll(dstBrainDir)
	}

	oldTID, stepCount, err := session.CloneConversationDBForHandoff(srcDBPath, dstDBPath, sessionID, newCID, newTID, targetCfg.metaSource)
	if err != nil {
		cleanupOnFail()
		return nil, err
	}
	if stepCount == 0 && srcSummary.StepCount > 0 {
		stepCount = srcSummary.StepCount
	}
	if err := session.CopySessionBrainDir(filepath.Join(srcRoot, "brain", sessionID), dstBrainDir); err != nil {
		cleanupOnFail()
		return nil, fmt.Errorf("复制会话附件目录失败: %w", err)
	}
	if err := sessionrpc.RewriteHandoffDatabaseMetadata(dstDBPath, targetFolders, targetProjectID); err != nil {
		cleanupOnFail()
		return nil, err
	}
	rawSummary, err := sessionrpc.RewriteHandoffRawSummary(
		srcSummary.RawSummary, sessionID, newCID, oldTID, newTID,
		targetFolders, targetProjectID, title, stepCount, targetCfg.stripCLISource,
	)
	if err != nil {
		cleanupOnFail()
		return nil, err
	}

	workspaceURIs := session.LocalPathsToFileURIs(targetFolders)
	if len(workspaceURIs) == 0 {
		workspaceURIs = srcSummary.WorkspaceURIs
	}
	if err := session.UpsertHandoffSummaryRow(targetCfg.rootDir, session.HandoffSummaryWrite{
		SessionID:     newCID,
		Title:         title,
		Preview:       srcSummary.Preview,
		StepCount:     stepCount,
		WorkspaceURIs: workspaceURIs,
		Source:        "",
		ProjectID:     targetProjectID,
		AppDataDir:    targetCfg.appDataDir,
		RawSummary:    rawSummary,
	}); err != nil {
		cleanupOnFail()
		return nil, fmt.Errorf("写入目标摘要库失败: %w", err)
	}
	_ = session.WriteAnnotationTitleFile(targetCfg.rootDir, newCID, title, store.WriteFileAtomically)

	delivered := 0
	if req.Target == model.SessionHandoffTargetSharedApp && s.hostManager != nil && len(rawSummary) > 0 {
		ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
		delivered = sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler()).BroadcastSessionSummaryUpdate(ctx, newCID, rawSummary)
		cancel()
	}
	s.sessionMgr.ClearWorkspaceState()

	res := &model.SessionHandoffResult{
		NewSessionID:    newCID,
		Target:          req.Target,
		ProjectID:       targetProjectID,
		ProjectName:     targetProjectName,
		Title:           title,
		LiveDelivered:   delivered,
		NeedsHostReload: req.Target == model.SessionHandoffTargetSharedApp && delivered == 0,
	}
	if req.Target == model.SessionHandoffTargetCLI {
		res.CLICommand = fmt.Sprintf("agy --conversation %s", newCID)
	}
	return res, nil
}

type handoffTargetConfig struct {
	rootDir        string
	appDataDir     string
	metaSource     int
	stripCLISource bool
}

func resolveHandoffTargetConfig(target, sharedDir, cliDir string) handoffTargetConfig {
	if target == model.SessionHandoffTargetCLI {
		return handoffTargetConfig{rootDir: cliDir, appDataDir: "antigravity-cli", metaSource: 17, stripCLISource: false}
	}
	return handoffTargetConfig{rootDir: sharedDir, appDataDir: "antigravity", metaSource: 1, stripCLISource: true}
}

func loadHandoffSourceSummary(srcRoot, sharedDir, sessionID string) session.HandoffSummarySource {
	srcSummary, _ := session.ReadSourceSummaryForHandoff(srcRoot, sessionID)
	if len(srcSummary.RawSummary) == 0 && srcRoot != sharedDir {
		if sharedSummary, ok := session.ReadSourceSummaryForHandoff(sharedDir, sessionID); ok {
			if srcSummary.Title == "" {
				srcSummary.Title = sharedSummary.Title
			}
			if srcSummary.Preview == "" {
				srcSummary.Preview = sharedSummary.Preview
			}
			if srcSummary.ProjectID == "" {
				srcSummary.ProjectID = sharedSummary.ProjectID
			}
			if len(srcSummary.WorkspaceURIs) == 0 {
				srcSummary.WorkspaceURIs = sharedSummary.WorkspaceURIs
			}
			srcSummary.RawSummary = sharedSummary.RawSummary
		}
	}
	return srcSummary
}

func resolveHandoffTitle(requested string, srcSummary session.HandoffSummarySource) string {
	if t := strings.TrimSpace(requested); t != "" {
		return t
	}
	if t := strings.TrimSpace(srcSummary.Title); t != "" {
		return t
	}
	return strings.TrimSpace(srcSummary.Preview)
}

func (s *StudioService) handoffRuntimeDirs() (sharedDir, cliDir string, err error) {
	for _, r := range s.sessionRootsOverride {
		if r.sourceType == model.SessionSourceStandaloneApp && strings.TrimSpace(r.rootDir) != "" {
			sharedDir = r.rootDir
		}
		if r.sourceType == model.SessionSourceCLI && strings.TrimSpace(r.rootDir) != "" {
			cliDir = r.rootDir
		}
	}
	if sharedDir == "" && s.paths != nil {
		sharedDir = s.paths.SharedRuntimeDir()
	}
	if sharedDir == "" {
		return "", "", fmt.Errorf("未配置共享运行时目录")
	}
	if cliDir == "" {
		cliDir = filepath.Join(filepath.Dir(filepath.Clean(sharedDir)), "antigravity-cli")
	}
	return sharedDir, cliDir, nil
}

func locateSourceConversationDB(sessionID string, roots []sessionRoot) (rootDir, dbPath string, err error) {
	for _, root := range roots {
		candidate := session.ConversationDBPath(root.rootDir, sessionID)
		if session.FileExists(candidate) && !session.LoadDeletedSessionIDs(root.rootDir)[sessionID] {
			return root.rootDir, candidate, nil
		}
	}
	return "", "", fmt.Errorf("未找到会话 %s 的 SQLite 对话文件（旧版 .pb 格式暂不支持跨端克隆）", sessionID)
}

func resolveHandoffTargetProject(sharedDir, requestedProjectID string, srcSummary session.HandoffSummarySource) (projectID, projectName string, folders []string) {
	requestedProjectID = strings.TrimSpace(requestedProjectID)
	if requestedProjectID != "" {
		if proj, ok := session.ResolveAppProjectByID(sharedDir, requestedProjectID); ok {
			return proj.ProjectID, proj.ProjectName, proj.Folders
		}
	}
	if pid := strings.TrimSpace(srcSummary.ProjectID); pid != "" && pid != "default-cli-project" && pid != "outside-of-project" {
		if proj, ok := session.ResolveAppProjectByID(sharedDir, pid); ok {
			return proj.ProjectID, proj.ProjectName, proj.Folders
		}
		projectID = pid
	}
	if len(srcSummary.WorkspaceURIs) > 0 {
		for _, uri := range srcSummary.WorkspaceURIs {
			if cleaned := session.SanitizeWorkspacePath(uri); cleaned != "" {
				folders = append(folders, cleaned)
			}
		}
	}
	return projectID, projectName, folders
}
