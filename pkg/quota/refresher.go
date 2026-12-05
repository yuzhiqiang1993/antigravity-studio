package quota

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// EventBroadcaster 广播已成功提交的配额更新。
type EventBroadcaster interface {
	EmitQuotaUpdated(event model.QuotaUpdateEvent)
}

type refreshCall struct {
	probe                  bool
	done                   chan struct{}
	snapshot               *model.AccountQuotaSnapshot
	probeOutcome           ProbeOutcome
	restoredFromSuspension bool
	err                    error
	finishedAt             time.Time
}

// Refresher 统一单账号抓取、提交与广播，手动和自动入口共享在途任务及完成时间。
type Refresher struct {
	fetcher      *Fetcher
	accountStore *store.AccountStore
	broadcaster  EventBroadcaster
	mu           sync.Mutex
	inFlight     map[string]*refreshCall
	completed    map[string]*refreshCall
	claiming     map[string]bool
}

func NewRefresher(fetcher *Fetcher, accountStore *store.AccountStore, broadcaster EventBroadcaster) *Refresher {
	return &Refresher{
		fetcher: fetcher, accountStore: accountStore, broadcaster: broadcaster,
		inFlight: make(map[string]*refreshCall), completed: make(map[string]*refreshCall),
	}
}

func (r *Refresher) RefreshAccount(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	return r.refresh(ctx, account, 0, time.Time{})
}

// RefreshAccountSince 复用手动任务入队之后已完成的抓取，避免排队期间自动刷新后再补刷。
func (r *Refresher) RefreshAccountSince(ctx context.Context, account model.AccountInfo, since time.Time) (*model.AccountQuotaSnapshot, error) {
	return r.refresh(ctx, account, 0, since)
}

// RefreshAccountIfDue 在同一把锁内检查到期并占用任务，防止排队期间的手动刷新被重复执行。
// 未到期或已有在途任务时返回 (nil, nil)。
func (r *Refresher) RefreshAccountIfDue(ctx context.Context, account model.AccountInfo, interval time.Duration) (*model.AccountQuotaSnapshot, error) {
	if interval <= 0 {
		return nil, nil
	}
	return r.refresh(ctx, account, interval, time.Time{})
}

// RefreshAccountSinceWithProbe 在执行带/不带推理探针的刷新后，返回快照、探针结论及解封恢复标记。
func (r *Refresher) RefreshAccountSinceWithProbe(ctx context.Context, account model.AccountInfo, since time.Time) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	return r.refreshWithOutcome(ctx, account, 0, since)
}

func (r *Refresher) refresh(ctx context.Context, account model.AccountInfo, interval time.Duration, since time.Time) (*model.AccountQuotaSnapshot, error) {
	snap, _, _, err := r.refreshWithOutcome(ctx, account, interval, since)
	return snap, err
}

func (r *Refresher) refreshWithOutcome(ctx context.Context, account model.AccountInfo, interval time.Duration, since time.Time) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	if r == nil || r.fetcher == nil {
		return nil, ProbeOutcome{}, false, fmt.Errorf("quota fetcher not initialized")
	}
	probe := shouldProbeInference(ctx)
	for {
		if err := ctx.Err(); err != nil {
			return nil, ProbeOutcome{}, false, err
		}
		r.mu.Lock()
		call := r.inFlight[account.ID]
		if call == nil {
			break // 持锁认领下一次抓取
		}
		r.mu.Unlock()
		if interval > 0 {
			return nil, ProbeOutcome{}, false, nil
		}
		select {
		case <-call.done:
			if !probe || call.probe {
				return call.snapshot, call.probeOutcome, call.restoredFromSuspension, call.err
			}
			// 控制面刷新不替代显式复核；等它提交后再竞争同号任务。
		case <-ctx.Done():
			return nil, ProbeOutcome{}, false, ctx.Err()
		}
	}
	if last := r.completed[account.ID]; last != nil && (!probe || last.probe) && !since.IsZero() && !last.finishedAt.Before(since) {
		r.mu.Unlock()
		return last.snapshot, last.probeOutcome, last.restoredFromSuspension, last.err
	}
	if interval > 0 && r.refreshDelayLocked(account.ID, interval, time.Now()) > 0 {
		r.mu.Unlock()
		return nil, ProbeOutcome{}, false, nil
	}
	call := &refreshCall{probe: probe, done: make(chan struct{})}
	r.inFlight[account.ID] = call
	r.mu.Unlock()
	r.emitRefreshState(account.ID)

	if probe {
		ctx = WithInferenceProbe(ctx) // 验证证据只属于这一次抓取，不能从上一次调用继承。
	}
	snap, restored, err := r.fetchAndCommitWithOutcome(ctx, account)
	call.snapshot = snap
	call.restoredFromSuspension = restored
	call.err = err
	if probe {
		call.probeOutcome = resolveFinalProbeOutcome(ctx, snap, err)
	}
	r.mu.Lock()
	// 失败同样计时，不能因快照未更新而在下一次检查时立即重试。
	call.finishedAt = time.Now()
	r.completed[account.ID] = call
	delete(r.inFlight, account.ID)
	close(call.done)
	r.mu.Unlock()
	if ctx.Err() == nil {
		r.emitRefreshState(account.ID)
	}
	return call.snapshot, call.probeOutcome, call.restoredFromSuspension, call.err
}

