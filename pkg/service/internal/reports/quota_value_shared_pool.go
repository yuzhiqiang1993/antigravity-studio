package reports

import (
	"math"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	dirtyReasonSharedQuotaPool  = "shared_quota_pool"
	sharedPoolResetToleranceSec = int64(2)
	sharedPoolFractionEpsilon   = 1e-5
)

type sharedPoolObservation struct {
	accountID string
	index     int
	resetSec  int64
	fraction  float64
}

func accountFamilyKey(accountID, family string) string {
	return accountID + "|" + family
}

func hasSharedQuotaPoolReason(reasons []string) bool {
	return slices.Contains(reasons, dirtyReasonSharedQuotaPool)
}

// isSubBasisPointFraction 判断余量是否具备超过万分位（0.01%）的连续浮点精度。
// 仅用连续高精度余量叠加精确重置秒数判定共享池，避免 0/1 或粗步长百分比误伤独立账号。
func isSubBasisPointFraction(f float64) bool {
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0.001 || f >= 0.999 {
		return false
	}
	scaled := f * 10000
	return math.Abs(scaled-math.Round(scaled)) > 1e-4
}

func sharedPoolObservationsMatch(a, b sharedPoolObservation) bool {
	if a.accountID == "" || b.accountID == "" || a.accountID == b.accountID {
		return false
	}
	if a.resetSec <= 0 || b.resetSec <= 0 {
		return false
	}
	diffReset := a.resetSec - b.resetSec
	if diffReset < 0 {
		diffReset = -diffReset
	}
	if diffReset > sharedPoolResetToleranceSec {
		return false
	}
	return math.Abs(a.fraction-b.fraction) <= sharedPoolFractionEpsilon
}

// detectSharedPoolAccountsFromQuotas 扫描各账号实时配额快照，识别在同一模型族下共享上游额度池的账号。
func detectSharedPoolAccountsFromQuotas(quotas map[string]model.AccountQuotaSnapshot) map[string]bool {
	if len(quotas) < 2 {
		return nil
	}
	grouped := make(map[string][]sharedPoolObservation)
	for accID, snap := range quotas {
		if accID == "" || snap.IsError || snap.IsForbidden {
			continue
		}
		cp := snap
		for _, tr := range extractQuotaTracks(&cp) {
			if tr.IsSpecialSubBucket || tr.ResetEpochSec <= 0 || !isSubBasisPointFraction(tr.RemainingFraction) {
				continue
			}
			key := tr.Family + "|" + tr.Window
			grouped[key] = append(grouped[key], sharedPoolObservation{
				accountID: accID,
				resetSec:  tr.ResetEpochSec,
				fraction:  tr.RemainingFraction,
			})
		}
	}
	var shared map[string]bool
	for key, obs := range grouped {
		if len(obs) < 2 {
			continue
		}
		family := key[:len(key)-len(obsWindowSuffix(key))]
		for i := 0; i < len(obs); i++ {
			for j := i + 1; j < len(obs); j++ {
				if !sharedPoolObservationsMatch(obs[i], obs[j]) {
					continue
				}
				if shared == nil {
					shared = make(map[string]bool)
				}
				shared[accountFamilyKey(obs[i].accountID, family)] = true
				shared[accountFamilyKey(obs[j].accountID, family)] = true
			}
		}
	}
	return shared
}

func obsWindowSuffix(key string) string {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '|' {
			return key[i:]
		}
	}
	return ""
}

// detectSharedPoolPeersForAccount 检查目标账号的最新快照是否与其他账号共享同一模型族底层池，
// 返回 family -> 命中的对端账号列表（含自身以外的共享账号）。
func detectSharedPoolPeersForAccount(
	accountID string,
	snap *model.AccountQuotaSnapshot,
	allQuotas map[string]model.AccountQuotaSnapshot,
) map[string][]string {
	if accountID == "" || snap == nil || snap.IsError || snap.IsForbidden || len(allQuotas) < 2 {
		return nil
	}
	mine := make(map[string][]sharedPoolObservation)
	for _, tr := range extractQuotaTracks(snap) {
		if tr.IsSpecialSubBucket || tr.ResetEpochSec <= 0 || !isSubBasisPointFraction(tr.RemainingFraction) {
			continue
		}
		key := tr.Family + "|" + tr.Window
		mine[key] = append(mine[key], sharedPoolObservation{
			accountID: accountID,
			resetSec:  tr.ResetEpochSec,
			fraction:  tr.RemainingFraction,
		})
	}
	if len(mine) == 0 {
		return nil
	}
	var peers map[string][]string
	for peerID, peerSnap := range allQuotas {
		if peerID == "" || peerID == accountID || peerSnap.IsError || peerSnap.IsForbidden {
			continue
		}
		cp := peerSnap
		for _, tr := range extractQuotaTracks(&cp) {
			if tr.IsSpecialSubBucket || tr.ResetEpochSec <= 0 || !isSubBasisPointFraction(tr.RemainingFraction) {
				continue
			}
			key := tr.Family + "|" + tr.Window
			candidates := mine[key]
			if len(candidates) == 0 {
				continue
			}
			peerObs := sharedPoolObservation{
				accountID: peerID,
				resetSec:  tr.ResetEpochSec,
				fraction:  tr.RemainingFraction,
			}
			for _, own := range candidates {
				if sharedPoolObservationsMatch(own, peerObs) {
					if peers == nil {
						peers = make(map[string][]string)
					}
					peers[tr.Family] = appendUniqueReason(peers[tr.Family], peerID)
					break
				}
			}
		}
	}
	return peers
}

