package proxy

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 官方请求显式写出空串，避免前端合并同一请求时沿用上一账号的归属。
type officialActivityModels struct {
	RequestedModelID string `json:"requested_model_id"`
	ResponseModelID  string `json:"response_model_id"`
	UpstreamModelID  string `json:"upstream_model_id"`
}

// officialQuotaActivitySnapshot 记录官方请求终态时内存中归属账号的套餐、推理等级与主桶配额轻量快照。
type officialQuotaActivitySnapshot struct {
	PlanTier             string   `json:"plan_tier,omitempty"`
	QuotaFamily          string   `json:"quota_family,omitempty"`
	ReasoningLevel       string   `json:"reasoning_level,omitempty"`
	Quota5hRemaining     *float64 `json:"quota_5h_remaining,omitempty"`
	Quota5hReset         *int64   `json:"quota_5h_reset,omitempty"`
	QuotaWeeklyRemaining *float64 `json:"quota_weekly_remaining,omitempty"`
	QuotaWeeklyReset     *int64   `json:"quota_weekly_reset,omitempty"`
	QuotaSnapshotAt      int64    `json:"quota_snapshot_at,omitempty"`
}

type activityMetadata struct {
	requestctx.PurposeMetadata
	compressionMetadata
	*store.ActivityUsage
	*officialActivityModels
	*officialQuotaActivitySnapshot

	ToolCalls              []model.ActivityToolCall  `json:"tool_calls,omitempty"`
	SpeedPrecision         string                    `json:"speed_precision,omitempty"`
	ResponseID             string                    `json:"response_id,omitempty"`
	GeneratedImageCount    int                       `json:"generated_image_count,omitempty"`
	GeneratedImageMimeType string                    `json:"generated_image_mime_type,omitempty"`
	ContextBreakdown       *model.ContextBreakdown   `json:"context_breakdown,omitempty"`
	BYOKDiagnostics        *byokDiagnostics          `json:"byok_diagnostics,omitempty"`
	RelayCategory          *string                   `json:"relay_category,omitempty"`
	DecisionReason         *string                   `json:"decision_reason,omitempty"`
	DecisionReasonCode     model.SelectionReasonCode `json:"decision_reason_code,omitempty"`
	RoutingStrategy        *string                   `json:"routing_strategy,omitempty"`
	FailureKind            string                    `json:"failure_kind,omitempty"`
	ContextLimitTokens     int64                     `json:"context_limit_tokens,omitempty"`
	RetryAfterMs           int64                     `json:"retry_after_ms,omitempty"`
}

// writeTo 在所有字段就绪后只编码一次。失败的非官方请求没有意图字段时仍不写元数据。
func (m *activityMetadata) writeTo(log *model.ActivityLog, attribution model.SessionAttribution) {
	if log.IsOfficialPassthrough {
		m.officialActivityModels = &officialActivityModels{
			RequestedModelID: attribution.RequestedModelID,
			ResponseModelID:  attribution.ResponseModelID,
			UpstreamModelID:  attribution.UpstreamModelID,
		}
		identity, _ := json.Marshal(m.officialActivityModels)
		log.ModelIdentityJSON = new(string(identity))
		log.RoutingStrategy = nonEmptyString(attribution.RoutingStrategy)
		if m.ActivityUsage == nil {
			m.ActivityUsage = store.NewActivityUsage(false)
		}
		m.RoutingStrategy = &attribution.RoutingStrategy
		m.DecisionReasonCode = attribution.DecisionReasonCode
		m.DecisionReason = &attribution.DecisionReason
		m.RelayCategory = nil
	} else {
		m.officialQuotaActivitySnapshot = nil
	}
	if data, err := json.Marshal(m); err == nil && len(data) > len("{}") {
		log.ExtraMetadataJSON = new(string(data))
	}
}

