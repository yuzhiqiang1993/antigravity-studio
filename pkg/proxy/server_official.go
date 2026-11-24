package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func (s *Server) handleOfficialRequest(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	newOfficialPipeline(s, w, r).run()
}

// applyOfficialActivityAttribution 复用执行时捕获的身份，不在终态重新解析路由。
// 空串显式表示未知/已清除，防止前端合并同一请求时沿用上一账号的决策。
func applyOfficialActivityAttribution(log *model.ActivityLog, attribution model.SessionAttribution) {
	identity, _ := json.Marshal(map[string]string{
		"requested_model_id": attribution.RequestedModelID,
		"upstream_model_id":  attribution.UpstreamModelID,
		"response_model_id":  attribution.ResponseModelID,
	})
	identityJSON := string(identity)
	log.ModelIdentityJSON = &identityJSON
	log.RoutingStrategy = nonEmptyString(attribution.RoutingStrategy)

	var metadata map[string]any
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &metadata)
	}
	if metadata == nil {
		metadata = make(map[string]any)
	}
	if _, ok := metadata["usage_complete"]; !ok {
		metadata["usage_complete"] = false
		metadata["usage_semantics_version"] = 1
		metadata["pricing_matched"] = false
		metadata["cost_lower_bound"] = true
	}
	metadata["requested_model_id"] = attribution.RequestedModelID
	metadata["upstream_model_id"] = attribution.UpstreamModelID
	metadata["response_model_id"] = attribution.ResponseModelID
	metadata["routing_strategy"] = attribution.RoutingStrategy
	if attribution.DecisionReasonCode != "" {
		metadata["decision_reason_code"] = attribution.DecisionReasonCode
	} else {
		delete(metadata, "decision_reason_code")
	}
	metadata["decision_reason"] = attribution.DecisionReason
	delete(metadata, "relay_category")
	raw, _ := json.Marshal(metadata)
	metadataJSON := string(raw)
	log.ExtraMetadataJSON = &metadataJSON
}

func accountEmailOf(acc *model.AccountInfo) string {
	if acc == nil {
		return "官方直连"
	}
	return acc.Profile.Email
}

const (
	maxTransientCooldownHorizon = 16 * time.Second
	maxPreflightRateLimitWait   = 5 * time.Second
	transientRateLimitPollStep  = 200 * time.Millisecond
)

// waitAndReselectTransientRateLimited 在池中合格账号仅因瞬时 429 冷却或断路器退避暂不可用时，
// 执行有上界的短窗口等待并重选，使有真实额度的账号在冷却解冻后继续完成请求，
// 或在后台 429 配额刷新确认真实耗尽后立即退出等待。
func (s *Server) waitAndReselectTransientRateLimited(ctx context.Context, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	if s.accountPool == nil || ctx.Err() != nil {
		return nil, nil
	}
	wait := s.accountPool.TransientRateLimitWait(dCtx)
	if wait <= 0 || wait > maxTransientCooldownHorizon {
		return nil, nil
	}
	budget := min(wait+50*time.Millisecond, maxPreflightRateLimitWait)
	deadline := time.Now().Add(budget)

	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return s.accountPool.SelectAccountWithContext(ctx, dCtx)
		}
		step := min(transientRateLimitPollStep, remaining)
		timer := time.NewTimer(step)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil
		case <-timer.C:
		}
		decision, err := s.accountPool.SelectAccountWithContext(ctx, dCtx)
		if err != nil || (decision != nil && decision.SelectedAccount != nil) {
			return decision, err
		}
		nextWait := s.accountPool.TransientRateLimitWait(dCtx)
		if nextWait <= 0 || nextWait > maxTransientCooldownHorizon {
			return nil, nil
		}
	}
}

func (s *Server) triggerQuotaRefreshOn429(accountID, modelID string, since time.Time) {
	if strings.TrimSpace(accountID) == "" {
		return
	}
	// 配额已按真实余量确认清零时无需再刷，避免每轮 429 都打一次配额接口。
	// 不能用展示百分比判断：0.4% 会显示为 0%，但严格准入仍会放行，跳过刷新会导致同号反复 429。
	if s.accountStore != nil {
		if snap, ok := s.accountStore.GetQuotaSnapshot(accountID); ok {
			if pool.HasDepletedQuotaBucket(&snap, pool.ResolveQuotaScope(&snap, modelID)) {
				return
			}
		}
	}
	s.emitQuotaRefresh(accountID, since)
}

func (s *Server) emitQuotaRefresh(accountID string, since time.Time) {
	if strings.TrimSpace(accountID) == "" {
		return
	}
	s.mu.RLock()
	trigger := s.quotaRefreshTrigger
	s.mu.RUnlock()
	if trigger != nil {
		trigger(accountID, since)
	}
}
