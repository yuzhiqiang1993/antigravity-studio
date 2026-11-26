package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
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
	return generateSessionTitlesWithEndpoint(s, s.operationContext(), sessionID, rejectedTitles, "")
}

func generateSessionTitlesWithEndpoint(
	s *StudioService,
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

	requestKey := buildTitleGenerationRequestKey(s.configStore, sessionID, rejectedTitles, officialEndpoint)
	return s.sessionMgr.runTitleGeneration(opCtx, sessionID, requestKey, func() ([]string, error) {
		return executeSessionTitleGeneration(s, opCtx, sessionID, rejectedTitles, officialEndpoint)
	})
}

func buildTitleGenerationRequestKey(
	configStore *store.ConfigStore,
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) string {
	var cfg model.AppConfig
	if configStore != nil {
		if snap := configStore.ReadOnlySnapshot(); snap != nil {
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

func executeSessionTitleGeneration(
	s *StudioService,
	opCtx context.Context,
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) ([]string, error) {
	root, hasRoot := sessionRootFor(s, sessionID)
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

	currentTitle := sessionCurrentTitle(s, sessionID, root)
	contextText := extractSessionTitleInputContext(s, opCtx, sessionID, currentTitle, root, isZh)
	if strings.TrimSpace(contextText) == "" {
		return nil, fmt.Errorf("%s", hudLocalizedText(lang, "没有可用于生成标题的会话内容", "No session content available for title generation"))
	}

	opt, err := selectedAuxiliaryModelOption(s, cfg, cfg.AITitleModel, auxiliaryPurposeSessionTitle)
	if err != nil {
		return nil, err
	}
	selected := opt.ID

	started := time.Now()
	operationID := uuid.NewString()
	clientSource := "Studio"
	forceLocalProxy := opt.GroupName == "BYOK"
	execCtx := prepareAuxiliaryExecution(s, opCtx, selected, sessionID, clientSource, forceLocalProxy)
	defer func() { releaseAuxiliaryReservation(s, execCtx.takeReservation()) }()

	if !forceLocalProxy && execCtx.Account == nil && len(execCtx.Accounts) == 0 && execCtx.NoAccountReason != "" {
		cause := fmt.Errorf("%s", execCtx.NoAccountReason)
		recordSessionTitleAttempt(s, sessionID, clientSource, operationID, session.AuxiliaryTextAttempt{
			StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
		}, "", execCtx.Decision, execCtx.HostAccountEmail)
		return nil, cause
	}

	attempts := 0
	onAttempt := newSessionTitleAttemptRecorder(s, sessionID, clientSource, operationID, &attempts, &execCtx)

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
		TitleRequest:       titleReq,
		ModelID:            selected,
		ConversationID:     sessionID,
		Language:           lang,
		IsZh:               isZh,
		Account:            execCtx.Account,
		Accounts:           execCtx.Accounts,
		PreselectedAccount: execCtx.PreselectedAccount,
		Quotas:             execCtx.Quotas,
		OfficialModels:     execCtx.OfficialModels,
		LookupPlaceholder:  execCtx.LookupPlaceholder,
		HTTPClient:         execCtx.HTTPClient,
		ClientForAccount:   execCtx.ClientForAccount,
		WriteProjectID:     execCtx.WriteProjectID,
		UserAgentProvider:  s.officialUserAgentProvider,
		OfficialEndpoint:   strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL:  execCtx.LocalProxyBaseURL,
		ForceLocalProxy:    execCtx.ForceLocalProxy,
		ClientSource:       clientSource,
		OperationID:        operationID,
		OnAttempt:          onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			cause := err
			if opCtx.Err() != nil {
				cause = opCtx.Err()
			}
			recordSessionTitleAttempt(s, sessionID, clientSource, operationID, session.AuxiliaryTextAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
			}, "", execCtx.Decision, execCtx.HostAccountEmail)
		}
		source, message := auxiliaryActivityError(studioAuxLogSpecSessionTitle, err, 0)
		log.Printf("[Title] 会话标题生成失败 (%s): %s", source, message)
		return nil, err
	}
	return titles, nil
}

func newSessionTitleAttemptRecorder(
	s *StudioService,
	sessionID, clientSource, operationID string,
	attempts *int,
	execCtx *auxiliaryExecutionContext,
) func(session.AuxiliaryTextAttempt) {
	return func(attempt session.AuxiliaryTextAttempt) {
		*attempts++
		reportAuxiliaryUpstreamFeedback(s, attempt, execCtx.takeReservation())
		if !shouldRecordAuxiliaryAttempt(attempt) {
			return
		}
		generatedTitle := ""
		if attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400 && len(attempt.ResponseBody) > 0 {
			if parsed := session.ParseLlmTitleResponse(string(attempt.ResponseBody)); len(parsed) > 0 {
				generatedTitle = parsed[0]
			}
		}
		recordSessionTitleAttempt(s, sessionID, clientSource, operationID, attempt, generatedTitle, execCtx.Decision, execCtx.HostAccountEmail)
	}
}