// officialQuotaSnapshotMetadata 仅从内存只读快照组装官方请求的套餐与主桶配额字段，
// 严禁发起网络请求或查 SQLite；无归属账号或无有效快照时静默返回 nil。
func (s *Server) officialQuotaSnapshotMetadata(p terminalActivityParams) *officialQuotaActivitySnapshot {
	if s == nil || !p.IsOfficial || s.accountStore == nil {
		return nil
	}
	accountID := strings.TrimSpace(p.AccountID)
	if accountID == "" {
		return nil
	}
	snap, ok := s.accountStore.GetQuotaSnapshot(accountID)
	if !ok || snap.IsError || snap.IsForbidden {
		return nil
	}
	acc := findAccountReadOnly(s.accountStore.AccountsSnapshotReadOnly(), accountID)
	planTier, _, _ := model.ResolveEffectivePlanTier(acc, &snap)
	family := resolveOfficialActivityQuotaFamily(
		s.identities, &snap,
		p.Attribution.UpstreamModelID,
		p.Attribution.ResponseModelID,
		p.ModelID,
		p.Attribution.RequestedModelID,
		p.PricingModelID,
	)

	out := &officialQuotaActivitySnapshot{
		PlanTier:        planTier,
		QuotaFamily:     family,
		ReasoningLevel:  extractOfficialReasoningLevel(p),
		QuotaSnapshotAt: normalizeSnapshotEpochSec(snap.FetchedAt),
	}
	if family != "" {
		if b := extractOfficialPrimaryQuotaBucket(&snap, family, model.QuotaWindowFiveHour); b != nil {
			rem := clampOfficialQuotaFraction(b.RemainingFraction, b.IsExhausted)
			out.Quota5hRemaining = &rem
			if b.ResetTimeEpochSeconds != nil && *b.ResetTimeEpochSeconds > 0 {
				reset := *b.ResetTimeEpochSeconds
				out.Quota5hReset = &reset
			}
		}
		if b := extractOfficialPrimaryQuotaBucket(&snap, family, model.QuotaWindowWeekly); b != nil {
			rem := clampOfficialQuotaFraction(b.RemainingFraction, b.IsExhausted)
			out.QuotaWeeklyRemaining = &rem
			if b.ResetTimeEpochSeconds != nil && *b.ResetTimeEpochSeconds > 0 {
				reset := *b.ResetTimeEpochSeconds
				out.QuotaWeeklyReset = &reset
			}
		}
	}
	return out
}

func extractOfficialReasoningLevel(p terminalActivityParams) string {
	if len(p.BodyBytes) > 0 {
		overrides := byok.ExtractParameterOverrides(p.BodyBytes)
		if overrides.ReasoningLevel != nil {
			if lvl := model.NormalizeQuotaReasoningLevel(*overrides.ReasoningLevel); lvl != "" {
				return lvl
			}
		}
		if overrides.ReasoningBudget != nil && *overrides.ReasoningBudget == 0 {
			return model.ReasoningLevelOff
		}
	}
	for _, raw := range []string{
		p.Attribution.RequestedModelID,
		p.Attribution.UpstreamModelID,
		p.ModelID,
		p.Attribution.ResponseModelID,
	} {
		if lvl := model.InferReasoningLevelFromModelID(raw); lvl != "" {
			return lvl
		}
	}
	return ""
}

func findAccountReadOnly(accounts []model.AccountInfo, accountID string) model.AccountInfo {
	for i := range accounts {
		if accounts[i].ID == accountID {
			return accounts[i]
		}
	}
	return model.AccountInfo{ID: accountID}
}

func resolveOfficialActivityQuotaFamily(
	identities *store.OfficialIdentityRegistry,
	snap *model.AccountQuotaSnapshot,
	candidates ...string,
) string {
	for _, raw := range candidates {
		cand := strings.TrimSpace(raw)
		if cand == "" {
			continue
		}
		if fam := matchSnapshotModelFamily(snap, cand); fam != "" {
			return fam
		}
		return pool.ResolveQuotaScope(identities, snap, cand)
	}
	return ""
}

