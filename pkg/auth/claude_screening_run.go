package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// run 执行并发筛查主循环。
func (s *ClaudeScreeningService) run(ctx context.Context, runID uint64, targets []model.AccountInfo, models []ClaudeModelOption, rounds, concurrency, totalSteps int) {
	defer s.finishScreening(runID)

	sem := make(chan struct{}, concurrency)
	breaker := newBatchRiskBreaker()
	var wg sync.WaitGroup

	for i, acc := range targets {
		wg.Add(1)
		go func(idx int, acc model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			routeKey := accountRouteKey(acc)
			if reason := breaker.TrippedReason(routeKey); reason != "" {
				s.markScreeningTripped(runID, acc.ID, reason)
				return
			}
			if idx > 0 && len(targets) > 1 && !waitAccountJitter(ctx) {
				return
			}
			if ctx.Err() != nil {
				return
			}
			if reason := breaker.TrippedReason(routeKey); reason != "" {
				s.markScreeningTripped(runID, acc.ID, reason)
				return
			}
			s.screenOneWithBreaker(ctx, runID, acc, models, rounds, totalSteps, breaker, routeKey)
		}(i, acc)
	}
	wg.Wait()
}

func (s *ClaudeScreeningService) markScreeningTripped(runID uint64, accountID, reason string) {
	s.updateState(runID, accountID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningPending
		st.Message = reason
		return st
	})
}

func (s *ClaudeScreeningService) screenOneWithBreaker(ctx context.Context, runID uint64, acc model.AccountInfo, models []ClaudeModelOption, rounds, totalSteps int, breaker *batchRiskBreaker, routeKey string) {
	effectiveModels := s.resolveAccountClaudeModels(acc, models)
	effectiveTotalSteps := max(len(effectiveModels)*rounds, 1)
	if len(models) == 0 {
		effectiveTotalSteps = totalSteps
	}
	if !s.updateState(runID, acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningTesting
		st.CurrentAttempt = 0
		st.IsRateLimited = false
		st.AssignedStatus = model.ProviderStatusUntested
		st.TotalAttempts = effectiveTotalSteps
		st.Message = "准备测试..."
		return st
	}) {
		return
	}

	onProgress := func(step, total int, msg string) {
		s.updateState(runID, acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.CurrentAttempt = step
			st.TotalAttempts = total
			st.Message = msg
			return st
		})
	}
	var assigned model.ProviderStatus
	var err error
	if s.deps.ScreenAccount == nil {
		assigned, err = s.testAccountClaude(ctx, acc, effectiveModels, rounds, onProgress)
	} else {
		err = s.deps.ScreenAccount(ctx, acc, effectiveModels, rounds, onProgress)
		assigned = claudeModelResult(err)
	}

	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		s.updateState(runID, acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningPending
			st.Message = "测试已中止"
			return st
		})
		return
	}

	if isClaudeQualification(assigned) && s.deps.UpdateClaudeStatus != nil {
		_ = s.deps.UpdateClaudeStatus(acc.ID, assigned)
	}
	if errors.Is(err, errClaudeAccountSuspended) && s.deps.MarkAccountSuspended != nil {
		_ = s.deps.MarkAccountSuspended(acc.ID, err.Error())
	}
	if err != nil {
		switch {
		case errors.Is(err, errClaudeAccountSuspended),
			assigned == model.ProviderStatusUntested && network.HasHTTPStatus(err, http.StatusForbidden):
			breaker.RecordRisk(routeKey)
		case assigned == model.ProviderStatusRateLimited:
			breaker.RecordRateLimit(routeKey)
		}
		s.updateState(runID, acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningFailed
			st.Message = err.Error()
			st.IsRateLimited = assigned == model.ProviderStatusRateLimited
			st.AssignedStatus = assigned
			return st
		})
		return
	}

	breaker.RecordSuccess(routeKey)
	s.updateState(runID, acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningSuccess
		st.CurrentAttempt = effectiveTotalSteps
		st.TotalAttempts = effectiveTotalSteps
		st.Message = formatClaudeScreeningSuccessMessage(effectiveModels, rounds)
		st.AssignedStatus = model.ProviderStatusAvailable
		return st
	})
}

func formatClaudeScreeningSuccessMessage(models []ClaudeModelOption, rounds int) string {
	switch len(models) {
	case 0:
		return fmt.Sprintf("通过 %d 次发信检测，确认稳定可用", rounds)
	case 1:
		return fmt.Sprintf("通过 %s %d 次发信检测，确认稳定可用", models[0].DisplayName, rounds)
	case 2:
		return fmt.Sprintf("通过 %s / %s 共 %d 次发信检测，确认稳定可用", models[0].DisplayName, models[1].DisplayName, len(models)*rounds)
	default:
		return fmt.Sprintf("通过 %s 等 %d 个模型共 %d 次发信检测，确认稳定可用", models[0].DisplayName, len(models), len(models)*rounds)
	}
}