// sessionRootFor 定位会话所在的物理根目录（App / IDE / CLI），优先 O(1) 唯一物理文件直查。
func sessionRootFor(s *StudioService, sessionID string) (sessionRoot, bool) {
	if !session.IsValidSessionID(sessionID) {
		return sessionRoot{}, false
	}
	var matched sessionRoot
	matchCount := 0
	for _, root := range sessionRoots(s) {
		if root.rootDir == "" || session.LoadDeletedSessionIDs(root.rootDir)[sessionID] {
			continue
		}
		if custom, _ := readSessionCustomMeta(s, sessionID, root); custom.IsSubagent {
			continue
		}
		brainDir := filepath.Join(root.rootDir, "brain", sessionID)
		transcriptPath := session.ResolveTranscriptPath(brainDir)
		if transcriptPath != "" && s.sessionMgr.transcriptHasSubagentMarker(transcriptPath) {
			continue
		}
		if session.HasConversationStoreFile(root.rootDir, sessionID) || transcriptPath != "" {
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

func extractSessionTitleInputContext(s *StudioService, ctx context.Context, sessionID, currentTitle string, root sessionRoot, isZh bool) string {
	brainDir := filepath.Join(root.rootDir, "brain", sessionID)
	cliHistory := filepath.Join(filepath.Dir(root.rootDir), "antigravity-cli", "history.jsonl")
	contextText := session.ExtractTitleContext(session.TitleContextOptions{
		Ctx:                ctx,
		TranscriptPath:     session.ResolveTranscriptPath(brainDir),
		TranscriptFullPath: filepath.Join(brainDir, ".system_generated", "logs", "transcript_full.jsonl"),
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
		contextText = fallbackSessionPrompt(s.paths, sessionID)
	}
	return contextText
}

// sessionCurrentTitle 读取会话当前标题（结合宿主实时注解/索引与自定义标题更新时间裁决）。
func sessionCurrentTitle(s *StudioService, sessionID string, root sessionRoot) string {
	custom, _ := readSessionCustomMeta(s, sessionID, root)
	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, sessionID)

	rowTitle, rowModMs := session.QuerySummaryTitle(filepath.Join(root.rootDir, "conversation_summaries.db"), sessionID)

	var indexTitle string
	var indexModMs int64
	pbPath := session.JetboxSummariesProtoPath(root.rootDir, root.sourceType)
	if session.FileExists(pbPath) {
		indexModMs = session.LatestFileModTimeMillis(pbPath)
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
func sessionWorkspaceName(s *StudioService, sessionID string, root sessionRoot) string {
	if custom, _ := readSessionCustomMeta(s, sessionID, root); strings.TrimSpace(custom.Workspace) != "" {
		return filepath.Base(custom.Workspace)
	}
	if workspace := session.ReadSessionDBWorkspace(session.ConversationDBPath(root.rootDir, sessionID)); workspace != "" {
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

func learnStoredAccountQuotas(accountStore *store.AccountStore) {
	if accountStore == nil {
		return
	}
	reg := store.DefaultOfficialIdentityRegistry()
	if reg == nil {
		return
	}
	quotas := accountStore.GetQuotas()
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

func effectiveOfficialCatalogSnapshot(s *StudioService) model.OfficialCatalogSnapshot {
	if s == nil {
		return model.OfficialCatalogSnapshot{}
	}
	if s.catalogProbe != nil && s.catalogProbe.HasData() {
		return s.catalogProbe.Snapshot()
	}
	if cached, ok := readOfficialCatalogCache(s); ok {
		if snap, err := catalog.ParseCatalogSnapshot(cached.Body); err == nil && cached.Source == officialCatalogSource(s) {
			return snap
		}
	}
	return model.OfficialCatalogSnapshot{}
}

// resolvePreferredAdviceModelID 动态选取网络诊断 AI 建议使用的模型（复用共享辅助模型目录），无可用模型时返回空串。
func resolvePreferredAdviceModelID(s *StudioService, preferred string) string {
	if cleaned := strings.TrimSpace(preferred); cleaned != "" {
		return cleaned
	}
	if s != nil {
		options := auxiliaryModelOptionsFromConfig(s)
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