func matchSnapshotModelFamily(snap *model.AccountQuotaSnapshot, candidate string) string {
	if snap == nil {
		return ""
	}
	norm := model.NormalizeModelID(candidate)
	if norm == "" {
		return ""
	}
	for _, m := range snap.Models {
		if model.NormalizeModelID(m.ID) != norm &&
			(m.RuntimeModelID == "" || model.NormalizeModelID(m.RuntimeModelID) != norm) {
			continue
		}
		if m.Family != nil {
			fam := strings.ToLower(strings.TrimSpace(*m.Family))
			if fam == "claude" || strings.HasPrefix(fam, "claude-") {
				return "claude"
			}
			if fam == "gemini" || strings.HasPrefix(fam, "gemini-") {
				return "gemini"
			}
		}
	}
	return ""
}

func extractOfficialPrimaryQuotaBucket(snap *model.AccountQuotaSnapshot, family string, window model.QuotaWindow) *model.ModelQuotaInfo {
	if snap == nil || family == "" {
		return nil
	}
	var best *model.ModelQuotaInfo
	consider := func(b *model.ModelQuotaInfo) {
		if b.Disabled || b.Window != window || isSpecialOfficialSubBucket(b.ID) {
			return
		}
		if math.IsNaN(b.RemainingFraction) || math.IsInf(b.RemainingFraction, 0) {
			return
		}
		if best == nil || officialBucketLess(*b, *best) {
			best = b
		}
	}
	for gi := range snap.Groups {
		if !officialGroupMatchesFamily(snap.Groups[gi], family) {
			continue
		}
		for bi := range snap.Groups[gi].Buckets {
			consider(&snap.Groups[gi].Buckets[bi])
		}
	}
	if best != nil {
		return best
	}
	for mi := range snap.Models {
		if officialModelMatchesFamily(snap.Models[mi], family) {
			consider(&snap.Models[mi])
		}
	}
	return best
}

func officialGroupMatchesFamily(g model.QuotaGroup, target string) bool {
	if g.BucketMatchesScope(target) {
		return true
	}
	fam := strings.ToLower(strings.TrimSpace(g.Family))
	if fam == "" {
		fam = strings.ToLower(strings.TrimSpace(g.ID))
	}
	return strings.HasPrefix(fam, target+"-")
}

func officialModelMatchesFamily(m model.ModelQuotaInfo, target string) bool {
	if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
		fam := strings.ToLower(strings.TrimSpace(*m.Family))
		return fam == target || strings.HasPrefix(fam, target+"-")
	}
	return pool.ResolveModelFamily(m.ID) == target
}

func isSpecialOfficialSubBucket(bucketID string) bool {
	lower := strings.ToLower(strings.TrimSpace(bucketID))
	if lower == "" {
		return false
	}
	for _, marker := range []string{"argon", "wtu", "promo", "trial", "experimental", "bonus"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func officialBucketLess(a, b model.ModelQuotaInfo) bool {
	af := clampOfficialQuotaFraction(a.RemainingFraction, a.IsExhausted)
	bf := clampOfficialQuotaFraction(b.RemainingFraction, b.IsExhausted)
	if af != bf {
		return af < bf
	}
	ar, br := int64(math.MaxInt64), int64(math.MaxInt64)
	if a.ResetTimeEpochSeconds != nil && *a.ResetTimeEpochSeconds > 0 {
		ar = *a.ResetTimeEpochSeconds
	}
	if b.ResetTimeEpochSeconds != nil && *b.ResetTimeEpochSeconds > 0 {
		br = *b.ResetTimeEpochSeconds
	}
	return ar < br
}

func clampOfficialQuotaFraction(f float64, exhausted bool) float64 {
	if exhausted || f <= 0 {
		return 0
	}
	if f >= 1 {
		return 1
	}
	return f
}

func normalizeSnapshotEpochSec(fetchedAt int64) int64 {
	if fetchedAt <= 0 {
		return 0
	}
	if fetchedAt >= 100_000_000_000 {
		return fetchedAt / 1000
	}
	return fetchedAt
}
