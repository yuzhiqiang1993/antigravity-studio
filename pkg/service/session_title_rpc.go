package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// GenerateSessionTitles 根据会话内容自动生成候选标题。
//
// 模型数据源、默认轻量模型选择、官方多账号重试与 BYOK 本地代理路由均与提示词优化完全复用，
// 并将每次调用（官方直连或 BYOK 代理）同步记录到 Studio 活动日志。
// 云端不可用、模型不可用或请求失败时直接返回明确错误，不做本地启发式降级。
func (s *StudioService) GenerateSessionTitles(sessionID string, rejectedTitles []string) ([]string, error) {
	return s.generateSessionTitlesWithEndpoint(s.operationContext(), sessionID, rejectedTitles, "")
}

func (s *StudioService) generateSessionTitlesWithEndpoint(
	ctx context.Context,
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, model.PromptOptimizeTimeout)
	defer cancel()

	requestKey := s.buildTitleGenerationRequestKey(sessionID, rejectedTitles, officialEndpoint)
	return s.sessionMgr.runTitleGeneration(opCtx, sessionID, requestKey, func() ([]string, error) {
		return s.executeSessionTitleGeneration(opCtx, sessionID, rejectedTitles, officialEndpoint)
	})
}

func (s *StudioService) buildTitleGenerationRequestKey(
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) string {
	var cfg model.AppConfig
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		}
	}
	normalizedRejected := make([]string, 0, len(rejectedTitles))
	for _, item := range rejectedTitles {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			normalizedRejected = append(normalizedRejected, trimmed)
		}
	}
	payload, _ := json.Marshal([]any{
		strings.TrimSpace(sessionID),
		model.NormalizeHUDLanguage(cfg.Language),
		strings.TrimSpace(cfg.AITitleModel),
		strings.TrimSpace(officialEndpoint),
		normalizedRejected,
	})
	return string(payload)
}

func (s *StudioService) executeSessionTitleGeneration(
	opCtx context.Context,
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) ([]string, error) {
	root, hasRoot := s.sessionRootFor(sessionID)
	if !hasRoot {
		return nil, fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
	}

	var cfg model.AppConfig
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		}
	}
	lang := model.NormalizeHUDLanguage(cfg.Language)
	isZh := !model.IsEnglishLanguage(lang)

	currentTitle := s.sessionCurrentTitle(sessionID, root)
	contextText := s.extractSessionTitleInputContext(opCtx, sessionID, currentTitle, root, isZh)
	if strings.TrimSpace(contextText) == "" {
		return nil, fmt.Errorf("%s", hudLocalizedText(lang, "没有可用于生成标题的会话内容", "No session content available for title generation"))
	}

	opt, err := s.selectedAuxiliaryModelOption(cfg, cfg.AITitleModel, auxiliaryPurposeSessionTitle)
	if err != nil {
		return nil, err
	}
	selected := opt.ID

	started := time.Now()
	operationID := uuid.NewString()
	clientSource := "Studio"
	attempts := 0
	onAttempt := s.newSessionTitleAttemptRecorder(sessionID, clientSource, operationID, &attempts)

	execCtx := s.prepareAuxiliaryExecution(opCtx, selected, opt.GroupName == "BYOK")

	titleReq := session.TitleRequest{
		Conversation:   contextText,
		CurrentTitle:   currentTitle,
		RejectedTitles: rejectedTitles,
		RequestedCount: 4,
	}
	if len(rejectedTitles) > 0 {
		titleReq.RetryInstruction = "上一批候选已被拒绝，请补充 4 个新候选。已拒绝项已加入 rejectedTitles，请严格遵守长度、语言与排除规则。"
	}

	titles, err := session.GenerateTitles(opCtx, session.SessionTitleGenerationRequest{
		TitleRequest:      titleReq,
		ModelID:           selected,
		ConversationID:    sessionID,
		Language:          lang,
		IsZh:              isZh,
		Account:           execCtx.Account,
		Accounts:          execCtx.Accounts,
		Quotas:            execCtx.Quotas,
		OfficialModels:    execCtx.OfficialModels,
		LookupPlaceholder: execCtx.LookupPlaceholder,
		HTTPClient:        execCtx.HTTPClient,
		ClientForAccount:  execCtx.ClientForAccount,
		WriteProjectID:    execCtx.WriteProjectID,
		OfficialEndpoint:  strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL: execCtx.LocalProxyBaseURL,
		ForceLocalProxy:   execCtx.ForceLocalProxy,
		ClientSource:      clientSource,
		OperationID:       operationID,
		OnAttempt:         onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			cause := err
			if opCtx.Err() != nil {
				cause = opCtx.Err()
			}
			s.recordSessionTitleAttempt(sessionID, clientSource, operationID, session.AuxiliaryTextAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
			}, "")
		}
		source, message := auxiliaryActivityError(studioAuxLogSpecSessionTitle, err, 0)
		log.Printf("[Title] 会话标题生成失败 (%s): %s", source, message)
		return nil, err
	}
	return titles, nil
}

