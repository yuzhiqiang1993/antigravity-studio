package hud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (s *Bridge) Handle(
	ctx context.Context,
	hostType model.HostType,
	_ string,
	payloadJSON string,
) (string, error) {
	var req struct {
		Action              string                          `json:"action"`
		ConversationID      string                          `json:"conversationId"`
		ConversationIDAlt   string                          `json:"conversation_id"`
		DOMContextWindow    string                          `json:"domContextWindow"`
		DOMContextWindowAlt string                          `json:"dom_context_window"`
		DOMModelLabel       string                          `json:"domModelLabel"`
		DOMModelLabelAlt    string                          `json:"dom_model_label"`
		PetHash             string                          `json:"petHash"`
		PetHashAlt          string                          `json:"pet_hash"`
		Text                string                          `json:"text"`
		SinceMs             int64                           `json:"sinceMs"`
		EndedMs             int64                           `json:"endedMs"`
		Style               string                          `json:"style"`
		ModelID             string                          `json:"modelId"`
		ModelIDAlt          string                          `json:"model_id"`
		PresetIDs           []string                        `json:"presetIds"`
		PresetIDsAlt        []string                        `json:"preset_ids"`
		Path                string                          `json:"path"`
		Paths               []string                        `json:"paths"`
		FileAction          string                          `json:"fileAction"`
		FileActionAlt       string                          `json:"file_action"`
		AppPath             string                          `json:"appPath"`
		AppPathAlt          string                          `json:"app_path"`
		IncludeApps         bool                            `json:"includeApps"`
		IncludeAppsAlt      bool                            `json:"include_apps"`
		HidePoolQuota       *bool                           `json:"hide_pool_quota"`
		PoolSidebar         *model.ComposerHUDSidebarConfig `json:"pool_sidebar"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &req); err != nil {
		return "", fmt.Errorf("解析 Bridge 请求失败: %w", err)
	}
	rawConvID := model.FirstNonEmptyTrimmed(req.ConversationID, req.ConversationIDAlt)
	domCtxWin := model.FirstNonEmptyTrimmed(req.DOMContextWindow, req.DOMContextWindowAlt)
	domModelLabel := model.FirstNonEmptyTrimmed(req.DOMModelLabel, req.DOMModelLabelAlt)
	petHash := model.FirstNonEmptyTrimmed(req.PetHash, req.PetHashAlt)
	modelID := model.FirstNonEmptyTrimmed(req.ModelID, req.ModelIDAlt)

	cfgStore := s.ConfigStore

	switch strings.TrimSpace(req.Action) {
	case hudBridgeActionGetMetrics:
		return s.handleGetMetrics(ctx, hostType, rawConvID, domCtxWin, domModelLabel, petHash)
	case "predict_prompt":
		return s.handlePredictPrompt(ctx, hostType, rawConvID, req.SinceMs, req.EndedMs)
	case hudBridgeActionOptimize:
		presets := req.PresetIDs
		if len(presets) == 0 {
			presets = req.PresetIDsAlt
		}
		return s.handleOptimizePrompt(ctx, hostType, rawConvID, req.Text, req.Style, modelID, presets)
	case hudBridgeActionFileInspect:
		return handleFileActionInspect(ctx, cfgStore, req.Path, req.IncludeApps || req.IncludeAppsAlt)
	case hudBridgeActionFileRun:
		op := model.FirstNonEmptyTrimmed(req.FileAction, req.FileActionAlt)
		appPath := model.FirstNonEmptyTrimmed(req.AppPath, req.AppPathAlt)
		return handleFileActionRun(ctx, cfgStore, op, req.Path, req.Paths, appPath)
	case hudBridgeActionSaveDisplay:
		return s.handleSaveDisplayPrefs(req.HidePoolQuota, req.PoolSidebar)
	default:
		return "", fmt.Errorf(msgUnsupportedBridgeAction.Text(CurrentLanguage(cfgStore)), req.Action)
	}
}

func (s *Bridge) predictionEnabled(hostType model.HostType) bool {
	return hostType == model.HostTypeApp && s.ConfigStore != nil && !s.ConfigStore.GetComposerConfig().DisablePromptPrediction
}

func (s *Bridge) handlePredictPrompt(
	ctx context.Context,
	hostType model.HostType,
	rawConvID string,
	sinceMs, endedMs int64,
) (string, error) {
	id, valid := model.NormalizeConversationID(rawConvID)
	if !valid || id == "" || !s.predictionEnabled(hostType) || s.Predict == nil || sinceMs < 0 {
		return "{}", nil
	}
	if live := findActiveInFlightSession(s.ProxyServer, id); live != nil && !live.IsRetiring {
		return `{"pending":true}`, nil
	}
	nowMs := time.Now().UnixMilli()
	if step, _, _, ok := readSessionDBLiveStep(s.Deps, id); ok && step != nil {
		// 排队的用户消息(14)或等待用户授权确认(4)一律不预测，避免干扰既定队列与确认流。
		if step.StepType == 14 || step.Status == 4 {
			return "{}", nil
		}
		// 模型仍在流式生成(15)或上下文压缩(23)时，返回 pending 等待片刻补查而非放弃本轮。
		if step.StepType == 15 || step.StepType == 23 {
			return `{"pending":true}`, nil
		}
		lastEndMs := max(endedMs, nowMs)
		// 工具步骤尚在执行或会话库尚未落盘终态时返回 pending，由前端短暂补查接住最终答复。
		if _, _, _, busy := FindValidLocalLiveStep(s.Deps, id, sinceMs, lastEndMs, true, nowMs); busy {
			return `{"pending":true}`, nil
		}
	}
	// 仅信任后端保存的模型及本地转录，页面不能提供提示词、历史或服务商。
	text, pending := s.Predict(ctx, id, sinceMs)
	out, err := json.Marshal(struct {
		Text    string `json:"text,omitempty"`
		Pending bool   `json:"pending,omitempty"`
	}{Text: text, Pending: pending})
	return string(out), err
}

func (s *Bridge) handleGetMetrics(
	ctx context.Context,
	hostType model.HostType,
	rawConvID, domCtxWin, domModelLabel, petHash string,
) (string, error) {
	cfgStore := s.ConfigStore
	convID, ok := model.NormalizeConversationID(rawConvID)
	if !ok {
		return "", errors.New(model.InvalidConversationIDMessage.Text(CurrentLanguage(cfgStore)))
	}
	metrics := BuildMetrics(s.Deps, ctx, hostType, convID, domCtxWin, domModelLabel)
	// 外观与交互开关随当前窗口回复返回，避免混入跨宿主广播快照。
	response := struct {
		*model.ComposerHUDMetrics
		OctopusMode         string                   `json:"octopus_mode,omitempty"`
		ComposerPet         *model.ActiveComposerPet `json:"composer_pet,omitempty"`
		PetLocale           string                   `json:"pet_locale,omitempty"`
		PetSizeScale        int                      `json:"pet_size_scale,omitempty"`
		PetSpeedScale       int                      `json:"pet_speed_scale,omitempty"`
		PetStageThresholds  []int                    `json:"pet_stage_thresholds,omitempty"`
		ReduceMotion        bool                     `json:"reduce_motion,omitempty"`
		PredictionEnabled   bool                     `json:"prediction_enabled"`
		FileActionsEnabled  bool                     `json:"file_actions_enabled"`
		FileActionsPlatform string                   `json:"file_actions_platform,omitempty"`
	}{
		ComposerHUDMetrics:  metrics,
		PredictionEnabled:   s.predictionEnabled(hostType),
		FileActionsEnabled:  isFileActionsEnabled(cfgStore),
		FileActionsPlatform: runtime.GOOS,
	}
	if hostType == model.HostTypeApp && (s.ResolvePet != nil || s.OctopusMode != nil) {
		if cfg := cfgStore.ReadOnlySnapshot(); cfg != nil && !cfg.ComposerHUD.HideOctopus && cfg.ThemeProfile.IsDiscoverAppPluginsEnabled() {
			if s.ResolvePet != nil {
				if pet := s.ResolvePet(s.Paths, petHash); pet != nil {
					response.ComposerPet = pet
					response.OctopusMode = pet.Mode
				}
			} else if s.OctopusMode != nil {
				response.OctopusMode = s.OctopusMode(s.Paths)
			}
			if s.ThemeLocale != nil {
				response.PetLocale = s.ThemeLocale()
			}
			response.PetSizeScale = cfg.ComposerHUD.PetSizeScale
			response.PetSpeedScale = cfg.ComposerHUD.PetSpeedScale
			response.PetStageThresholds = cfg.ComposerHUD.PetStageThresholds
			response.ReduceMotion = response.OctopusMode != "" && cfg.ReduceMotion
		}
	}
	raw, err := json.Marshal(response)
	if err != nil {
		return "", fmt.Errorf("序列化 HUD 指标失败: %w", err)
	}
	return string(raw), nil
}

func (s *Bridge) handleOptimizePrompt(
	ctx context.Context,
	hostType model.HostType,
	rawConvID, text, style, modelID string,
	presetIDs []string,
) (string, error) {
	cfgStore := s.ConfigStore
	// 网页 Main World 调用不信任其自报的 modelId：始终使用设置中保存的模型，
	// 避免默认空配置时被同源脚本任意指定高价或外部模型。
	savedModel := ""
	if cfgStore != nil {
		savedModel = strings.TrimSpace(cfgStore.GetComposerConfig().OptimizeModel)
	}
	if modelID != "" && (savedModel == "" || modelID != savedModel) {
		return "", errors.New(model.OptimizeModelMismatchMessage.Text(CurrentLanguage(cfgStore)))
	}
	// 仅接收后端白名单内的场景预设 ID，忽略任意非白名单字符串，守住安全边界。
	safePresets := model.NormalizePromptOptimizePresetIDs(presetIDs)
	out, err := s.Optimize(ctx, hostType, model.PromptOptimizeRequest{
		Text:           text,
		Style:          style,
		ModelID:        savedModel,
		ConversationID: rawConvID,
		PresetIDs:      safePresets,
	})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("序列化提示词优化结果失败: %w", err)
	}
	return string(raw), nil
}

func (s *Bridge) handleSaveDisplayPrefs(
	hidePoolQuota *bool,
	poolSidebar *model.ComposerHUDSidebarConfig,
) (string, error) {
	if s.ConfigStore == nil || s.UpdateConfig == nil {
		return "", errors.New(msgConfigStoreNotReady.Text(CurrentLanguage(s.ConfigStore)))
	}
	// 白名单限制：仅允许更新侧栏展示布局字段（hide_pool_quota / pool_sidebar），
	// 严禁宿主网页端修改自动注入开关、提示词优化模型、自定义指令或任何安全设置。
	var committed model.ComposerHUDConfig
	if _, err := s.UpdateConfig(func(draft *model.AppConfig) error {
		next := model.NormalizeComposerHUDConfig(draft.ComposerHUD)
		if hidePoolQuota != nil {
			next.HidePoolQuota = *hidePoolQuota
		}
		if poolSidebar != nil {
			cp := *poolSidebar
			next.PoolSidebar = &cp
		}
		next = model.NormalizeComposerHUDConfig(next)
		draft.ComposerHUD = next
		committed = next
		return nil
	}); err != nil {
		return "", err
	}
	s.HUD.EnqueuePush(s.CDPManager, "")
	raw, err := json.Marshal(struct {
		OK            bool                           `json:"ok"`
		HidePoolQuota bool                           `json:"hide_pool_quota,omitempty"`
		PoolSidebar   model.ComposerHUDSidebarConfig `json:"pool_sidebar"`
	}{
		OK:            true,
		HidePoolQuota: committed.HidePoolQuota,
		PoolSidebar:   committed.EffectivePoolSidebar(),
	})
	if err != nil {
		return "", fmt.Errorf("序列化显示配置响应失败: %w", err)
	}
	return string(raw), nil
}
