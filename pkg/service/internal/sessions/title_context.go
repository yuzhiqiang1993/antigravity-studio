package sessions

import (
	"context"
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