func resolveFinalProbeOutcome(ctx context.Context, snap *model.AccountQuotaSnapshot, fetchErr error) ProbeOutcome {
	outcome := readInferenceProbeOutcome(ctx)
	if outcome.Status != "" {
		return outcome
	}
	if fetchErr != nil {
		if IsCredentialFailure(fetchErr) {
			return ProbeOutcome{
				Executed: false,
				Status:   model.AvailabilityProbeExpired,
				Message:  defaultProbeMessage(model.AvailabilityProbeExpired),
				RawError: fetchErr.Error(),
			}
		}
		return ProbeOutcome{
			Executed: false,
			Status:   model.AvailabilityProbeInconclusive,
			Message:  fetchErr.Error(),
			RawError: fetchErr.Error(),
		}
	}
	return deriveProbeOutcomeFromSnapshot(snap)
}

// emitRefreshState 在锁外通知，接收方可安全回读最新调度状态。
func (r *Refresher) emitRefreshState(accountID string) {
	if broadcaster, ok := r.broadcaster.(interface{ EmitQuotaRefreshState(string) }); ok {
		broadcaster.EmitQuotaRefreshState(accountID)
	}
}

// RefreshState 返回真实在途任务及最近尝试的计时，失败也遵守配置间隔。
func (r *Refresher) RefreshState(accountID string, interval time.Duration, now time.Time) model.QuotaRefreshState {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := model.QuotaRefreshState{
		AccountID: accountID, IsRefreshing: r.inFlight[accountID] != nil,
		IntervalSeconds: int(interval / time.Second),
	}
	if last := r.completed[accountID]; last != nil {
		state.LastAttemptAt = last.finishedAt.UnixMilli()
		if last.err != nil {
			state.LastError = last.err.Error()
		}
	} else if r.accountStore != nil {
		if snapshot, ok := r.accountStore.GetQuotaSnapshot(accountID); ok {
			state.LastAttemptAt = snapshot.FetchedAt
		}
	}
	if !state.IsRefreshing {
		if state.LastAttemptAt > 0 {
			state.NextRefreshAt = state.LastAttemptAt + interval.Milliseconds()
		} else {
			state.NextRefreshAt = now.UnixMilli()
		}
	}
	return state
}

// NextRefreshDelay 以最近完成的尝试为准；进程首次启动时参考持久化快照。
func (r *Refresher) NextRefreshDelay(accountID string, interval time.Duration, now time.Time) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inFlight[accountID] != nil {
		return maxIdleWait
	}
	return r.refreshDelayLocked(accountID, interval, now)
}

