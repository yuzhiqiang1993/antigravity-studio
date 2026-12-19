package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
	return s.sessionMgr.RunTitleGeneration(opCtx, sessionID, requestKey, func() ([]string, error) {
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
	key := struct {
		SessionID, Language, ModelID, Endpoint string
		Rejected                               []string
	}{strings.TrimSpace(sessionID), model.NormalizeHUDLanguage(cfg.Language), strings.TrimSpace(cfg.AITitleModel), strings.TrimSpace(officialEndpoint), normalizedRejected}
	payload, _ := json.Marshal(key)
	return string(payload)
}

func executeSessionTitleGeneration(
	s *StudioService,
	opCtx context.Context,
	sessionID string,
	rejectedTitles []string,
	officialEndpoint string,
) ([]string, error) {
	catalog := s.sessions()
	root, hasRoot := catalog.TitleRoot(sessionID)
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

	currentTitle := catalog.CurrentTitle(sessionID, root)
	contextText := catalog.TitleInput(opCtx, sessionID, currentTitle, root, isZh)
	if strings.TrimSpace(contextText) == "" {
		return nil, fmt.Errorf("%s", model.LocalizedText(lang, "没有可用于生成标题的会话内容", "No session content available for title generation"))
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

	if cause := auxiliaryMissingAccountCause(execCtx, forceLocalProxy); cause != nil {
		recordSessionTitleAttempt(s, sessionID, clientSource, operationID, auxiliary.AuxiliaryTextAttempt{
			StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
		}, "", execCtx.Decision, execCtx.HostAccountEmail)
		return nil, cause
	}

	attempts := 0
	onAttempt := newSessionTitleAttemptRecorder(s, sessionID, clientSource, operationID, &attempts, &execCtx)

	titleReq := auxiliary.TitleRequest{
		Conversation:   contextText,
		CurrentTitle:   currentTitle,
		RejectedTitles: rejectedTitles,
		RequestedCount: 4,
	}
	if len(rejectedTitles) > 0 {
		titleReq.RetryInstruction = "上一批候选已被拒绝，请补充 4 个新候选。已拒绝项已加入 rejectedTitles，请严格遵守长度、语言与排除规则。"
	}

	titles, err := auxiliary.GenerateTitles(opCtx, auxiliary.SessionTitleGenerationRequest{
		TitleRequest:       titleReq,
		ModelID:            selected,
		ConversationID:     sessionID,
		Language:           lang,
		IsZh:               isZh,
		AuxiliaryExecution: execCtx.execution(s.officialUserAgentProvider, strings.TrimSpace(officialEndpoint), clientSource, operationID),
		OnAttempt:          onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			recordSessionTitleAttempt(s, sessionID, clientSource, operationID, auxiliary.AuxiliaryTextAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: auxiliaryUnattemptedCause(err, opCtx),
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
) func(auxiliary.AuxiliaryTextAttempt) {
	return func(attempt auxiliary.AuxiliaryTextAttempt) {
		*attempts++
		reportAuxiliaryUpstreamFeedback(s, attempt, execCtx.takeReservation())
		if !shouldRecordAuxiliaryAttempt(attempt) {
			return
		}
		generatedTitle := ""
		if attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400 && len(attempt.ResponseBody) > 0 {
			if parsed := auxiliary.ParseLlmTitleResponse(string(attempt.ResponseBody)); len(parsed) > 0 {
				generatedTitle = parsed[0]
			}
		}
		recordSessionTitleAttempt(s, sessionID, clientSource, operationID, attempt, generatedTitle, execCtx.Decision, execCtx.HostAccountEmail)
	}
}

func learnStoredAccountQuotas(reg *store.OfficialIdentityRegistry, accountStore *store.AccountStore) {
	if accountStore == nil {
		return
	}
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
			if !variant.Enabled || variant.Fast {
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
