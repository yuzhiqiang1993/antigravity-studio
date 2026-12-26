package assistance

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
)

func (g *OptimizeGuard) beginPrediction(key string, cancel context.CancelFunc) bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.predicted == nil {
		g.predicted = make(map[string]time.Time)
		g.predicting = make(map[string]context.CancelFunc)
	}
	now := time.Now()
	pruneOptimizeCooldownMap(g.predicted, now, time.Minute)
	if _, seen := g.predicted[key]; seen || len(g.predicting) >= 2 || len(g.predicted) >= 128 {
		return false
	}
	g.predicted[key] = now
	g.predicting[key] = cancel
	return true
}

func (g *OptimizeGuard) finishPrediction(key string) {
	g.mu.Lock()
	delete(g.predicting, key)
	g.mu.Unlock()
}

// CancelPredictions 在关闭开关或变更模型后立即终止在途请求。
func (g *OptimizeGuard) CancelPredictions() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, cancel := range g.predicting {
		cancel()
	}
}

func containsHardPredictionSecret(text string) bool {
	return strings.Contains(text, "PRIVATE KEY-----") ||
		redactBearerRe.MatchString(text) ||
		redactKnownKeyRe.MatchString(text)
}

func sanitizePredictionTurns(turns []sessions.PredictionTurn) ([]sessions.PredictionTurn, bool) {
	out := make([]sessions.PredictionTurn, len(turns))
	for i, turn := range turns {
		if containsHardPredictionSecret(turn.User) || containsHardPredictionSecret(turn.Assistant) {
			return nil, false
		}
		out[i] = sessions.PredictionTurn{
			User:      redactOptimizeContext(turn.User),
			Assistant: redactOptimizeContext(turn.Assistant),
		}
	}
	return out, true
}

// PredictPrompt 只返回可展示的文字；pending 为 true 表示转录尚未落盘最终答复，可供调用方短暂补查。
func (s *Service) PredictPrompt(ctx context.Context, id string, sinceMs int64) (string, bool) {
	if s.Config == nil || s.Config.GetComposerConfig().DisablePromptPrediction {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, model.PromptPredictionTimeout)
	defer cancel()
	history, pending := s.Sessions.PredictionInput(ctx, id, sinceMs)
	if history == nil {
		return "", pending
	}
	if !s.Guard.beginPrediction(history.Key, cancel) {
		return "", false
	}
	defer s.Guard.finishPrediction(history.Key)
	cfg := s.readConfig()
	if cfg.ComposerHUD.DisablePromptPrediction || ctx.Err() != nil {
		return "", false
	}
	selected := model.FirstNonEmptyTrimmed(cfg.ComposerHUD.PredictionModel, cfg.ComposerHUD.OptimizeModel)
	opt, err := s.SelectPrompt(cfg, selected)
	if err != nil {
		return "", false
	}
	safeTurns, ok := sanitizePredictionTurns(history.Turns)
	if !ok {
		return "", false
	}
	input, err := json.Marshal(safeTurns)
	if err != nil || ctx.Err() != nil || !history.Current() {
		return "", false
	}
	text := s.generatePrediction(ctx, id, opt, cfg.Language, string(input))
	if ctx.Err() != nil || !history.Current() || redactOptimizeContext(text) != text {
		return "", false
	}
	return text, false
}

func (s *Service) generatePrediction(ctx context.Context, id string, opt model.TitleModelOption, lang, input string) string {
	client, operation := promptOptimizeClientSource(ctx), uuid.NewString()
	exec := s.prepareExecution(ctx, opt.ID, id, client, operation, "", opt.GroupName == "BYOK")
	defer func() { s.releaseReservation(exec.takeReservation()) }()
	if ctx.Err() != nil || exec.missingAccountCause() != nil {
		return ""
	}
	text, err := auxiliary.PredictPrompt(ctx, auxiliary.AuxiliaryTextRequest{
		ModelID: opt.ID, UserInput: input, ConversationID: id, Language: lang,
		AuxiliaryExecution: exec.AuxiliaryExecution,
		OnAttempt: func(attempt auxiliary.AuxiliaryTextAttempt) {
			// 自动请求失败时仅保留账号级停用标志，避免上游回显的会话进入账号状态。
			if !attempt.LocalProxy && quota.IsFatalAccountProbeError(string(attempt.ResponseBody), attempt.StatusCode) {
				attempt.ResponseBody = []byte("TOS_VIOLATION / SERVICE_DISABLED")
			}
			if exec.Decision == nil || exec.Decision.ReasonCode != model.ReasonPoolDisabledUseHost {
				s.ReportFeedback(attempt, exec.takeReservation())
			}
			if shouldRecordAuxiliaryAttempt(attempt) {
				s.recordAttempt(predictionLog(), id, client, operation, attempt, "", exec.Decision, exec.HostAccountEmail)
			}
		},
	})
	if err != nil {
		return ""
	}
	return text
}
