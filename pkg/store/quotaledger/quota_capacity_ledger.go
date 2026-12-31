package quotaledger

import (
	"encoding/json"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	QuotaCapacityLedgerVersion = 1
	MaxSealedQuotaWindows      = 300
	MaxPendingCommunitySamples = 32
	PendingCommunitySampleTTL  = 14 * 24 * time.Hour
)

// QuotaModelContextBucket 记录单窗口内按 (model_id, reasoning_level, context_bucket) 分桶的 5 维 Token 汇总，
// 以单条请求的提示词长度确定费率档位。旧台账的 std / over_200k 仍可读取。
type QuotaModelContextBucket struct {
	ModelID          string   `json:"model_id"`
	ReasoningLevel   string   `json:"reasoning_level,omitempty"`
	ContextBucket    string   `json:"context_bucket"` // "std" | "over_200k"
	PricingKeys      []string `json:"pricing_keys,omitempty"`
	ReqCount         int      `json:"req_count"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	ReasoningTokens  int64    `json:"reasoning_tokens"`
	MatchedAtCapture bool     `json:"matched_at_capture"`
}

// TotalTokens 返回该分桶的 5 维互斥 Token 总和。
func (b QuotaModelContextBucket) TotalTokens() int64 {
	return b.InputTokens + b.OutputTokens + b.CacheReadTokens + b.CacheWriteTokens + b.ReasoningTokens
}

// QuotaLocalBackfill 只保存采集起点之前的本机用量，不参与实时游标推进或社区上报。
type QuotaLocalBackfill struct {
	StartMS         int64                               `json:"start_ms"`
	ObservedAtMS    int64                               `json:"observed_at_ms"`
	DeltaFraction   float64                             `json:"delta_fraction"`
	WeeklyDelta     float64                             `json:"weekly_delta,omitempty"` // 仅 5 小时补算段的同期周扣减。
	StartFraction   float64                             `json:"start_fraction"`
	ReqCount        int                                 `json:"req_count"`
	IncompleteCalls int                                 `json:"incomplete_calls,omitempty"`
	ModelBuckets    map[string]*QuotaModelContextBucket `json:"model_buckets"`
}

// QuotaPairedUsage 只保存在本机 5 小时记录中。两项扣减共用起止快照，周窗口可以早于这次 5 小时窗口开始。
type QuotaPairedUsage struct {
	FiveHourDelta     float64 `json:"five_hour_delta"`
	WeeklyDelta       float64 `json:"weekly_delta"`
	FiveHourRemaining float64 `json:"five_hour_remaining"`
	WeeklyRemaining   float64 `json:"weekly_remaining"`
	// 同一 5h/周窗口周期内的首尾起点快照，用于冲抵上游并发预扣退还导致的微回升误差。
	SpanStartFiveHour float64 `json:"span_start_five_hour,omitempty"`
	SpanStartWeekly   float64 `json:"span_start_weekly,omitempty"`
	SpanBaseFiveHour  float64 `json:"span_base_five_hour,omitempty"`
	SpanBaseWeekly    float64 `json:"span_base_weekly,omitempty"`
	SpanActive        bool    `json:"span_active,omitempty"`
	FiveHourResetSec  int64   `json:"five_hour_reset_sec,omitempty"`
	WeeklyResetSec    int64   `json:"weekly_reset_sec"`
	WeeklyBucketID    string  `json:"weekly_bucket_id"`
	AnchorTS          int64   `json:"anchor_ts,omitempty"`
	PreciseWeekly     bool    `json:"precise_weekly,omitempty"`
}

// QuotaCapacityWindowRecord 记录单个轨道 (account_id, family, window, bucket_id) 的窗口台账。
type QuotaCapacityWindowRecord struct {
	TrackKey                string                              `json:"track_key"`
	AccountID               string                              `json:"account_id"`
	Family                  string                              `json:"family"`
	Window                  string                              `json:"window"`
	BucketID                string                              `json:"bucket_id"`
	IsSpecialSubBucket      bool                                `json:"is_special_sub_bucket,omitempty"`
	ResetEpochSec           int64                               `json:"reset_epoch_sec,omitempty"`
	StandbyFull             bool                                `json:"standby_full,omitempty"`
	LastFullTS              int64                               `json:"last_full_ts,omitempty"`
	IsHighPrecisionFraction bool                                `json:"is_high_precision_fraction,omitempty"`
	HasPreciseCleanSegment  bool                                `json:"has_precise_clean_segment,omitempty"`
	LocalBackfill           *QuotaLocalBackfill                 `json:"local_backfill,omitempty"`
	PairedUsage             QuotaPairedUsage                    `json:"paired_usage,omitzero"`
	BackfillMinTS           int64                               `json:"backfill_min_ts,omitempty"`
	WindowStartTS           int64                               `json:"window_start_ts,omitempty"`
	LastCleanTS             int64                               `json:"last_clean_ts,omitempty"`
	LastObservedTS          int64                               `json:"last_observed_ts,omitempty"`
	LastCleanFraction       float64                             `json:"last_clean_fraction"`
	LatestFraction          float64                             `json:"latest_fraction"`
	HasCleanOrigin          bool                                `json:"has_clean_origin"`
	CleanDeltaFraction      float64                             `json:"clean_delta_fraction"`
	DirtyDeltaFraction      float64                             `json:"dirty_delta_fraction"`
	DirtyReasons            []string                            `json:"dirty_reasons,omitempty"`
	CountedLogIDs           map[string]bool                     `json:"counted_log_ids,omitempty"`
	BaseTier                model.AccountTier                   `json:"base_tier"`
	PaidTierID              string                              `json:"paid_tier_id,omitempty"`
	CapturedPlanTier        string                              `json:"captured_plan_tier"`
	CapturedTierSource      string                              `json:"captured_tier_source"`
	UnambiguousUltra        bool                                `json:"unambiguous_ultra,omitempty"`
	ModelBuckets            map[string]*QuotaModelContextBucket `json:"model_buckets,omitempty"`
	PricedCostUSD           float64                             `json:"priced_cost_usd"`
	PricedTokens            int64                               `json:"priced_tokens"`
	UnpricedTokens          int64                               `json:"unpriced_tokens"`
	IncompleteCalls         int                                 `json:"incomplete_calls,omitempty"`
	ReqCount                int                                 `json:"req_count"`
	SealedAtMS              int64                               `json:"sealed_at_ms,omitempty"`
}

// QuotaCommunityUploadSample 是严格脱敏、不可逆、与服务端契约对齐的待上报窗口样本。
type QuotaCommunityUploadSample struct {
	SampleHash           string  `json:"sample_hash"`
	PlanTier             string  `json:"plan_tier"`
	TierSource           string  `json:"tier_source"`
	Family               string  `json:"family"`
	WindowType           string  `json:"window_type"`
	WindowDay            string  `json:"window_day"`
	CleanDeltaFraction   float64 `json:"clean_delta_fraction"`
	CleanRatio           float64 `json:"clean_ratio"`
	RequestCount         int     `json:"request_count"`
	FullCostUSD          float64 `json:"full_cost_usd"`
	FullTotalTokens      float64 `json:"full_total_tokens"`
	FullInputTokens      float64 `json:"full_input_tokens"`
	FullOutputTokens     float64 `json:"full_output_tokens"`
	FullCacheReadTokens  float64 `json:"full_cache_read_tokens"`
	FullCacheWriteTokens float64 `json:"full_cache_write_tokens"`
	FullReasoningTokens  float64 `json:"full_reasoning_tokens"`
	CacheHitRatio        float64 `json:"cache_hit_ratio"`
	PricingCoverageRatio float64 `json:"pricing_coverage_ratio"`
	DominantModel        string  `json:"dominant_model"`
	DominantModelShare   float64 `json:"dominant_model_share"`
	EnqueuedAtMS         int64   `json:"enqueued_at_ms,omitempty"`
}

// WireSample 返回清除本机队列时间戳后的纯上报样本载荷，可直接序列化发往服务端。
func (s QuotaCommunityUploadSample) WireSample() QuotaCommunityUploadSample {
	s.EnqueuedAtMS = 0
	return s
}

// QuotaCapacityLedgerFile 对应 <RootDir>/quota_capacity_ledger.v1.json 持久化结构。
type QuotaCapacityLedgerFile struct {
	Version                 int                                   `json:"version"`
	ActiveWindows           map[string]*QuotaCapacityWindowRecord `json:"active_windows"`
	SealedWindows           []QuotaCapacityWindowRecord           `json:"sealed_windows"`
	PendingCommunitySamples []QuotaCommunityUploadSample          `json:"pending_community_samples,omitempty"`
}

// QuotaCapacityLedgerStore 并发安全管理本地额度窗口台账并原子落盘。
type QuotaCapacityLedgerStore struct {
	mu      sync.RWMutex
	path    string
	data    QuotaCapacityLedgerFile
	nowFunc func() time.Time
}

// NewQuotaCapacityLedgerStore 创建并加载台账仓储；文件缺失或损坏时初始化为空台账。
func NewQuotaCapacityLedgerStore(path string) *QuotaCapacityLedgerStore {
	st := &QuotaCapacityLedgerStore{
		path:    path,
		data:    emptyQuotaCapacityLedger(),
		nowFunc: time.Now,
	}
	if path != "" {
		st.loadLocked()
	}
	return st
}

// SetNowFunc 覆写台账内部用于过期裁剪的时钟函数（供测试时间推进使用）。
func (s *QuotaCapacityLedgerStore) SetNowFunc(fn func() time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.nowFunc = time.Now
		return
	}
	s.nowFunc = fn
}

func (s *QuotaCapacityLedgerStore) nowMSLocked() int64 {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc().UnixMilli()
	}
	return time.Now().UnixMilli()
}

func emptyQuotaCapacityLedger() QuotaCapacityLedgerFile {
	return QuotaCapacityLedgerFile{
		Version:       QuotaCapacityLedgerVersion,
		ActiveWindows: make(map[string]*QuotaCapacityWindowRecord),
		SealedWindows: []QuotaCapacityWindowRecord{},
	}
}

func (s *QuotaCapacityLedgerStore) loadLocked() {
	raw, err := os.ReadFile(s.path)
	if err != nil || len(raw) == 0 {
		return
	}
	var parsed QuotaCapacityLedgerFile
	if json.Unmarshal(raw, &parsed) != nil {
		return
	}
	if parsed.Version == 0 {
		parsed.Version = QuotaCapacityLedgerVersion
	}
	if parsed.ActiveWindows == nil {
		parsed.ActiveWindows = make(map[string]*QuotaCapacityWindowRecord)
	}
	if parsed.SealedWindows == nil {
		parsed.SealedWindows = []QuotaCapacityWindowRecord{}
	}
	s.data = parsed
	pruneLedgerLimitsLocked(&s.data, s.nowMSLocked())
}

// Snapshot 返回台账的独立深拷贝，调用方可安全并发只读聚合。
func (s *QuotaCapacityLedgerStore) Snapshot() QuotaCapacityLedgerFile {
	if s == nil {
		return emptyQuotaCapacityLedger()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneQuotaCapacityLedger(s.data)
}

// PendingCommunityCount 返回当前待上报社区样本数量。
func (s *QuotaCapacityLedgerStore) PendingCommunityCount() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.data.PendingCommunitySamples)
}

// Update 在排他锁下更新台账，仅在回调返回 true 时裁剪并原子落盘。
func (s *QuotaCapacityLedgerStore) Update(mutator func(*QuotaCapacityLedgerFile) bool) error {
	if s == nil || mutator == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	draft := cloneQuotaCapacityLedger(s.data)
	if !mutator(&draft) {
		return nil
	}
	draft.Version = QuotaCapacityLedgerVersion
	pruneLedgerLimitsLocked(&draft, s.nowMSLocked())
	if err := s.persistLocked(&draft); err != nil {
		return err
	}
	s.data = draft
	return nil
}

// ClearPendingCommunitySamples 立即清空本地待上报社区样本队列并原子落盘。
func (s *QuotaCapacityLedgerStore) ClearPendingCommunitySamples() error {
	return s.Update(func(ledger *QuotaCapacityLedgerFile) bool {
		if len(ledger.PendingCommunitySamples) == 0 {
			return false
		}
		ledger.PendingCommunitySamples = nil
		return true
	})
}

func (s *QuotaCapacityLedgerStore) persistLocked(draft *QuotaCapacityLedgerFile) error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	payload, err := json.Marshal(draft)
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(s.path, payload, true)
}

func pruneLedgerLimitsLocked(ledger *QuotaCapacityLedgerFile, nowMS int64) {
	const activeWindowMaxStaleMS = 30 * 24 * 60 * 60 * 1000
	if len(ledger.ActiveWindows) > 0 {
		var latestActiveTS int64
		for key, rec := range ledger.ActiveWindows {
			if rec == nil {
				delete(ledger.ActiveWindows, key)
				continue
			}
			if ts := activeWindowLastTS(rec); ts > latestActiveTS {
				latestActiveTS = ts
			}
		}
		if latestActiveTS > activeWindowMaxStaleMS {
			staleCutoff := latestActiveTS - activeWindowMaxStaleMS
			for key, rec := range ledger.ActiveWindows {
				if ts := activeWindowLastTS(rec); ts > 0 && ts < staleCutoff {
					delete(ledger.ActiveWindows, key)
				}
			}
		}
	}
	if len(ledger.SealedWindows) > MaxSealedQuotaWindows {
		ledger.SealedWindows = append([]QuotaCapacityWindowRecord(nil), ledger.SealedWindows[len(ledger.SealedWindows)-MaxSealedQuotaWindows:]...)
	}
	if len(ledger.PendingCommunitySamples) == 0 {
		return
	}
	cutoffMS := nowMS - PendingCommunitySampleTTL.Milliseconds()
	kept := make([]QuotaCommunityUploadSample, 0, len(ledger.PendingCommunitySamples))
	seen := make(map[string]bool, len(ledger.PendingCommunitySamples))
	for _, sample := range ledger.PendingCommunitySamples {
		if sample.SampleHash == "" || seen[sample.SampleHash] {
			continue
		}
		if sample.EnqueuedAtMS > 0 && sample.EnqueuedAtMS < cutoffMS {
			continue
		}
		seen[sample.SampleHash] = true
		kept = append(kept, sample)
	}
	if len(kept) > MaxPendingCommunitySamples {
		kept = kept[len(kept)-MaxPendingCommunitySamples:]
	}
	ledger.PendingCommunitySamples = kept
}

func activeWindowLastTS(rec *QuotaCapacityWindowRecord) int64 {
	if rec == nil {
		return 0
	}
	ts := max(rec.LastObservedTS, max(rec.LastCleanTS, max(rec.WindowStartTS, rec.LastFullTS)))
	if rec.PairedUsage.AnchorTS > ts {
		ts = rec.PairedUsage.AnchorTS
	}
	if rec.LocalBackfill != nil && rec.LocalBackfill.ObservedAtMS > ts {
		ts = rec.LocalBackfill.ObservedAtMS
	}
	return ts
}

func cloneQuotaCapacityLedger(src QuotaCapacityLedgerFile) QuotaCapacityLedgerFile {
	out := QuotaCapacityLedgerFile{
		Version:                 src.Version,
		ActiveWindows:           make(map[string]*QuotaCapacityWindowRecord, len(src.ActiveWindows)),
		SealedWindows:           make([]QuotaCapacityWindowRecord, len(src.SealedWindows)),
		PendingCommunitySamples: slices.Clone(src.PendingCommunitySamples),
	}
	for k, rec := range src.ActiveWindows {
		if rec != nil {
			cp := cloneQuotaWindowRecord(*rec)
			out.ActiveWindows[k] = &cp
		}
	}
	for i := range src.SealedWindows {
		out.SealedWindows[i] = cloneQuotaWindowRecord(src.SealedWindows[i])
	}
	return out
}

func cloneQuotaWindowRecord(src QuotaCapacityWindowRecord) QuotaCapacityWindowRecord {
	src.DirtyReasons = slices.Clone(src.DirtyReasons)
	src.CountedLogIDs = maps.Clone(src.CountedLogIDs)
	src.ModelBuckets = cloneQuotaBuckets(src.ModelBuckets)
	if src.LocalBackfill != nil {
		backfill := *src.LocalBackfill
		backfill.ModelBuckets = cloneQuotaBuckets(backfill.ModelBuckets)
		src.LocalBackfill = &backfill
	}
	return src
}

func cloneQuotaBuckets(src map[string]*QuotaModelContextBucket) map[string]*QuotaModelContextBucket {
	if len(src) == 0 {
		return nil
	}
	buckets := make(map[string]*QuotaModelContextBucket, len(src))
	for k, b := range src {
		if b != nil {
			cp := *b
			cp.PricingKeys = slices.Clone(b.PricingKeys)
			buckets[k] = &cp
		}
	}
	return buckets
}