func (s *StudioService) newSessionTitleAttemptRecorder(
	sessionID, clientSource, operationID string,
	attempts *int,
) func(session.AuxiliaryTextAttempt) {
	return func(attempt session.AuxiliaryTextAttempt) {
		*attempts++
		s.reportAuxiliaryUpstreamFeedback(attempt)
		if !shouldRecordAuxiliaryAttempt(attempt) {
			return
		}
		generatedTitle := ""
		if attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400 && len(attempt.ResponseBody) > 0 {
			if parsed := session.ParseLlmTitleResponse(string(attempt.ResponseBody)); len(parsed) > 0 {
				generatedTitle = parsed[0]
			}
		}
		s.recordSessionTitleAttempt(sessionID, clientSource, operationID, attempt, generatedTitle)
	}
}

// sessionRootFor 定位会话所在的物理根目录（App / IDE / CLI），优先 O(1) 唯一物理文件直查。
func (s *StudioService) sessionRootFor(sessionID string) (sessionRoot, bool) {
	if !session.IsValidSessionID(sessionID) {
		return sessionRoot{}, false
	}
	var matched sessionRoot
	matchCount := 0
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" || loadDeletedSessionIDs(root.rootDir)[sessionID] {
			continue
		}
		if custom, _ := s.readSessionCustomMeta(sessionID, root); custom.IsSubagent {
			continue
		}
		brainDir := filepath.Join(root.rootDir, "brain", sessionID)
		transcriptPath := resolveTranscriptPath(brainDir)
		if transcriptPath != "" && s.sessionMgr.transcriptHasSubagentMarker(transcriptPath) {
			continue
		}
		if hasConversationStoreFile(root.rootDir, sessionID) || transcriptPath != "" {
			matched = root
			matchCount++
		}
	}
	if matchCount == 1 {
		return matched, true
	}
	root, _, err := s.sessionMutationTarget(sessionID)
	return root, err == nil
}

func (s *StudioService) extractSessionTitleInputContext(ctx context.Context, sessionID, currentTitle string, root sessionRoot, isZh bool) string {
	brainDir := filepath.Join(root.rootDir, "brain", sessionID)
	cliHistory := filepath.Join(filepath.Dir(root.rootDir), "antigravity-cli", "history.jsonl")
	contextText := session.ExtractTitleContext(session.TitleContextOptions{
		Ctx:                ctx,
		TranscriptPath:     resolveTranscriptPath(brainDir),
		TranscriptFullPath: filepath.Join(brainDir, ".system_generated", "logs", "transcript_full.jsonl"),
		TaskPath:           filepath.Join(brainDir, "task.md"),
		PlanPath:           filepath.Join(brainDir, "implementation_plan.md"),
		WalkthroughPath:    filepath.Join(brainDir, "walkthrough.md"),
		CLIHistoryPath:     cliHistory,
		SessionID:          sessionID,
		WorkspaceName:      s.sessionWorkspaceName(sessionID, root),
		CurrentTitle:       currentTitle,
		IsZh:               isZh,
	})
	if strings.TrimSpace(contextText) == "" && (ctx == nil || ctx.Err() == nil) {
		contextText = s.fallbackSessionPrompt(sessionID)
	}
	return contextText
}

// sessionCurrentTitle 读取会话当前标题（结合宿主实时注解/索引与自定义标题更新时间裁决）。
func (s *StudioService) sessionCurrentTitle(sessionID string, root sessionRoot) string {
	custom, _ := s.readSessionCustomMeta(sessionID, root)
	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, sessionID)

	var rowTitle string
	var rowModMs int64
	dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
	if fileExists(dbPath) {
		rowModMs = latestFileModTimeMillis(dbPath, dbPath+"-wal")
		if db, err := openReadOnlySQLite(dbPath); err == nil {
			defer db.Close()
			var title sql.NullString
			if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&title); err == nil && title.Valid {
				rowTitle = strings.TrimSpace(title.String)
			}
		}
	}

	var indexTitle string
	var indexModMs int64
	pbPath := jetboxSummariesProtoPath(root)
	if fileExists(pbPath) {
		indexModMs = latestFileModTimeMillis(pbPath)
		indexTitle = strings.TrimSpace(session.DecodeAgyHubSummaries(pbPath)[sessionID].Title)
	}

	if title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, indexModMs, rowTitle, rowModMs); title != "" {
		return title
	}
	if root.sourceType == model.SessionSourceCLI {
		return strings.TrimSpace(session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))[sessionID].Title)
	}
	return ""
}

