package hud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (s *Bridge) Handle(
	ctx context.Context,
	hostType model.HostType,
	_ string,
	payloadJSON string,
) (string, error) {
	var req struct {
		Action              string `json:"action"`
		ConversationID      string `json:"conversationId"`
		ConversationIDAlt   string `json:"conversation_id"`
		DOMContextWindow    string `json:"domContextWindow"`
		DOMContextWindowAlt string `json:"dom_context_window"`
		DOMModelLabel       string `json:"domModelLabel"`
		DOMModelLabelAlt    string `json:"dom_model_label"`
		Text                string `json:"text"`
		Style               string `json:"style"`
		ModelID             string `json:"modelId"`
		ModelIDAlt          string `json:"model_id"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &req); err != nil {
		return "", fmt.Errorf("解析 Bridge 请求失败: %w", err)
	}
	rawConvID := model.FirstNonEmptyTrimmed(req.ConversationID, req.ConversationIDAlt)
	domCtxWin := model.FirstNonEmptyTrimmed(req.DOMContextWindow, req.DOMContextWindowAlt)
	domModelLabel := model.FirstNonEmptyTrimmed(req.DOMModelLabel, req.DOMModelLabelAlt)
	modelID := model.FirstNonEmptyTrimmed(req.ModelID, req.ModelIDAlt)

	cfgStore := s.ConfigStore

	switch strings.TrimSpace(req.Action) {
	case hudBridgeActionGetMetrics:
		convID, ok := NormalizeConversationID(rawConvID)
		if !ok {
			return "", hudLocalizedError(cfgStore, "会话 ID 格式非法", "Invalid conversation ID")
		}
		metrics := BuildMetrics(s.Deps, ctx, hostType, convID, domCtxWin, domModelLabel)
		raw, err := json.Marshal(metrics)
		if err != nil {
			return "", fmt.Errorf("序列化 HUD 指标失败: %w", err)
		}
		return string(raw), nil

	case hudBridgeActionOptimize:
		// 网页 Main World 调用不信任其自报的 modelId：始终使用设置中保存的模型，
		// 避免默认空配置时被同源脚本任意指定高价或外部模型。
		savedModel := ""
		if cfgStore != nil {
			savedModel = strings.TrimSpace(cfgStore.GetComposerConfig().OptimizeModel)
		}
		if modelID != "" && (savedModel == "" || modelID != savedModel) {
			return "", hudLocalizedError(cfgStore,
				"请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
				"The requested model differs from the saved optimization model; refresh and retry")
		}
		out, err := s.Optimize(ctx, hostType, model.PromptOptimizeRequest{
			Text:           req.Text,
			Style:          req.Style,
			ModelID:        savedModel,
			ConversationID: rawConvID,
		})
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return "", fmt.Errorf("序列化提示词优化结果失败: %w", err)
		}
		return string(raw), nil
	default:
		return "", hudLocalizedError(
			cfgStore,
			fmt.Sprintf("不支持的 Bridge 操作 %q", req.Action),
			fmt.Sprintf("Unsupported bridge action %q", req.Action),
		)
	}
}

func hudLocalizedError(configStore *store.ConfigStore, zh, en string) error {
	if model.IsEnglishLanguage(CurrentLanguage(configStore)) {
		return errors.New(en)
	}
	return errors.New(zh)
}
