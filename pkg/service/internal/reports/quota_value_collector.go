package reports

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	defaultCollectorSettleDelay = 300 * time.Millisecond
	collectorNotifyQueueCap     = 64

	dirtyReasonPersistenceDisabled  = "persistence_disabled"
	dirtyReasonProcessRestartGap    = "process_restart_gap"
	dirtyReasonHostPassthrough      = "host_passthrough_detected"
	dirtyReasonExternalConsumption  = "external_consumption"
	dirtyReasonIncompleteUsage      = "incomplete_usage"
	dirtyReasonBankedResetInterrupt = "banked_reset_interrupted"
)

// QuotaValueDeps 描述创建 QuotaValueService 所需的外部依赖与可选测试覆写项。
type QuotaValueDeps struct {
	Ledger             *quotaledger.QuotaCapacityLedgerStore
	Accounts           *store.AccountStore
	Activity           *store.ActivityStore
	Config             *store.ConfigStore
	Prices             *pricebook.Coordinator
	Proxy              *proxy.Server
	Identities         *store.OfficialIdentityRegistry
	Paths              *store.AppDataPaths
	Tasks              *lifecycle.Group
	Automatic          bool
	HTTPTransport      http.RoundTripper
	APIBaseURL         func() string
	AppVersion         string
	nowFunc            func() time.Time
	settleDelay        time.Duration
	processStartedAtMS int64
}

// QuotaValueService 编排本地套餐额度台账采集、加权估算与社区匿名基准同步。
type QuotaValueService struct {
	Ledger        *quotaledger.QuotaCapacityLedgerStore
	Accounts      *store.AccountStore
	Activity      *store.ActivityStore
	Config        *store.ConfigStore
	Prices        *pricebook.Coordinator
	Proxy         *proxy.Server
	Identities    *store.OfficialIdentityRegistry
	Paths         *store.AppDataPaths
	Tasks         *lifecycle.Group
	Automatic     bool
	HTTPTransport http.RoundTripper
	APIBaseURL    func() string
	AppVersion    string

	// 可测试覆写项：默认使用生产时钟、代理在途查询与 300ms 批量落盘对齐延迟。
	nowFunc             func() time.Time
	hasInFlightOverride func(accountID, email string) bool
	settleDelay         time.Duration
	processStartedAtMS  int64

	notifyCh     chan quotaCommitEvent
	uploadWakeCh chan struct{}

	summaryRequestMu     sync.Mutex // 串行检查缓存和发起请求，读取本地报告不等网络。
	syncMu               sync.Mutex
	cachedBenchmark      *quotaledger.QuotaCommunityBenchmarkCache
	lastSummaryFail      time.Time
	lastManualSummaryAt  time.Time
	uploadRetryStep      int
	summaryCooldownUntil time.Time
	uploadCooldownUntil  time.Time
	offlineFallback      bool
}

// NewQuotaValueService 创建并装配服务（仅同步加载已有本地台账与缓存，不启动后台协程）。
func NewQuotaValueService(deps QuotaValueDeps) *QuotaValueService {
	svc := &QuotaValueService{
		Ledger:             deps.Ledger,
		Accounts:           deps.Accounts,
		Activity:           deps.Activity,
		Config:             deps.Config,
		Prices:             deps.Prices,
		Proxy:              deps.Proxy,
		Identities:         deps.Identities,
		Paths:              deps.Paths,
		Tasks:              deps.Tasks,
		Automatic:          deps.Automatic,
		HTTPTransport:      deps.HTTPTransport,
		APIBaseURL:         deps.APIBaseURL,
		AppVersion:         deps.AppVersion,
		nowFunc:            deps.nowFunc,
		settleDelay:        deps.settleDelay,
		processStartedAtMS: deps.processStartedAtMS,
		notifyCh:           make(chan quotaCommitEvent, collectorNotifyQueueCap),
		uploadWakeCh:       make(chan struct{}, 1),
	}
	if svc.nowFunc == nil {
		svc.nowFunc = time.Now
	}
	if svc.settleDelay == 0 {
		svc.settleDelay = defaultCollectorSettleDelay
	}
	if svc.processStartedAtMS == 0 {
		svc.processStartedAtMS = svc.nowFunc().UnixMilli()
	}
	if svc.Ledger == nil && svc.Paths != nil {
		svc.Ledger = quotaledger.NewQuotaCapacityLedgerStore(svc.Paths.QuotaCapacityLedgerPath())
	}
	if svc.Ledger != nil {
		svc.Ledger.SetNowFunc(svc.nowFunc)
	}
	if svc.AppVersion == "" {
		svc.AppVersion = model.AppVersion
	}
	if svc.Paths != nil {
		if cached, err := quotaledger.LoadQuotaCommunityBenchmarkCache(svc.Paths.QuotaCommunityBenchmarkPath()); err == nil && cached != nil {
			svc.cachedBenchmark = cached
		}
	}
	return svc
}

