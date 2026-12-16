package service

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hud"
)

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return optimizePromptWithEndpoint(s, s.operationContext(), req, "")
}

func validatePromptOptimizeInput(
	s *StudioService,
	appCfg model.AppConfig,
	lang string,
	req model.PromptOptimizeRequest,
) (rawText, style, convID string, opt model.TitleModelOption, err error) {
	rawText = strings.TrimSpace(req.Text)
	if rawText == "" {
		return "", "", "", opt, errors.New(model.LocalizedText(lang, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	if utf8.RuneCountInString(rawText) > model.PromptOptimizeMaxRunes || len(rawText) > model.PromptOptimizeMaxBytes {
		return "", "", "", opt, errors.New(model.LocalizedText(lang,
			"待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
			"Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry"))
	}
	composerCfg := model.NormalizeComposerHUDConfig(appCfg.ComposerHUD)

	style = strings.TrimSpace(string(req.Style))
	if style == "" {
		style = string(composerCfg.OptimizeStyle)
	}
	var convValid bool
	convID, convValid = hud.NormalizeConversationID(req.ConversationID)
	if !convValid {
		return "", "", "", opt, errors.New(model.LocalizedText(lang, "会话 ID 格式非法", "Invalid conversation ID"))
	}
	selected := strings.TrimSpace(req.ModelID)
	if selected == "" {
		selected = composerCfg.OptimizeModel
	} else if composerCfg.OptimizeModel != "" && selected != composerCfg.OptimizeModel {
		return "", "", "", opt, errors.New(model.LocalizedText(lang, "请求的模型与设置中的提示词优化模型不一致，请刷新后重试", "The requested model differs from the saved optimization model; refresh and retry"))
	}

	opt, err = selectedOptimizeOption(s, appCfg, selected)
	if err != nil {
		return "", "", "", opt, err
	}
	return rawText, style, convID, opt, nil
}

func optimizePromptWithEndpoint(
	s *StudioService,
	ctx context.Context,
	req model.PromptOptimizeRequest,
	officialEndpoint string,
) (*model.PromptOptimizeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, model.PromptOptimizeTimeout)
	defer cancel()
	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}
	lang := model.NormalizeHUDLanguage(appCfg.Language)
	rawText, style, convID, opt, err := validatePromptOptimizeInput(s, appCfg, lang, req)
	if err != nil {
		return nil, err
	}
	selected := opt.ID
	forceLocalProxy := opt.GroupName == "BYOK"
	releaseSlot, guardErr := s.optimizeGuard.acquireOfficialOptimizeSlot(opCtx, convID, lang)
	if guardErr != nil {
		return nil, guardErr
	}
	applyCooldown := false
	defer func() { releaseSlot(applyCooldown) }()
	started := time.Now()
	operationID := uuid.NewString()
	clientSource := promptOptimizeClientSource(ctx)
	execCtx := prepareAuxiliaryExecution(s, opCtx, selected, convID, clientSource, forceLocalProxy)
	defer func() { releaseAuxiliaryReservation(s, execCtx.takeReservation()) }()

	if cause := auxiliaryMissingAccountCause(execCtx, forceLocalProxy); cause != nil {
		recordPromptOptimizeAttempt(s, convID, clientSource, operationID, auxiliary.PromptOptimizeAttempt{
			StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
		}, execCtx.Decision, execCtx.HostAccountEmail)
		return nil, cause
	}

	attempts := 0
	onAttempt := func(attempt auxiliary.PromptOptimizeAttempt) {
		attempts++
		reportAuxiliaryUpstreamFeedback(s, attempt, execCtx.takeReservation())
		if shouldRecordAuxiliaryAttempt(attempt) {
			recordPromptOptimizeAttempt(s, convID, clientSource, operationID, attempt, execCtx.Decision, execCtx.HostAccountEmail)
		}
	}

	out, err := auxiliary.OptimizePrompt(opCtx, auxiliary.PromptOptimizeRequest{
		Text:               rawText,
		Style:              style,
		ModelID:            selected,
		ConversationID:     convID,
		Language:           lang,
		AuxiliaryExecution: execCtx.execution(s.officialUserAgentProvider, strings.TrimSpace(officialEndpoint), clientSource, operationID),
		OnAttempt:          onAttempt,
	})
	if err != nil {
		if attempts > 0 && !errors.Is(err, context.Canceled) && !errors.Is(opCtx.Err(), context.Canceled) {
			applyCooldown = true
		}
		if attempts == 0 {
			recordPromptOptimizeAttempt(s, convID, clientSource, operationID, auxiliary.PromptOptimizeAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: auxiliaryUnattemptedCause(err, opCtx),
			}, execCtx.Decision, execCtx.HostAccountEmail)
		}
		source, message := auxiliaryActivityError(studioAuxLogSpecPromptOptimize, err, 0)
		log.Printf("[ComposerHUD] 提示词优化失败 (%s): %s", source, message)
		return nil, err
	}
	applyCooldown = true
	return out.ToModel(), nil
}
