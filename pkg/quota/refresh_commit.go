package quota

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func (r *Refresher) fetchAndCommitWithOutcome(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, bool, error) {
	if account.Profile.Tier == "" && r.accountStore != nil {
		if prev, ok := r.accountStore.GetQuotaSnapshot(account.ID); ok &&
			!prev.IsError && !prev.IsForbidden && !prev.IsPro &&
			prev.Tier == model.TierFree && strings.EqualFold(prev.PaidTierID, "free-tier") {
			account.Profile.Tier = model.TierFree
		}
	}
	snapshot, err := r.fetcher.FetchAccountQuotaContext(ctx, account)
	if err != nil {
		r.commitCredentialFailure(ctx, account, err)
		return nil, false, err
	}
	if snapshot == nil {
		return nil, false, fmt.Errorf("quota fetch returned an empty snapshot")
	}
	if !snapshot.IsForbidden && !snapshot.IsError && snapshot.Models == nil {
		return nil, false, fmt.Errorf("quota fetch returned unconfirmed model list")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if r.accountStore == nil {
		return snapshot, false, fmt.Errorf("account store not initialized")
	}
	if !snapshot.IsForbidden && !snapshot.IsError {
		snapshot.HasAdvancedModelsCohort = snapshot.DetectAdvancedModelsCohort()
	}
	latestAccount, existing, hasExisting := r.latestRefreshState(ctx, account)
	if hasExisting {
		preserveAuthoritativeTierEvidence(snapshot, existing)
		preserveHistoricalCohortEvidence(snapshot, existing)
	}
	probeVerified := isInferenceProbeVerified(ctx)
	if !probeVerified {
		preserveConfirmedSuspensionState(snapshot, latestAccount, existing, hasExisting)
	}
	// 部分响应只在 reasonCode 给出封禁证据，账号记录只保留错误文本。
	if snapshot.IsForbidden && model.IsAccountSuspendedMessage(snapshot.IneligibleReason) &&
		(snapshot.ErrorMessage == nil || !model.IsAccountSuspendedMessage(*snapshot.ErrorMessage)) {
		message := snapshot.IneligibleReason
		if snapshot.ErrorMessage != nil && *snapshot.ErrorMessage != "" {
			message += ": " + *snapshot.ErrorMessage
		}
		snapshot.ErrorMessage = &message
	}
	if err := r.accountStore.SaveQuotaSnapshot(account.ID, *snapshot); err != nil {
		return snapshot, false, err
	}

	tierSynced, _ := r.accountStore.SyncAccountTierFromQuota(account.ID, *snapshot)
	changed, err := r.syncSuspensionStatus(latestAccount, snapshot, probeVerified)
	if err != nil {
		return snapshot, false, fmt.Errorf("保存探测后的账号状态失败: %w", err)
	}
	restored := probeVerified && !snapshot.IsForbidden && !snapshot.IsError &&
		(latestAccount.IsSuspended() || (hasExisting && IsConfirmedSuspensionSnapshot(&existing)))
	r.emitQuotaUpdated(account.ID, account.Profile.Email, snapshot)
	if changed || tierSynced {
		r.emitAccountStatusChanged()
	}
	return snapshot, restored, nil
}

func (r *Refresher) latestRefreshState(ctx context.Context, account model.AccountInfo) (model.AccountInfo, model.AccountQuotaSnapshot, bool) {
	latestAccount := account
	if stored, err := r.accountStore.GetAccount(ctx, account.ID); err == nil && stored != nil {
		latestAccount = *stored
	}
	existing, hasExisting := r.accountStore.GetQuotaSnapshot(account.ID)
	return latestAccount, existing, hasExisting
}

func (r *Refresher) syncSuspensionStatus(latest model.AccountInfo, snapshot *model.AccountQuotaSnapshot, probeVerified bool) (bool, error) {
	if snapshot.IsForbidden && snapshot.ErrorMessage != nil && IsFatalAccountProbeError(*snapshot.ErrorMessage, http.StatusForbidden) {
		return false, r.accountStore.MarkAccountStatus(latest.ID, model.AccountStatusError, snapshot.ErrorMessage)
	}
	if !probeVerified || snapshot.IsForbidden || snapshot.IsError {
		return false, nil
	}
	return r.restoreVerifiedAccount(latest)
}

// 401 可能将封禁账号改为 EXPIRED 并保留 ToS 原因。实测通过后，两种旧标记都应清除。
func (r *Refresher) restoreVerifiedAccount(account model.AccountInfo) (bool, error) {
	if !account.IsSuspended() {
		if account.Status != model.AccountStatusExpired && account.Status != model.AccountStatusError {
			return false, nil
		}
		msg := account.LastErrorMessage
		if msg == nil && account.Status != model.AccountStatusExpired {
			return false, nil
		}
		if msg != nil && !IsStoredCredentialFailure(*msg) && !model.IsTransientTokenRefreshMessage(*msg) {
			return false, nil
		}
	}
	return r.accountStore.RestoreAccountStatusIfCurrent(account.ID, account.Status, account.LastErrorMessage)
}

func (r *Refresher) emitQuotaUpdated(id, email string, snapshot *model.AccountQuotaSnapshot) {
	if r.broadcaster != nil {
		r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{AccountID: id, Email: email, Quota: *snapshot})
	}
}

