package pool

import (
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// selectLastGaspFallback 绝境保底（榨干模式）
//  1. 优先在备用号中挑选剩余比例最大者，尽量避免先把宿主登录主号榨干到 0% 导致客户端锁定发送；
//  2. 无可用备用号时，再回退宿主主号仍有正余额兜底；
//  3. 全池余额为零/全部限流时返回 nil，绝不强行使用耗尽账号。
func (p *AccountPool) selectLastGaspFallback(
	host *model.AccountInfo,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	cfg model.AccountPoolRelayConfig,
	dCtx model.AccountDecisionContext,
) *model.AccountSelectionDecision {
	// Exclude before any fallback candidate can acquire a half-open reservation.
	allAccounts = excludeFailedAccounts(allAccounts, dCtx)
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	hostID := ""
	if host != nil {
		hostID = host.ID
	}
	// 绝境保底沿用统一准入的 Stage 1–3 与排除名单，额度门槛放宽为「仍有正余额」。
	opts := AdmissionOptions{
		ModelID:            dCtx.ModelID,
		RoutingModelID:     routingID,
		QuotaFamily:        quotaFamily,
		HostAccountID:      hostID,
		ActiveHostMap:      buildActiveHostAccountMap(dCtx.ActiveHostIDs, true),
		ExcludedMap:        buildExcludedAccountMap(cfg.ExcludedAccountIDs),
		PoolQuotas:         quotas,
		Tracker:            p.cooldownTracker,
		Breaker:            p.circuitBreaker,
		ExcludeActiveHosts: true,
	}
	activeStrategy := effectivePoolStrategy(cfg, p.GetStrategy())

	candidates := rankLastGaspBackupCandidates(allAccounts, hostID, opts, dCtx)
	for i := range candidates {
		cand := &candidates[i]
		decision := &model.AccountSelectionDecision{
			SelectedAccount: cand,
			Strategy:        activeStrategy,
			IsRelayed:       true,
			ReasonCode:      model.ReasonLastGaspBackup,
			Reason:          "Last-gasp fallback to backup with largest remaining quota",
		}
		if p.reserveDecision(decision, quotaFamily) {
			return decision
		}
	}

	if host != nil {
		if _, ok := lastGaspUsableSnapshot(*host, opts, dCtx, false); ok {
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				ReasonCode:      model.ReasonLastGaspHost,
				Reason:          "Last-gasp fallback to host account with remaining quota",
			}
			if p.reserveDecision(decision, quotaFamily) {
				return decision
			}
		}
	}
	return nil
}

func lastGaspUsableSnapshot(
	acc model.AccountInfo,
	opts AdmissionOptions,
	dCtx model.AccountDecisionContext,
	requireRefresh bool,
) (*model.AccountQuotaSnapshot, bool) {
	if accountFailed(acc.ID, dCtx) {
		return nil, false
	}
	if requireRefresh && strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
		return nil, false
	}
	res := EvaluateAccountAdmission(acc, opts)
	if !res.PassedStage3 || res.Rejection == AdmissionRejectedExcluded {
		return nil, false
	}
	return res.Snapshot, HasFiveHourQuotaRemaining(res.Snapshot, opts.QuotaFamily, false)
}

func rankLastGaspBackupCandidates(
	allAccounts []model.AccountInfo,
	hostID string,
	opts AdmissionOptions,
	dCtx model.AccountDecisionContext,
) []model.AccountInfo {
	type fallbackCandidate struct {
		account  model.AccountInfo
		fraction float64
	}
	var fallbackCandidates []fallbackCandidate
	for i := range allAccounts {
		acc := &allAccounts[i]
		if hostID != "" && acc.ID == hostID {
			continue
		}
		snap, ok := lastGaspUsableSnapshot(*acc, opts, dCtx, true)
		if !ok {
			continue
		}
		fallbackCandidates = append(fallbackCandidates, fallbackCandidate{
			account:  *acc,
			fraction: lastGaspFraction(snap, opts.QuotaFamily),
		})
	}
	if len(fallbackCandidates) == 0 {
		return nil
	}
	// 备选按剩余额度比例从大到小稳定排序；若首选处于 HALF_OPEN 且单探针已被并发抢占，
	// 顺延尝试次优备用号，避免单次抢占失败导致绝境保底直接弃权。
	slices.SortStableFunc(fallbackCandidates, func(a, b fallbackCandidate) int {
		if a.fraction != b.fraction {
			if a.fraction > b.fraction {
				return -1
			}
			return 1
		}
		return strings.Compare(a.account.ID, b.account.ID)
	})
	ranked := make([]model.AccountInfo, len(fallbackCandidates))
	for i := range fallbackCandidates {
		ranked[i] = fallbackCandidates[i].account
	}
	return ranked
}

func lastGaspFraction(snap *model.AccountQuotaSnapshot, family string) float64 {
	weekly := FamilyWeeklyQuota(snap, family)
	if len(FamilyFiveHourQuotas(snap, family)) == 0 {
		if weekly != nil {
			return weekly.RemainingFraction
		}
		return 0
	}
	frac := FiveHourFraction(snap, family)
	if weekly != nil && isFiniteFraction(weekly.RemainingFraction) && weekly.RemainingFraction < frac {
		return weekly.RemainingFraction
	}
	return frac
}