func (s *QuotaValueService) now() time.Time {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

// NotifyQuotaCommitted 非阻塞投递配额提交事件，同步捕捉提交瞬间在途态，绝不阻塞热路径。
func (s *QuotaValueService) NotifyQuotaCommitted(accountID string) {
	if s == nil || s.notifyCh == nil {
		return
	}
	id := strings.TrimSpace(accountID)
	if id == "" {
		return
	}
	ev := quotaCommitEvent{accountID: id, hadInFlight: s.hasOfficialInFlightByID(id)}
	select {
	case s.notifyCh <- ev:
	default:
	}
}

// StartCollector 启动单后台协程异步消费配额提交事件，随生命周期优雅退出。
func (s *QuotaValueService) StartCollector(ctx context.Context) {
	if s == nil || s.Tasks == nil || s.Ledger == nil {
		return
	}
	s.Tasks.GoTracked(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-s.notifyCh:
				if s.settleDelay > 0 {
					timer := time.NewTimer(s.settleDelay)
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
				_ = s.processAccountQuotaCommit(ctx, ev.accountID, ev.hadInFlight)
			}
		}
	})
}

// ProcessAccountQuotaCommit 处理单个账号的最新配额快照提交并原子推进窗口台账。
func (s *QuotaValueService) ProcessAccountQuotaCommit(ctx context.Context, accountID string) error {
	return s.processAccountQuotaCommit(ctx, accountID, false)
}

func (s *QuotaValueService) processAccountQuotaCommit(ctx context.Context, accountID string, hadInFlightAtCommit bool) error {
	if s == nil || s.Ledger == nil || s.Accounts == nil {
		return nil
	}
	acc, err := s.Accounts.GetAccount(ctx, accountID)
	if err != nil || acc == nil {
		return nil
	}
	snap, ok := s.Accounts.GetQuotaSnapshot(accountID)
	if !ok || snap.IsError || snap.IsForbidden {
		return nil
	}
	tracks := extractQuotaTracks(&snap)
	if len(tracks) == 0 {
		return nil
	}
	fetchedAtMS := snap.FetchedAt
	if fetchedAtMS <= 0 {
		fetchedAtMS = s.now().UnixMilli()
	} else if fetchedAtMS < 100_000_000_000 {
		fetchedAtMS *= 1000
	}
	hasInFlight := hadInFlightAtCommit || s.hasOfficialInFlight(*acc)
	if !hasInFlight && s.Activity != nil {
		s.Activity.Flush(ctx)
	}
	fallbackEmail := uniqueAccountFallbackEmail(s.Accounts.AccountsSnapshotReadOnly(), acc.ID, acc.Profile.Email)
	pricing := s.currentPricingSnapshot()
	stdPricing := s.standardPublicPricingSnapshot()
	persistenceEnabled := s.isActivityPersistenceEnabled()
	lastPassthroughMS := int64(0)
	if s.Proxy != nil {
		lastPassthroughMS = s.Proxy.LastHostDirectPassthroughMS()
	}

	baseTier := model.ResolveBaseAccountTier(*acc, &snap)
	planTier, tierSource, unambiguousUltra := model.ResolveEffectivePlanTier(*acc, &snap)
	sharedPeers := detectSharedPoolPeersForAccount(acc.ID, &snap, s.Accounts.QuotasSnapshotReadOnly())

	var enqueuedNewSamples int
	updateErr := s.Ledger.Update(func(ledger *quotaledger.QuotaCapacityLedgerFile) bool {
		changed := false
		for _, track := range tracks {
			key := quotaTrackKey(acc.ID, track.Family, track.Window, track.BucketID)
			rec := ledger.ActiveWindows[key]
			sealed, nextRec, trackChanged := s.advanceTrack(
				ctx, rec, key, *acc, &snap, track, fetchedAtMS, hasInFlight,
				fallbackEmail, pricing, stdPricing, persistenceEnabled, lastPassthroughMS,
				baseTier, planTier, tierSource, unambiguousUltra,
			)
			if (rec == nil || sealed != nil) && nextRec != nil {
				s.captureInitialBackfill(ctx, nextRec, *acc, &snap, track, fallbackEmail, pricing, hasInFlight || !persistenceEnabled)
			}
			if sealed != nil {
				sealed.CountedLogIDs = nil
				sealed.SealedAtMS = fetchedAtMS
				if len(sharedPeers[sealed.Family]) > 0 {
					sealed.DirtyReasons = appendUniqueReason(sealed.DirtyReasons, dirtyReasonSharedQuotaPool)
				}
				if sealed.IsSpecialSubBucket || (sealed.ReqCount == 0 && sealed.LocalBackfill == nil) {
					ledger.ActiveWindows[key] = nextRec
					changed = true
					continue
				}
				ledger.SealedWindows = append(ledger.SealedWindows, *sealed)
				if sealed.ReqCount > 0 && s.isCommunityShareEnabled() {
					sealed.LocalBackfill = nil // 社区只使用实时采集的部分，落盘的副本保留本机补算段。
					if sample, ok := s.buildCommunityUploadSample(*sealed, stdPricing); ok {
						ledger.PendingCommunitySamples = append(ledger.PendingCommunitySamples, sample)
						enqueuedNewSamples++
					}
				}
				changed = true
			}
			if nextRec != nil {
				ledger.ActiveWindows[key] = nextRec
			}
			if trackChanged {
				changed = true
			}
		}
		if markSharedPoolActiveWindows(ledger, acc.ID, sharedPeers) {
			changed = true
		}
		return changed
	})
	if updateErr == nil && enqueuedNewSamples > 0 {
		s.maybeWakeUploadWorker()
	}
	return updateErr
}