func (r *Refresher) emitAccountStatusChanged() {
	if b, ok := r.broadcaster.(interface{ EmitAccountStatusChanged() }); ok {
		b.EmitAccountStatusChanged()
	}
}

// IsCredentialFailure 仅识别凭据类刷新错误，不代表 Refresh Token 已撤销。
func IsCredentialFailure(err error) bool {
	if err == nil || errors.Is(err, errProjectWrite) {
		return false
	}
	if model.IsPermanentTokenRefreshError(err) {
		return true
	}
	if model.IsTransientTokenRefreshError(err) {
		return false
	}
	return network.HasHTTPStatus(err, http.StatusUnauthorized)
}

// IsStoredCredentialFailure 兼容已落盘的旧版账号状态和额度快照。
func IsStoredCredentialFailure(message string) bool {
	return model.IsPermanentTokenRefreshMessage(message) ||
		(!model.IsTransientTokenRefreshMessage(message) && model.IsCredentialFailureMessage(message))
}

// AccountNeedsReauth 判定账号当前是否处于需要重新登录的状态。
// 与前端 resolveAccountAnomaly 的 expired 判定保持口径一致：
//  1. 账号状态已为 EXPIRED；
//  2. 账号状态为 ERROR 且最近错误为凭据失效；
//  3. 存在未过期的凭据失效错误快照（快照不早于账号最近凭据更新时间）。
func AccountNeedsReauth(account model.AccountInfo, snapshot *model.AccountQuotaSnapshot) bool {
	if account.Status == model.AccountStatusExpired {
		return true
	}
	if account.Status == model.AccountStatusError && !account.IsSuspended() && account.LastErrorMessage != nil &&
		IsStoredCredentialFailure(*account.LastErrorMessage) {
		return true
	}
	if snapshot != nil && snapshot.IsError && snapshot.ErrorMessage != nil && !IsConfirmedSuspensionSnapshot(snapshot) &&
		IsStoredCredentialFailure(*snapshot.ErrorMessage) &&
		(account.LastRefreshedAt <= 0 || snapshot.FetchedAt <= 0 || account.LastRefreshedAt <= snapshot.FetchedAt) {
		return true
	}
	return false
}