// sessionWorkspaceName 读取会话所属工程名（用于标题上下文里的辅助定位）。
func (s *StudioService) sessionWorkspaceName(sessionID string, root sessionRoot) string {
	if custom, _ := s.readSessionCustomMeta(sessionID, root); strings.TrimSpace(custom.Workspace) != "" {
		return filepath.Base(custom.Workspace)
	}
	if workspace := session.ReadSessionDBWorkspace(conversationDBPath(root.rootDir, sessionID)); workspace != "" {
		return filepath.Base(workspace)
	}
	return ""
}

// fallbackSessionPrompt 旧口径兜底：steps 里的 user_prompt 或汇总库预览。
func (s *StudioService) fallbackSessionPrompt(sessionID string) string {
	stepsDir := filepath.Join(s.paths.SharedRuntimeDir(), "brain", sessionID, ".system_generated", "steps")
	if entries, err := os.ReadDir(stepsDir); err == nil {
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			raw, readErr := os.ReadFile(filepath.Join(stepsDir, entry.Name()))
			if readErr != nil {
				continue
			}
			var step map[string]any
			if json.Unmarshal(raw, &step) == nil {
				if prompt, ok := step["user_prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
					return prompt
				}
			}
		}
	}

	dbPath := filepath.Join(s.paths.SharedRuntimeDir(), "conversation_summaries.db")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return ""
	}
	defer db.Close()

	var preview, title string
	if err := db.QueryRow("SELECT preview, title FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&preview, &title); err != nil {
		return ""
	}
	if strings.TrimSpace(preview) != "" {
		return preview
	}
	return title
}

func (s *StudioService) learnStoredAccountQuotas() {
	if s == nil || s.accountStore == nil {
		return
	}
	reg := store.DefaultOfficialIdentityRegistry()
	if reg == nil {
		return
	}
	quotas := s.accountStore.GetQuotas()
	if len(quotas) == 0 {
		return
	}
	keys := make([]string, 0, len(quotas))
	for k := range quotas {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		reg.LearnFromQuotaSnapshot(quotas[k])
	}
}

func (s *StudioService) effectiveOfficialCatalogSnapshot() model.OfficialCatalogSnapshot {
	if s == nil {
		return model.OfficialCatalogSnapshot{}
	}
	if s.catalogProbe != nil && s.catalogProbe.HasData() {
		return s.catalogProbe.Snapshot()
	}
	if cached, ok := s.readOfficialCatalogCache(); ok {
		if snap, err := catalog.ParseCatalogSnapshot(cached.Body); err == nil && cached.Source == s.officialCatalogSource() {
			return snap
		}
	}
	return model.OfficialCatalogSnapshot{}
}

// resolvePreferredAdviceModelID 动态选取网络诊断 AI 建议使用的模型（复用共享辅助模型目录），无可用模型时返回空串。
func (s *StudioService) resolvePreferredAdviceModelID(preferred string) string {
	if cleaned := strings.TrimSpace(preferred); cleaned != "" {
		return cleaned
	}
	if s != nil {
		options := s.auxiliaryModelOptionsFromConfig()
		for _, opt := range options {
			if opt.IsDefault && opt.ID != "" {
				return opt.ID
			}
		}
		if len(options) > 0 && options[0].ID != "" {
			return options[0].ID
		}
	}
	if s != nil && s.configStore != nil {
		snap := s.configStore.ReadOnlySnapshot()
		if snap == nil {
			return ""
		}
		cfg := *snap
		for _, variant := range cfg.ModelRouteVariants {
			if !variant.Enabled {
				continue
			}
			if key := strings.TrimSpace(model.CatalogKey(variant)); key != "" {
				return key
			}
			if runtimeID := strings.TrimSpace(variant.RuntimeModelID); runtimeID != "" {
				return runtimeID
			}
		}
		for _, binding := range cfg.ProviderModelBindings {
			if binding.Enabled && strings.TrimSpace(binding.ProviderModelID) != "" {
				return strings.TrimSpace(binding.ProviderModelID)
			}
		}
	}
	return ""
}

func isPlaceholderOrInternalTitleID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	if lower == "" || strings.HasPrefix(lower, "model_placeholder_") ||
		strings.HasPrefix(lower, "tab_") || strings.HasPrefix(lower, "chat_") ||
		strings.HasPrefix(lower, "byok-") || strings.HasSuffix(lower, "-trial") {
		return true
	}
	return model.IsShortPlaceholderModelID(lower)
}
