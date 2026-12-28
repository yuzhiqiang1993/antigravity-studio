package assistance

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

func (g *OptimizeGuard) finishPrediction(key string, completed bool) {
	g.mu.Lock()
	delete(g.predicting, key)
	if !completed {
		delete(g.predicted, key)
	}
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

func sanitizePredictionText(text string) (string, bool) {
	if containsHardPredictionSecret(text) {
		return "", false
	}
	return redactOptimizeContext(text), true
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
	completed := false
	defer func() { s.Guard.finishPrediction(history.Key, completed) }()
	cfg := s.readConfig()
	if cfg.ComposerHUD.DisablePromptPrediction || ctx.Err() != nil {
		return "", false
	}
	selected := model.FirstNonEmptyTrimmed(cfg.ComposerHUD.PredictionModel, cfg.ComposerHUD.OptimizeModel)
	opt, err := s.SelectPrompt(cfg, selected)
	if err != nil {
		return "", false
	}
	input, ok := history.FormatSafePromptInput(sanitizePredictionText)
	if !ok || ctx.Err() != nil || !history.Current() {
		return "", false
	}
	text, succeeded := s.generatePrediction(ctx, id, opt, cfg.Language, input)
	if !succeeded || ctx.Err() != nil || !history.Current() {
		return "", false
	}
	completed = true
	if redactOptimizeContext(text) != text {
		return "", false
	}
	return auxiliary.FilterPrediction(text, auxiliary.PredictionFilterContext{
		LastUser:         history.LastUser,
		AlreadyCommitted: history.HasCommit,
		AlreadyPushed:    history.HasPush,
	}), false
}

func (s *Service) generatePrediction(ctx context.Context, id string, opt model.TitleModelOption, lang, input string) (string, bool) {
	client, operation := promptOptimizeClientSource(ctx), uuid.NewString()
	exec := s.prepareExecution(ctx, opt.ID, id, client, operation, "", opt.GroupName == "BYOK")
	defer func() { s.releaseReservation(takeReservation(exec.Decision)) }()
	if ctx.Err() != nil || exec.missingAccountCause() != nil {
		return "", false
	}
	text, err := auxiliary.PredictPrompt(ctx, auxiliary.AuxiliaryTextRequest{
		ModelID: opt.ID, UserInput: input, ConversationID: id, Language: lang,
		AuxiliaryExecution: exec.AuxiliaryExecution,
		OnAttempt: func(attempt auxiliary.AuxiliaryTextAttempt) {
			// 自动请求失败时仅保留账号级停用标志，避免上游回显的会话进入账号状态。
			if !attempt.LocalProxy && model.IsAccountSuspensionResponse(string(attempt.ResponseBody), attempt.StatusCode) {
				attempt.ResponseBody = []byte("TOS_VIOLATION / SERVICE_DISABLED")
			}
			s.ReportFeedback(attempt, exec.Decision)
			if shouldRecordAuxiliaryAttempt(attempt) {
				s.recordAttempt(predictionLog(), id, client, operation, attempt, "", exec.Decision, exec.HostAccountEmail)
			}
		},
	})
	if err != nil {
		return "", false
	}
	return text, true
}