// commitCredentialFailure 在凭据确已失效时落一份错误快照并标记账号。
//
// 只处理「续签也救不回来」的失败：网络中断、上游 5xx 照旧返回错误、不动账号状态。
// 账号状态直接决定能否被调度，因此仅有 401 字样还不够——
// 只有当 Refresh Token 缺失，或错误明确指向 Refresh Token 已失效时才标记 EXPIRED，
// 避免把一次上游抖动固化成「失效」并让有额度的账号退出调度。
func (r *Refresher) commitCredentialFailure(ctx context.Context, account model.AccountInfo, cause error) {
	if r.accountStore == nil || ctx.Err() != nil || !IsCredentialFailure(cause) {
		return
	}
	latestAccount, existing, hasExisting := r.latestRefreshState(ctx, account)
	wasSuspended := latestAccount.IsSuspended() || account.IsSuspended() || (hasExisting && IsConfirmedSuspensionSnapshot(&existing))

	message := cause.Error()
	snapshotErrMsg := &message
	accountErrMsg := &message
	if wasSuspended {
		preserved := preservedSuspendedErrorMessage(latestAccount, account, existing, hasExisting)
		accountErrMsg = preserved
		if preserved != nil {
			snapshotErrMsg = preserved
		}
	}
	failed := model.AccountQuotaSnapshot{
		IsForbidden:  wasSuspended,
		AccountID:    account.ID,
		Email:        latestAccount.Profile.Email,
		FetchedAt:    time.Now().UnixMilli(),
		IsError:      true,
		ErrorMessage: snapshotErrMsg,
		Models:       []model.ModelQuotaInfo{},
		Groups:       []model.QuotaGroup{},
	}
	// 订阅层级不是凭据结论，沿用已知证据，避免卡片同时误降级。
	if hasExisting {
		failed.InheritTierMetadata(existing, true)
	}
	if err := r.accountStore.SaveQuotaSnapshot(account.ID, failed); err != nil {
		return
	}
	status := model.AccountStatusExpired
	if strings.TrimSpace(latestAccount.Tokens.RefreshToken) != "" && !model.IsPermanentTokenRefreshError(cause) {
		status = latestAccount.Status
	}
	_ = r.accountStore.MarkAccountStatus(account.ID, status, accountErrMsg)
	r.emitQuotaUpdated(account.ID, latestAccount.Profile.Email, &failed)
}

func preservedSuspendedErrorMessage(
	latestAccount model.AccountInfo,
	account model.AccountInfo,
	existing model.AccountQuotaSnapshot,
	hasExisting bool,
) *string {
	if latestAccount.IsSuspended() && latestAccount.LastErrorMessage != nil {
		msg := *latestAccount.LastErrorMessage
		return &msg
	}
	if account.IsSuspended() && account.LastErrorMessage != nil {
		msg := *account.LastErrorMessage
		return &msg
	}
	if hasExisting && existing.IsForbidden && existing.ErrorMessage != nil &&
		strings.TrimSpace(*existing.ErrorMessage) != "" && !IsStoredCredentialFailure(*existing.ErrorMessage) {
		msg := *existing.ErrorMessage
		return &msg
	}
	if latestAccount.LastErrorMessage != nil && !IsStoredCredentialFailure(*latestAccount.LastErrorMessage) {
		msg := *latestAccount.LastErrorMessage
		return &msg
	}
	return nil
}

// preserveAuthoritativeTierEvidence 当上游 loadCodeAssist 偶发漏返 paidTier（仅返回 currentTier=free-tier）时，
// 保留本地已确认的付费计划证据；若上游显式返回 paidTier.id=free-tier（真实降级），则以最新快照为准。
func preserveAuthoritativeTierEvidence(snapshot *model.AccountQuotaSnapshot, existing model.AccountQuotaSnapshot) {
	if snapshot == nil {
		return
	}
	if snapshot.IsForbidden || snapshot.IsError || strings.TrimSpace(snapshot.IneligibleReason) != "" {
		return
	}
	if strings.TrimSpace(snapshot.PaidTierID) != "" || strings.TrimSpace(snapshot.PaidTierName) != "" {
		return
	}
	if snapshot.IsPro || (snapshot.Tier != "" && snapshot.Tier != model.TierFree) {
		return
	}
	currentTierID := strings.TrimSpace(snapshot.CurrentTierID)
	if currentTierID != "" && !strings.EqualFold(currentTierID, "free-tier") {
		return
	}
	if existing.IsForbidden || existing.IsError || strings.TrimSpace(existing.IneligibleReason) != "" {
		return
	}
	existingPaidID, hasExistingPaid := confirmedPaidTier(existing)
	if !hasExistingPaid {
		return
	}
	if existing.Tier != "" && existing.Tier != model.TierFree {
		snapshot.Tier = existing.Tier
	} else {
		snapshot.Tier = model.TierPro
	}
	snapshot.IsPro = existing.IsPro ||
		snapshot.Tier == model.TierPro ||
		snapshot.Tier == model.TierUltra ||
		snapshot.Tier == model.TierEnterprise
	if existing.ProChannelTier != "" {
		snapshot.ProChannelTier = existing.ProChannelTier
	} else {
		snapshot.ProChannelTier = snapshot.Tier
	}
	if existingPaidID != "" && !strings.EqualFold(existingPaidID, "free-tier") {
		snapshot.PaidTierID = existing.PaidTierID
		snapshot.PaidTierName = existing.PaidTierName
	}
	if strings.TrimSpace(snapshot.CurrentTierID) == "" {
		snapshot.CurrentTierID = existing.CurrentTierID
	}
	if (snapshot.TierName == nil || strings.TrimSpace(*snapshot.TierName) == "") && existing.TierName != nil {
		name := *existing.TierName
		snapshot.TierName = &name
	}
	if snapshot.AICredits == nil && existing.AICredits != nil {
		credits := *existing.AICredits
		snapshot.AICredits = &credits
	}
}