func (s *QuotaValueService) advanceTrack(
	ctx context.Context,
	existing *quotaledger.QuotaCapacityWindowRecord,
	trackKey string,
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	track quotaTrackSnapshot,
	fetchedAtMS int64,
	hasInFlight bool,
	fallbackEmail string,
	pricing, stdPricing *store.PricingCatalog,
	persistenceEnabled bool,
	lastPassthroughMS int64,
	baseTier model.AccountTier,
	planTier string,
	tierSource string,
	unambiguousUltra bool,
) (sealed *quotaledger.QuotaCapacityWindowRecord, next *quotaledger.QuotaCapacityWindowRecord, changed bool) {
	isStandbyFull := track.RemainingFraction >= 0.9999 && track.ResetEpochSec == 0
	if existing == nil {
		rec := newWindowRecord(trackKey, acc.ID, snap, track, fetchedAtMS, isStandbyFull, baseTier, planTier, tierSource, unambiguousUltra)
		if !isStandbyFull && track.RemainingFraction >= 0.9999 {
			rec.HasCleanOrigin = true
		}
		return nil, rec, true
	}

	if fetchedAtMS <= existing.LastObservedTS {
		return nil, existing, false
	}
	if isHighPrecisionFraction(track.RemainingFraction) {
		existing.IsHighPrecisionFraction = true
	}
	if existing.BaseTier == model.TierUltra && existing.PaidTierID == snap.PaidTierID && tierSource == model.PlanTierSourceManual {
		existing.CapturedPlanTier, existing.CapturedTierSource = planTier, tierSource
		existing.UnambiguousUltra = unambiguousUltra
	}
	if existing.StandbyFull {
		return s.advanceFromStandbyFull(
			ctx, existing, snap, track, fetchedAtMS, hasInFlight, fallbackEmail,
			pricing, stdPricing, persistenceEnabled, lastPassthroughMS, isStandbyFull,
			baseTier, planTier, tierSource, unambiguousUltra,
		)
	}

	tol := quotaResetToleranceSec(track.Window)
	resetAdvanced := track.ResetEpochSec > 0 && existing.ResetEpochSec > 0 && track.ResetEpochSec > existing.ResetEpochSec+tol
	resetEarlier := track.ResetEpochSec > 0 && existing.ResetEpochSec > 0 && track.ResetEpochSec < existing.ResetEpochSec-tol
	tierChanged := existing.BaseTier != baseTier || (existing.PaidTierID != "" && snap.PaidTierID != "" && existing.PaidTierID != snap.PaidTierID)
	fractionRebounded := track.RemainingFraction > existing.LatestFraction+0.02
	if resetAdvanced || resetEarlier || tierChanged || fractionRebounded || isStandbyFull {
		sealedCopy := *existing
		if fractionRebounded && !resetAdvanced && !isStandbyFull {
			sealedCopy.DirtyReasons = appendUniqueReason(sealedCopy.DirtyReasons, dirtyReasonBankedResetInterrupt)
		}
		fresh := newWindowRecord(trackKey, acc.ID, snap, track, fetchedAtMS, isStandbyFull, baseTier, planTier, tierSource, unambiguousUltra)
		// 同一重置时间内发生余量回升或换档时，回查日志也不能越过本次切段。
		if !resetAdvanced && (tierChanged || fractionRebounded) {
			fresh.WindowStartTS = max(fresh.WindowStartTS, fetchedAtMS)
		}
		fresh.HasCleanOrigin = isStandbyFull || track.RemainingFraction >= 0.9999
		return &sealedCopy, fresh, true
	}

	if track.ResetEpochSec > 0 && existing.ResetEpochSec == 0 {
		existing.ResetEpochSec = track.ResetEpochSec
		if existing.WindowStartTS == 0 {
			existing.WindowStartTS = track.ResetEpochSec*1000 - quotaWindowDurationMS(track.Window)
		}
	}
	prevLatestFrac := existing.LatestFraction
	existing.LatestFraction = track.RemainingFraction
	existing.LastObservedTS = fetchedAtMS
	if hasInFlight {
		updateQuotaPair(existing, snap, fetchedAtMS)
		return nil, existing, true
	}
	s.settleCleanSegment(ctx, existing, snap, track, fetchedAtMS, prevLatestFrac, fallbackEmail, pricing, stdPricing, persistenceEnabled, lastPassthroughMS)
	updateQuotaPair(existing, snap, fetchedAtMS)
	return nil, existing, true
}

