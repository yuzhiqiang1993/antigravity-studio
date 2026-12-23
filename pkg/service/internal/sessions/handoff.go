package sessions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// ListSessionHandoffProjects 列出当前所有 Antigravity App 原生多目录项目，供跨端接力弹窗选择归属项目。
func (s *Service) ListSessionHandoffProjects() []model.SessionHandoffProjectOption {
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
func (s *Service) HandoffSession(req model.SessionHandoffRequest) (*model.SessionHandoffResult, error) {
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
	srcRoot, srcDBPath, err := locateSourceConversationDB(sessionID, s.roots())
	if err != nil {
		return nil, err
	}

	targetCfg := resolveHandoffTargetConfig(req.Target, sharedDir, cliDir)
	srcSummary := loadHandoffSourceSummary(srcRoot, sharedDir, sessionID)
	targetProjectID, targetProjectName, targetFolders := resolveHandoffTargetProject(sharedDir, req.TargetProjectID, srcSummary)
	if strings.TrimSpace(req.TargetProjectID) != "" && targetProjectID != strings.TrimSpace(req.TargetProjectID) {
		return nil, fmt.Errorf("指定的接力项目已不可用，请重新选择")
	}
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

	delivered := s.deliverHandoffSummary(req.Target, newCID, rawSummary)
	s.State.ClearWorkspaceState()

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

func (s *Service) deliverHandoffSummary(target, id string, raw []byte) int {
	if target != model.SessionHandoffTargetSharedApp || s.Hosts == nil || len(raw) == 0 {
		return 0
	}
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), sessionMutationTimeout)
	defer cancel()
	return sessionrpc.NewClient(s.Hosts.GetConnectRPCHandler()).BroadcastSessionSummaryUpdate(ctx, id, raw)
}

type handoffTargetConfig struct {
	rootDir        string
	appDataDir     string
	metaSource     int
	stripCLISource bool
}

func resolveHandoffTargetConfig(target, sharedDir, cliDir string) handoffTargetConfig {
	if target == model.SessionHandoffTargetCLI {
		return handoffTargetConfig{rootDir: cliDir, appDataDir: model.CLIDataDirName, metaSource: 17, stripCLISource: false}
	}
	return handoffTargetConfig{rootDir: sharedDir, appDataDir: model.AppDataDirName, metaSource: 1, stripCLISource: true}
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

func (s *Service) handoffRuntimeDirs() (sharedDir, cliDir string, err error) {
	for _, r := range s.RootsOverride {
		if r.SourceType == model.SessionSourceStandaloneApp && strings.TrimSpace(r.RootDir) != "" {
			sharedDir = r.RootDir
		}
		if r.SourceType == model.SessionSourceCLI && strings.TrimSpace(r.RootDir) != "" {
			cliDir = r.RootDir
		}
	}
	if sharedDir == "" && s.Paths != nil {
		sharedDir = s.Paths.SharedRuntimeDir()
	}
	if sharedDir == "" {
		return "", "", fmt.Errorf("未配置共享运行时目录")
	}
	if cliDir == "" {
		cliDir = filepath.Join(filepath.Dir(filepath.Clean(sharedDir)), model.CLIDataDirName)
	}
	return sharedDir, cliDir, nil
}

func locateSourceConversationDB(sessionID string, roots []session.Root) (rootDir, dbPath string, err error) {
	for _, root := range roots {
		candidate := session.ConversationDBPath(root.RootDir, sessionID)
		if session.FileExists(candidate) && !session.LoadDeletedSessionIDs(root.RootDir)[sessionID] {
			return root.RootDir, candidate, nil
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
		return "", "", nil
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
