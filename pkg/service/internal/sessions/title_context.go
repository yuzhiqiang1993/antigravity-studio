package sessions

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// TitleRoot 定位会话所在的物理根目录（App / IDE / CLI），优先 O(1) 唯一物理文件直查。
func (s *Service) TitleRoot(sessionID string) (session.Root, bool) {
	if !session.IsValidSessionID(sessionID) {
		return session.Root{}, false
	}
	var matched session.Root
	matchCount := 0
	for _, root := range s.roots() {
		if root.RootDir == "" || session.LoadDeletedSessionIDs(root.RootDir)[sessionID] {
			continue
		}
		if custom, _ := readSessionCustomMeta(s, sessionID, root); custom.IsSubagent {
			continue
		}
		brainDir := filepath.Join(root.RootDir, "brain", sessionID)
		transcriptPath := session.ResolveTranscriptPath(brainDir)
		if transcriptPath != "" && s.State.TranscriptHasSubagentMarker(transcriptPath) {
			continue
		}
		if session.HasConversationStoreFile(root.RootDir, sessionID) || transcriptPath != "" {
			matched = root
			matchCount++
		}
	}
	if matchCount == 1 {
		return matched, true
	}
	root, _, err := sessionMutationTarget(s, sessionID)
	return root, err == nil
}

func (s *Service) TitleInput(ctx context.Context, sessionID, currentTitle string, root session.Root, isZh bool) string {
	brainDir := filepath.Join(root.RootDir, "brain", sessionID)
	cliHistory := filepath.Join(filepath.Dir(root.RootDir), model.CLIDataDirName, session.CLIHistoryName)
	contextText := session.ExtractTitleContext(session.TitleContextOptions{
		Ctx:                ctx,
		TranscriptPath:     session.ResolveTranscriptPath(brainDir),
		TranscriptFullPath: filepath.Join(brainDir, ".system_generated", "logs", session.FullTranscriptName),
		TaskPath:           filepath.Join(brainDir, "task.md"),
		PlanPath:           filepath.Join(brainDir, "implementation_plan.md"),
		WalkthroughPath:    filepath.Join(brainDir, "walkthrough.md"),
		CLIHistoryPath:     cliHistory,
		SessionID:          sessionID,
		WorkspaceName:      sessionWorkspaceName(s, sessionID, root),
		CurrentTitle:       currentTitle,
		IsZh:               isZh,
	})
	if strings.TrimSpace(contextText) == "" && (ctx == nil || ctx.Err() == nil) {
		contextText = fallbackSessionPrompt(s.Paths, sessionID)
	}
	return contextText
}

// CurrentTitle 读取会话当前标题（结合宿主实时注解与自定义标题更新时间裁决）。
func (s *Service) CurrentTitle(sessionID string, root session.Root) string {
	custom, _ := readSessionCustomMeta(s, sessionID, root)
	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.RootDir, sessionID)

	var rowTitle, indexTitle string
	if strings.TrimSpace(custom.Title) == "" && strings.TrimSpace(annotationTitle) == "" {
		rowTitle, _ = session.QuerySummaryTitle(filepath.Join(root.RootDir, session.SummaryDBName), sessionID)
		pbPath := session.JetboxSummariesProtoPath(root.RootDir, root.SourceType)
		if session.FileExists(pbPath) {
			indexTitle = strings.TrimSpace(s.State.Reader().DecodeAgyHubSummaries(pbPath)[sessionID].Title)
		}
	}

	if title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, rowTitle); title != "" {
		return title
	}
	if root.SourceType == model.SessionSourceCLI {
		return strings.TrimSpace(s.State.Reader().ReadCliHistory(filepath.Join(root.RootDir, session.CLIHistoryName))[sessionID].Title)
	}
	return ""
}

// SessionWorkspacePath 返回指定会话关联的本地工作区绝对目录；不可用或不存在时返回空串。
func (s *Service) SessionWorkspacePath(sessionID string) string {
	if s == nil || strings.TrimSpace(sessionID) == "" {
		return ""
	}
	root, ok := s.TitleRoot(sessionID)
	if !ok {
		return ""
	}
	return resolveExistingWorkspaceDir(s, sessionID, root)
}

// OptimizeHistorySummary 读取指定会话近期多轮对话摘要，供提示词优化按需消歧使用。
func (s *Service) OptimizeHistorySummary(ctx context.Context, sessionID string, isZh bool) string {
	if s == nil || strings.TrimSpace(sessionID) == "" {
		return ""
	}
	root, ok := s.TitleRoot(sessionID)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s.TitleInput(ctx, sessionID, "", root, isZh))
}

func resolveExistingWorkspaceDir(s *Service, sessionID string, root session.Root) string {
	var candidates []string
	if custom, _ := readSessionCustomMeta(s, sessionID, root); strings.TrimSpace(custom.Workspace) != "" {
		candidates = append(candidates, custom.Workspace)
	}
	if workspace := s.State.Reader().ReadSessionDBWorkspace(session.ConversationDBPath(root.RootDir, sessionID)); workspace != "" {
		candidates = append(candidates, workspace)
	}
	for _, raw := range candidates {
		cleaned := filepath.Clean(strings.TrimSpace(raw))
		if cleaned == "" || !filepath.IsAbs(cleaned) {
			continue
		}
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			return cleaned
		}
	}
	return ""
}

// sessionWorkspaceName 读取会话所属工程名（用于标题上下文里的辅助定位）。
func sessionWorkspaceName(s *Service, sessionID string, root session.Root) string {
	if custom, _ := readSessionCustomMeta(s, sessionID, root); strings.TrimSpace(custom.Workspace) != "" {
		return filepath.Base(custom.Workspace)
	}
	if workspace := s.State.Reader().ReadSessionDBWorkspace(session.ConversationDBPath(root.RootDir, sessionID)); workspace != "" {
		return filepath.Base(workspace)
	}
	return ""
}

// fallbackSessionPrompt 旧口径兜底：steps 里的 user_prompt 或汇总库预览。
func fallbackSessionPrompt(paths *store.AppDataPaths, sessionID string) string {
	if paths == nil {
		return ""
	}
	runtimeDir := paths.SharedRuntimeDir()
	if prompt := session.ReadFirstStepUserPrompt(filepath.Join(runtimeDir, "brain", sessionID)); prompt != "" {
		return prompt
	}
	return session.QuerySummaryFallbackPrompt(runtimeDir, sessionID)
}