func (s *QuotaValueService) advanceFromStandbyFull(
	ctx context.Context,
	existing *quotaledger.QuotaCapacityWindowRecord,
	snap *model.AccountQuotaSnapshot,
	track quotaTrackSnapshot,
	fetchedAtMS int64,
	hasInFlight bool,
	fallbackEmail string,
	pricing, stdPricing *store.PricingCatalog,
	persistenceEnabled bool,
	lastPassthroughMS int64,
	isStandbyFull bool,
	baseTier model.AccountTier,
	planTier string,
	tierSource string,
	unambiguousUltra bool,
) (*quotaledger.QuotaCapacityWindowRecord, *quotaledger.QuotaCapacityWindowRecord, bool) {
	if isStandbyFull {
		updateQuotaPair(existing, snap, fetchedAtMS)
		existing.LastFullTS = fetchedAtMS
		existing.LastObservedTS = fetchedAtMS
		existing.BaseTier = baseTier
		existing.PaidTierID = snap.PaidTierID
		existing.CapturedPlanTier = planTier
		existing.CapturedTierSource = tierSource
		existing.UnambiguousUltra = unambiguousUltra
		return nil, existing, true
	}
	startMS := existing.LastFullTS
	if track.ResetEpochSec > 0 {
		if theoretical := track.ResetEpochSec*1000 - quotaWindowDurationMS(track.Window); theoretical > startMS {
			startMS = theoretical
		}
	}
	if startMS <= 0 {
		startMS = fetchedAtMS
	}
	existing.StandbyFull = false
	existing.HasCleanOrigin = true
	existing.ResetEpochSec = track.ResetEpochSec
	existing.WindowStartTS = startMS
	existing.LastCleanTS = startMS
	existing.LastCleanFraction = 1.0
	existing.LatestFraction = track.RemainingFraction
	existing.LastObservedTS = fetchedAtMS
	existing.BaseTier = baseTier
	existing.PaidTierID = snap.PaidTierID
	existing.CapturedPlanTier = planTier
	existing.CapturedTierSource = tierSource
	existing.UnambiguousUltra = unambiguousUltra
	if !hasInFlight {
		s.settleCleanSegment(ctx, existing, snap, track, fetchedAtMS, 1.0, fallbackEmail, pricing, stdPricing, persistenceEnabled, lastPassthroughMS)
	}
	updateQuotaPair(existing, snap, fetchedAtMS)
	return nil, existing, true
}

