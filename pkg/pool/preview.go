package pool

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// PreviewSelection 根据当前账号、额度和配置草稿模拟首次发送。不等待冷却，不向上游发请求。
func (p *AccountPool) PreviewSelection(ctx context.Context, req model.SelectionPreviewRequest) (model.SelectionPreview, error) {
	var result model.SelectionPreview
	cfg, err := model.NormalizeAccountPoolRelayConfig(req.Config)
	if err != nil {
		return result, err
	}
	accounts, err := p.currentSelectionAccounts()
	if err != nil {
		return result, err
	}
	d := model.AccountDecisionContext{HostAccountID: req.HostAccountID, ModelID: model.NormalizeModelID(req.ModelID), SessionID: strings.TrimSpace(req.SessionID)}
	if d.ModelID == "" || ResolveHostAccount(accounts, d) == nil {
		return result, ErrRoutingDenied
	}
	cfg = model.NormalizeRelayConfigWithAccounts(cfg, accounts)
	var quotas map[string]model.AccountQuotaSnapshot
	if cfg.Enabled {
		p.mu.RLock()
		provider := p.activeHostIDsProvider
		p.mu.RUnlock()
		if provider != nil {
			d.ActiveHostIDs = provider()
		}
		if d.SessionID != "" {
			d.ParentSessionID = p.resolveParentSessionID(d.SessionID)
			d.IsSubagent = d.ParentSessionID != ""
		}
		quotas = p.getQuotas()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	q := p.previewState(cfg, d)
	pipe := q.prepareSelectionPipeline(accounts, quotas, &d, false, cfg)
	decision, err := q.selectPreparedAccount(ctx, accounts, quotas, d, pipe)
	if err != nil && !errors.Is(err, ErrRoutingDenied) {
		return result, err
	}
	if cfg.Enabled && decision == nil && ctx.Err() == nil {
		decision = q.softBypassFromSnapshot(accounts, quotas, d, cfg)
	}
	if decision != nil && decision.SelectedAccount != nil {
		result.SelectedID, result.ReasonCode = decision.SelectedAccount.ID, decision.ReasonCode
	}
	result.Family = ResolveQuotaFamily(d.ModelID)
	candidates := make(map[string]bool, len(pipe.candidates))
	for _, acc := range pipe.candidates {
		candidates[acc.ID] = true
	}
	var opts AdmissionOptions
	var valid bool
	if cfg.Enabled {
		_, opts, valid = prepareCandidateAdmission(q.identities, accounts, quotas, d, cfg, q.cooldownTracker, q.circuitBreaker, strategyAllowsRelaxed(cfg.Strategy), cfg.Strategy != model.StrategyResetFirst)
		if valid {
			result.Family = opts.QuotaFamily
		}
	}
	for _, acc := range accounts {
		row := model.SelectionPreviewEntry{AccountID: acc.ID}
		switch {
		case !cfg.Enabled:
			if acc.ID != result.SelectedID {
				row.Blocked = model.PreviewDirect
			}
		case !valid:
			row.Blocked = model.PreviewModel
		case acc.ID == result.SelectedID || candidates[acc.ID]:
			// 选举副本可能已占用半开探针。只校验该候选的额度层级，不再对其申请租约。
			row.Relaxed = len(accounts) > 1 && IsAccountBelowThreshold(snapshotForAccount(quotas, acc.ID), opts.QuotaFamily, opts.Thresholds)
		default:
			row.Blocked, row.Until = q.explainRejection(acc, opts)
		}
		result.Entries = append(result.Entries, row)
	}
	return result, ctx.Err()
}

func (p *AccountPool) explainRejection(acc model.AccountInfo, opts AdmissionOptions) (string, int64) {
	res := EvaluateAccountAdmission(acc, opts)
	switch res.Rejection {
	case AdmissionRejectedDisabled:
		return model.PreviewDisabled, 0
	case AdmissionRejectedActiveHost:
		return model.PreviewActiveHost, 0
	case AdmissionRejectedProviderOrModel:
		return model.PreviewModel, 0
	case AdmissionRejectedCredential:
		return model.PreviewCredential, 0
	case AdmissionRejectedExcluded:
		return model.PreviewExcluded, 0
	case AdmissionRejectedRoutingBlock:
		blocks := p.inspectPreflightBlocks(acc.ID, res.Snapshot, opts)
		if blocks.modelRejected {
			return model.PreviewModelCooling, 0
		}
		if blocks.cooldown {
			if wait, ok := p.cooldownTracker.RemainingTransientCooldown(acc.ID, opts.QuotaFamily); ok && wait > 0 {
				return model.PreviewCooling, time.Now().Add(wait).Unix()
			}
			return model.PreviewCooling, 0
		}
		return model.PreviewBreaker, 0
	case AdmissionRejectedQuota:
		if HasDepletedQuotaBucket(res.Snapshot, opts.QuotaFamily) {
			return model.PreviewExhausted, 0
		}
		if IsAccountBelowThreshold(res.Snapshot, opts.QuotaFamily, opts.Thresholds) {
			return model.PreviewThreshold, 0
		}
	}
	return model.PreviewQuota, 0
}