func (r *Refresher) refreshDelayLocked(accountID string, interval time.Duration, now time.Time) time.Duration {
	var last time.Time
	if call := r.completed[accountID]; call != nil {
		last = call.finishedAt
	}
	if last.IsZero() && r.accountStore != nil {
		if snapshot, ok := r.accountStore.GetQuotaSnapshot(accountID); ok && snapshot.FetchedAt > 0 {
			last = time.UnixMilli(snapshot.FetchedAt)
		}
	}
	if last.IsZero() {
		return 0
	}
	return last.Add(interval).Sub(now)
}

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
	latestAccount := account
	if stored, err := r.accountStore.GetAccount(ctx, account.ID); err == nil && stored != nil {
		latestAccount = *stored
	}
	existing, hasExisting := r.accountStore.GetQuotaSnapshot(account.ID)
	if hasExisting {
		preserveAuthoritativeTierEvidence(snapshot, existing)
		preserveHistoricalCohortEvidence(snapshot, existing)
	}
	probeVerified := isInferenceProbeVerified(ctx)
	if !probeVerified {
		preserveConfirmedSuspensionState(snapshot, latestAccount, existing, hasExisting)
	}
	if err := r.accountStore.SaveQuotaSnapshot(account.ID, *snapshot); err != nil {
		return snapshot, false, err
	}

	tierSynced, _ := r.accountStore.SyncAccountTierFromQuota(account.ID, *snapshot)
	restoredFromSuspension := false
	if snapshot.IsForbidden && snapshot.ErrorMessage != nil && IsFatalAccountProbeError(*snapshot.ErrorMessage, http.StatusForbidden) {
		_ = r.accountStore.MarkAccountStatus(account.ID, model.AccountStatusError, snapshot.ErrorMessage)
	} else if probeVerified && !snapshot.IsForbidden && !snapshot.IsError &&
		latestAccount.Status == model.AccountStatusError && latestAccount.IsSuspended() {
		// 只有本次实测收到成功推理证据才同步恢复 ACTIVE。
		if r.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil {
			restoredFromSuspension = true
		}
	}
	if r.broadcaster != nil {
		r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
			AccountID: account.ID,
			Email:     account.Profile.Email,
			Quota:     *snapshot,
		})
		if restoredFromSuspension || tierSynced {
			if b, ok := r.broadcaster.(interface{ EmitAccountStatusChanged() }); ok {
				b.EmitAccountStatusChanged()
			}
		}
	}
	return snapshot, restoredFromSuspension, nil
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
	return model.IsCredentialFailureMessage(err.Error())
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
	if account.Status == model.AccountStatusError && account.LastErrorMessage != nil &&
		IsCredentialFailure(errors.New(*account.LastErrorMessage)) {
		return true
	}
	if snapshot != nil && snapshot.IsError && snapshot.ErrorMessage != nil &&
		IsCredentialFailure(errors.New(*snapshot.ErrorMessage)) &&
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
	latestAccount := account
	if stored, err := r.accountStore.GetAccount(ctx, account.ID); err == nil && stored != nil {
		latestAccount = *stored
	}
	existing, hasExisting := r.accountStore.GetQuotaSnapshot(account.ID)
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
	if strings.TrimSpace(latestAccount.Tokens.RefreshToken) != "" && !isRefreshTokenRevoked(cause) {
		status = latestAccount.Status
	}
	_ = r.accountStore.MarkAccountStatus(account.ID, status, accountErrMsg)
	if r.broadcaster != nil {
		r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
			AccountID: account.ID,
			Email:     latestAccount.Profile.Email,
			Quota:     failed,
		})
	}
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
		strings.TrimSpace(*existing.ErrorMessage) != "" && !IsCredentialFailure(errors.New(*existing.ErrorMessage)) {
		msg := *existing.ErrorMessage
		return &msg
	}
	if latestAccount.LastErrorMessage != nil && !IsCredentialFailure(errors.New(*latestAccount.LastErrorMessage)) {
		msg := *latestAccount.LastErrorMessage
		return &msg
	}
	return nil
}

// isRefreshTokenRevoked 判定错误是否说明 Refresh Token 本身已不可用（而非可续签的 Access Token 过期）。
func isRefreshTokenRevoked(err error) bool {
	if err == nil {
		return false
	}
	if model.IsPermanentTokenRefreshError(err) {
		return true
	}
	if model.IsTransientTokenRefreshError(err) {
		return false
	}
	return isRefreshTokenRevokedMessage(err.Error())
}

func isRefreshTokenRevokedMessage(raw string) bool {
	message := strings.ToLower(raw)
	for _, marker := range []string{"invalid_grant", "invalid grant", "revoked", "暂无可用凭据"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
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