func newWindowRecord(
	trackKey, accountID string,
	snap *model.AccountQuotaSnapshot,
	track quotaTrackSnapshot,
	fetchedAtMS int64,
	isStandbyFull bool,
	baseTier model.AccountTier,
	planTier, tierSource string,
	unambiguousUltra bool,
) *quotaledger.QuotaCapacityWindowRecord {
	rec := &quotaledger.QuotaCapacityWindowRecord{
		TrackKey:                trackKey,
		AccountID:               accountID,
		Family:                  track.Family,
		Window:                  track.Window,
		BucketID:                track.BucketID,
		IsSpecialSubBucket:      track.IsSpecialSubBucket,
		ResetEpochSec:           track.ResetEpochSec,
		StandbyFull:             isStandbyFull,
		IsHighPrecisionFraction: isHighPrecisionFraction(track.RemainingFraction),
		LastObservedTS:          fetchedAtMS,
		LastCleanTS:             fetchedAtMS,
		LastCleanFraction:       track.RemainingFraction,
		LatestFraction:          track.RemainingFraction,
		BaseTier:                baseTier,
		PaidTierID:              snap.PaidTierID,
		CapturedPlanTier:        planTier,
		CapturedTierSource:      tierSource,
		UnambiguousUltra:        unambiguousUltra,
	}
	updateQuotaPair(rec, snap, fetchedAtMS)
	if isStandbyFull {
		rec.LastFullTS = fetchedAtMS
		rec.HasCleanOrigin = true
	} else if track.ResetEpochSec > 0 {
		rec.WindowStartTS = track.ResetEpochSec*1000 - quotaWindowDurationMS(track.Window)
	} else {
		rec.WindowStartTS = fetchedAtMS
	}
	return rec
}

func (s *QuotaValueService) settleCleanSegment(
	ctx context.Context,
	rec *quotaledger.QuotaCapacityWindowRecord,
	snap *model.AccountQuotaSnapshot,
	track quotaTrackSnapshot,
	fetchedAtMS int64,
	prevLatestFrac float64,
	fallbackEmail string,
	pricing, stdPricing *store.PricingCatalog,
	persistenceEnabled bool,
	lastPassthroughMS int64,
) {
	deltaF := quotaDelta(rec.LastCleanFraction, track.RemainingFraction)
	if deltaF <= 1e-6 || rec.IsSpecialSubBucket {
		// 离散步长下连续多次刷新可能返回相同余量，常规运行不推进 LastCleanTS；
		// 但跨进程重启后若空闲刷新已确认余量未降且无未计数日志，则推进重启后干净基线。
		if !rec.IsSpecialSubBucket && quotaDelta(prevLatestFrac, track.RemainingFraction) <= 1e-6 {
			s.advancePostRestartCleanCursor(ctx, rec, snap, track, fetchedAtMS, fallbackEmail, persistenceEnabled, lastPassthroughMS)
		}
		return
	}

	// 两次快照之间只结算完成时间在 (上次, 本次] 的请求，长流式请求按完成时刻归属。
	start := max(rec.LastCleanTS+1, rec.WindowStartTS)
	rows, err := s.Activity.QueryOfficialWindowLogs(ctx, rec.AccountID, fallbackEmail, start, fetchedAtMS)
	if err != nil {
		return // 日志查询失败时保留起点，下次刷新重试。
	}
	matchedLogs := filterNewFamilyLogs(rows, track, rec.CapturedPlanTier, rec.CountedLogIDs, snap, s.Identities)

	dirtyReasons := detectSegmentDirtyReasons(
		rec.LastCleanTS, fetchedAtMS, deltaF, matchedLogs,
		persistenceEnabled, s.processStartedAtMS, lastPassthroughMS,
	)
	if len(dirtyReasons) > 0 {
		s.rescueBackfillBeforeDirty(ctx, rec, snap, track, fallbackEmail, pricing, persistenceEnabled)
		rec.DirtyDeltaFraction += deltaF
		for _, reason := range dirtyReasons {
			rec.DirtyReasons = appendUniqueReason(rec.DirtyReasons, reason)
		}
		markLogsCounted(rec, matchedLogs)
	} else {
		// 只记实际匹配请求的区间精度。后续无对应请求的扣减也会推进 LastCleanFraction。
		if isHighPrecisionFraction(rec.LastCleanFraction) || isHighPrecisionFraction(track.RemainingFraction) {
			rec.HasPreciseCleanSegment = true
		}
		rec.CleanDeltaFraction = quotaDelta(rec.CleanDeltaFraction+deltaF, 0)
		accumulateSegmentLogs(rec, matchedLogs, pricing, stdPricing)
	}
	rec.LastCleanTS = fetchedAtMS
	rec.LastCleanFraction = track.RemainingFraction
}