// detectSharedPoolSealedIndices 识别历史已封存记录中不同账号在同一周期碰撞高精度余量的共享池样本。
func detectSharedPoolSealedIndices(sealed []quotaledger.QuotaCapacityWindowRecord) map[int]bool {
	if len(sealed) < 2 {
		return nil
	}
	grouped := make(map[string][]sharedPoolObservation)
	addObs := func(idx int, rec quotaledger.QuotaCapacityWindowRecord, frac float64) {
		if !isSubBasisPointFraction(frac) {
			return
		}
		key := rec.Family + "|" + rec.Window
		grouped[key] = append(grouped[key], sharedPoolObservation{
			accountID: rec.AccountID,
			index:     idx,
			resetSec:  rec.ResetEpochSec,
			fraction:  frac,
		})
	}
	for i, rec := range sealed {
		if rec.IsSpecialSubBucket || rec.AccountID == "" || rec.ResetEpochSec <= 0 {
			continue
		}
		addObs(i, rec, rec.LatestFraction)
		if math.Abs(rec.LastCleanFraction-rec.LatestFraction) > sharedPoolFractionEpsilon {
			addObs(i, rec, rec.LastCleanFraction)
		}
	}
	var flagged map[int]bool
	for _, obs := range grouped {
		if len(obs) < 2 {
			continue
		}
		for i := 0; i < len(obs); i++ {
			for j := i + 1; j < len(obs); j++ {
				if !sharedPoolObservationsMatch(obs[i], obs[j]) {
					continue
				}
				if flagged == nil {
					flagged = make(map[int]bool)
				}
				flagged[obs[i].index] = true
				flagged[obs[j].index] = true
			}
		}
	}
	return flagged
}

func markSharedPoolActiveWindows(ledger *quotaledger.QuotaCapacityLedgerFile, accountID string, sharedPeers map[string][]string) bool {
	if ledger == nil || len(sharedPeers) == 0 {
		return false
	}
	changed := false
	for _, rec := range ledger.ActiveWindows {
		if rec == nil || rec.IsSpecialSubBucket {
			continue
		}
		peers := sharedPeers[rec.Family]
		if len(peers) == 0 {
			continue
		}
		if rec.AccountID != accountID && !slices.Contains(peers, rec.AccountID) {
			continue
		}
		if !hasSharedQuotaPoolReason(rec.DirtyReasons) {
			rec.DirtyReasons = appendUniqueReason(rec.DirtyReasons, dirtyReasonSharedQuotaPool)
			changed = true
		}
	}
	return changed
}

func isSharedPoolSealedRecord(rec quotaledger.QuotaCapacityWindowRecord, idx int, sharedAccounts map[string]bool, sharedSealed map[int]bool) bool {
	if hasSharedQuotaPoolReason(rec.DirtyReasons) {
		return true
	}
	if sharedSealed[idx] {
		return true
	}
	return sharedAccounts[accountFamilyKey(rec.AccountID, rec.Family)]
}

func excludeSharedPoolLiveEvaluation(eval liveWindowEvaluation) liveWindowEvaluation {
	eval.Sample = nil
	eval.Backfill = nil
	if eval.Snapshot != nil {
		eval.Snapshot.CanEstimatePace = false
		eval.Snapshot.ProjectedFullTokens = nil
		eval.Snapshot.ProjectedFullCostUSD = nil
		eval.Snapshot.Pending = &model.QuotaEstimateProgress{Reason: dirtyReasonSharedQuotaPool}
	}
	return eval
}

func sharedPoolTrackSnapshot(track *quotaTrackSnapshot) liveWindowEvaluation {
	if track == nil {
		return liveWindowEvaluation{}
	}
	live := &model.QuotaWindowLiveSnapshot{
		ConsumedPercent: quotaDelta(1, track.RemainingFraction) * 100,
		IsColdBackfill:  true,
		Pending:         &model.QuotaEstimateProgress{Reason: dirtyReasonSharedQuotaPool},
	}
	if track.ResetEpochSec > 0 {
		resetSec := track.ResetEpochSec
		live.ResetAtEpochSec = &resetSec
	}
	return liveWindowEvaluation{Snapshot: live}
}