// preserveHistoricalCohortEvidence 在账号命中封禁（403）或同步错误导致模型列表被清空时，
// 从旧快照继承「曾开放高级模型」的只读展示标记，以及在阶段 1 直接 403 时补齐已有订阅层级证据。
func preserveHistoricalCohortEvidence(snapshot *model.AccountQuotaSnapshot, existing model.AccountQuotaSnapshot) {
	if snapshot == nil || (!snapshot.IsForbidden && !snapshot.IsError) {
		return
	}
	if existing.EffectiveAdvancedModelsCohort() {
		snapshot.HasAdvancedModelsCohort = true
	}
	if !snapshot.IsForbidden {
		return
	}
	// 若阶段 1 loadCodeAssist 直接 403，未取回任何层级信息，则沿用旧快照的订阅层级供卡片展示。
	hasNewTierEvidence := snapshot.IsPro ||
		(snapshot.Tier != "" && snapshot.Tier != model.TierFree) ||
		strings.TrimSpace(snapshot.PaidTierID) != "" ||
		strings.TrimSpace(snapshot.PaidTierName) != "" ||
		strings.TrimSpace(snapshot.IneligibleTierID) != ""
	if hasNewTierEvidence {
		return
	}
	if _, hasExistingPaid := confirmedPaidTier(existing); !hasExistingPaid {
		return
	}
	snapshot.InheritTierMetadata(existing, false)
}

func confirmedPaidTier(existing model.AccountQuotaSnapshot) (paidID string, paid bool) {
	paidID = strings.TrimSpace(existing.PaidTierID)
	paid = existing.IsPro ||
		existing.Tier == model.TierPro ||
		existing.Tier == model.TierUltra ||
		existing.Tier == model.TierEnterprise ||
		(paidID != "" && !strings.EqualFold(paidID, "free-tier"))
	return paidID, paid
}

// preserveConfirmedSuspensionState 防止已确认 ToS 封禁的账号在未经过推理实测验证的刷新时被控制面 200 洗白。
// 控制面（loadCodeAssist / fetchAvailableModels）在封禁后往往仍返回 200，可借此补全订阅层级与
// HasAdvancedModelsCohort（区分金色/普通 Pro），但仍保持 IsForbidden=true 并清空配额与模型列表，
// 直到显式推理复核验证恢复；单独重新登录不构成推理证据。
func preserveConfirmedSuspensionState(
	snapshot *model.AccountQuotaSnapshot,
	account model.AccountInfo,
	existing model.AccountQuotaSnapshot,
	hasExisting bool,
) {
	if snapshot == nil || snapshot.IsForbidden || snapshot.IsError {
		return
	}
	if account.IsSuspended() {
		snapshot.ErrorMessage = account.LastErrorMessage
	} else if hasExisting && IsConfirmedSuspensionSnapshot(&existing) {
		snapshot.ErrorMessage = existing.ErrorMessage
		snapshot.IneligibleReason = existing.IneligibleReason
	} else {
		return
	}
	if len(snapshot.Models) > 0 {
		snapshot.HasAdvancedModelsCohort = snapshot.DetectAdvancedModelsCohort()
	} else if hasExisting && existing.EffectiveAdvancedModelsCohort() {
		snapshot.HasAdvancedModelsCohort = true
	}
	snapshot.IsForbidden = true
	snapshot.IsError = false
	snapshot.Models = []model.ModelQuotaInfo{}
	snapshot.Groups = []model.QuotaGroup{}
}
