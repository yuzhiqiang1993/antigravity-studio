package assistance

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (s *Service) GenerateSessionTitles(
	ctx context.Context,
	sessionID string,
	rejectedTitles []string,
) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, model.PromptOptimizeTimeout)
	defer cancel()

	requestKey := buildTitleGenerationRequestKey(s.readConfig(), sessionID, rejectedTitles)
	return s.Sessions.State.RunTitleGeneration(opCtx, sessionID, requestKey, func() ([]string, error) {
		return s.generateTitles(opCtx, sessionID, rejectedTitles)
	})
}

func buildTitleGenerationRequestKey(
	cfg model.AppConfig,
	sessionID string,
	rejectedTitles []string,
) string {
	normalizedRejected := make([]string, 0, len(rejectedTitles))
	for _, item := range rejectedTitles {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			normalizedRejected = append(normalizedRejected, trimmed)
		}
	}
	key := struct {
		SessionID, Language, ModelID string
		Rejected                     []string
	}{strings.TrimSpace(sessionID), model.NormalizeHUDLanguage(cfg.Language), strings.TrimSpace(cfg.AITitleModel), normalizedRejected}
	payload, _ := json.Marshal(key)
	return string(payload)
}

func (s *Service) generateTitles(
	opCtx context.Context,
	sessionID string,
	rejectedTitles []string,
) ([]string, error) {
	catalog := s.Sessions
	root, hasRoot := catalog.TitleRoot(sessionID)
	if !hasRoot {
		return nil, fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
	}

	cfg := s.readConfig()
	lang := model.NormalizeHUDLanguage(cfg.Language)
	isZh := !model.IsEnglishLanguage(lang)

	currentTitle := catalog.CurrentTitle(sessionID, root)
	contextText := catalog.TitleInput(opCtx, sessionID, currentTitle, root, isZh)
	if strings.TrimSpace(contextText) == "" {
		return nil, fmt.Errorf("%s", model.LocalizedText(lang, "没有可用于生成标题的会话内容", "No session content available for title generation"))
	}

	opt, err := s.SelectTitle(cfg, cfg.AITitleModel)
	if err != nil {
		return nil, err
	}
	selected := opt.ID

	started := time.Now()
	operationID := uuid.NewString()
	clientSource := "Studio"
	forceLocalProxy := opt.GroupName == "BYOK"
	execCtx := s.prepareExecution(opCtx, selected, sessionID, clientSource, operationID, "", forceLocalProxy)
	defer func() { s.releaseReservation(execCtx.takeReservation()) }()

	if cause := execCtx.missingAccountCause(); cause != nil {
		s.recordTitleAttempt(sessionID, clientSource, operationID, auxiliary.AuxiliaryTextAttempt{
			StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
		}, "", execCtx.Decision, execCtx.HostAccountEmail)
		return nil, cause
	}

	attempts := 0
	onAttempt := s.titleRecorder(sessionID, clientSource, operationID, &attempts, &execCtx)

	titleReq := auxiliary.TitleRequest{
		Conversation:   contextText,
		CurrentTitle:   currentTitle,
		RejectedTitles: rejectedTitles,
		RequestedCount: 4,
	}
	if len(rejectedTitles) > 0 {
		if isZh {
			titleReq.RetryInstruction = "上一批候选已被拒绝，请围绕会话真正的核心主题换更精准、具体的角度重新给出 4 个新候选，避免空泛套话或偏移到枝节，严格排除 currentTitle 与 rejectedTitles。"
		} else {
			titleReq.RetryInstruction = "The previous candidates were rejected. Generate 4 fresh, more specific titles focused on the session's true main work from sharper angles, avoiding vague phrasing or side tangents, and strictly excluding currentTitle and rejectedTitles."
		}
	}

	titles, err := auxiliary.GenerateTitles(opCtx, auxiliary.SessionTitleGenerationRequest{
		TitleRequest:       titleReq,
		ModelID:            selected,
		ConversationID:     sessionID,
		Language:           lang,
		IsZh:               isZh,
		AuxiliaryExecution: execCtx.AuxiliaryExecution,
		OnAttempt:          onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			s.recordTitleAttempt(sessionID, clientSource, operationID, auxiliary.AuxiliaryTextAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: auxiliaryUnattemptedCause(err, opCtx),
			}, "", execCtx.Decision, execCtx.HostAccountEmail)
		}
		source, message := auxiliaryActivityError(titleLog(), err, 0)
		log.Printf("[Title] 会话标题生成失败 (%s): %s", source, message)
		return nil, err
	}
	return titles, nil
}

func (s *Service) titleRecorder(
	sessionID, clientSource, operationID string,
	attempts *int,
	execCtx *executionContext,
) func(auxiliary.AuxiliaryTextAttempt) {
	return func(attempt auxiliary.AuxiliaryTextAttempt) {
		*attempts++
		s.ReportFeedback(attempt, execCtx.takeReservation())
		if !shouldRecordAuxiliaryAttempt(attempt) {
			return
		}
		generatedTitle := ""
		if attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400 && len(attempt.ResponseBody) > 0 {
			if parsed := auxiliary.ParseLlmTitleResponse(string(attempt.ResponseBody)); len(parsed) > 0 {
				generatedTitle = parsed[0]
			}
		}
		s.recordTitleAttempt(sessionID, clientSource, operationID, attempt, generatedTitle, execCtx.Decision, execCtx.HostAccountEmail)
	}
}
