package reports

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	fiveHourWindowMS        = int64(5 * 60 * 60 * 1000)
	weeklyWindowMS          = int64(7 * 24 * 60 * 60 * 1000)
	fiveHourResetToleranceS = int64(300)
	weeklyResetToleranceS   = int64(1800)
)

type quotaTrackSnapshot struct {
	Family             string
	Window             string
	BucketID           string
	IsSpecialSubBucket bool
	RemainingFraction  float64
	ResetEpochSec      int64
}

func quotaTrackKey(accountID, family, window, bucketID string) string {
	return accountID + "|" + family + "|" + window + "|" + bucketID
}

func quotaWindowDurationMS(window string) int64 {
	if window == model.QuotaWindowWeekly {
		return weeklyWindowMS
	}
	return fiveHourWindowMS
}

func quotaResetToleranceSec(window string) int64 {
	if window == model.QuotaWindowWeekly {
		return weeklyResetToleranceS
	}
	return fiveHourResetToleranceS
}

// 抵消浮点减法在 5%、10%、15% 等边界的舍入误差，不使用整数展示值。
func quotaDelta(before, after float64) float64 {
	return math.Round((before-after)*1e12) / 1e12
}

func isHighPrecisionFraction(f float64) bool {
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 || f >= 1 {
		return false
	}
	scaled := f * 100
	return math.Abs(scaled-math.Round(scaled)) > 1e-4
}

func isSpecialQuotaSubBucket(bucketID string) bool {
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

// extractQuotaTracks 从单账号有效配额快照提取按 (family, window, bucket_id) 隔离的轨道列表。
// 优先从 Groups 按窗口提取，仅在该窗口缺失时回退 Models，绝不跨窗口复制 5h 补造 weekly。
func extractQuotaTracks(snap *model.AccountQuotaSnapshot) []quotaTrackSnapshot {
	if snap == nil || snap.IsError || snap.IsForbidden {
		return nil
	}
	var tracks []quotaTrackSnapshot
	for _, family := range []string{"claude", "gemini"} {
		for _, window := range []string{model.QuotaWindowFiveHour, model.QuotaWindowWeekly} {
			buckets := collectFamilyWindowBuckets(snap, family, window)
			if len(buckets) == 0 {
				continue
			}
			primary := selectEstimateBucket(buckets, family+"-"+window)
			for i, b := range buckets {
				// 多个模型经常复用同一个额度池。同一批日志只能给一个主桶提供样本。
				if i != primary && !isSpecialQuotaSubBucket(b.ID) {
					continue
				}
				frac := clampFraction(b.RemainingFraction, b.IsExhausted)
				resetSec := int64(0)
				if b.ResetTimeEpochSeconds != nil && *b.ResetTimeEpochSeconds > 0 {
					resetSec = *b.ResetTimeEpochSeconds
				}
				bid := strings.TrimSpace(b.ID)
				if bid == "" {
					bid = family + "-" + window
				}
				tracks = append(tracks, quotaTrackSnapshot{
					Family:             family,
					Window:             window,
					BucketID:           bid,
					IsSpecialSubBucket: isSpecialQuotaSubBucket(bid),
					RemainingFraction:  frac,
					ResetEpochSec:      resetSec,
				})
			}
		}
	}
	return tracks
}

// 固定主桶身份，避免不同次快照因剩余比例排序改变而重复采样。
func selectEstimateBucket(buckets []model.ModelQuotaInfo, preferred string) int {
	best := -1
	for i, b := range buckets {
		if isSpecialQuotaSubBucket(b.ID) {
			continue
		}
		if strings.EqualFold(b.ID, preferred) {
			return i
		}
		if best < 0 || b.ID < buckets[best].ID {
			best = i
		}
	}
	return best
}

func collectFamilyWindowBuckets(snap *model.AccountQuotaSnapshot, family, window string) []model.ModelQuotaInfo {
	seen := make(map[string]bool)
	var out []model.ModelQuotaInfo
	addBucket := func(b model.ModelQuotaInfo) {
		if b.Disabled || b.Window != window {
			return
		}
		if math.IsNaN(b.RemainingFraction) || math.IsInf(b.RemainingFraction, 0) {
			return
		}
		bid := strings.TrimSpace(b.ID)
		if bid == "" {
			bid = family + "-" + window
		}
		if seen[bid] {
			return
		}
		seen[bid] = true
		out = append(out, b)
	}
	for _, g := range snap.Groups {
		if !groupMatchesQuotaFamily(g, family) {
			continue
		}
		for _, b := range g.Buckets {
			addBucket(b)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, m := range snap.Models {
		if m.Disabled || m.Window != window {
			continue
		}
		if modelMatchesQuotaFamily(m, family) {
			addBucket(m)
		}
	}
	return out
}

func groupMatchesQuotaFamily(g model.QuotaGroup, target string) bool {
	if g.BucketMatchesScope(target) {
		return true
	}
	fam := strings.ToLower(strings.TrimSpace(g.Family))
	if fam == "" {
		fam = strings.ToLower(strings.TrimSpace(g.ID))
	}
	return strings.HasPrefix(fam, target+"-")
}

func modelMatchesQuotaFamily(m model.ModelQuotaInfo, target string) bool {
	if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
		fam := strings.ToLower(strings.TrimSpace(*m.Family))
		return fam == target || strings.HasPrefix(fam, target+"-")
	}
	return explicitModelFamily(m.ID) == target
}

func clampFraction(f float64, exhausted bool) float64 {
	if exhausted || f <= 0 {
		return 0
	}
	if f >= 1 {
		return 1
	}
	return f
}

// explicitModelFamily 严格判定模型所属官方额度族；未知模型返回空串，绝不盲归 gemini。
func explicitModelFamily(modelID string) string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" || lower == "unknown" {
		return ""
	}
	switch {
	case strings.Contains(lower, "claude"),
		strings.Contains(lower, "anthropic"),
		strings.Contains(lower, "sonnet"),
		strings.Contains(lower, "opus"),
		strings.Contains(lower, "haiku"),
		strings.Contains(lower, "gpt"),
		strings.Contains(lower, "3p"):
		return "claude"
	case strings.Contains(lower, "gemini"),
		strings.Contains(lower, "gemma"),
		strings.Contains(lower, "gecko"),
		strings.Contains(lower, "orchestrator"):
		return "gemini"
	default:
		return ""
	}
}

func resolveOfficialLogModel(
	row store.OfficialWindowLogRow,
	meta quotaLogMetadata,
	snap *model.AccountQuotaSnapshot,
	identities *store.OfficialIdentityRegistry,
) (family string, canonicalID string, reasoningLevel string, pricingKeys []string, usageComplete bool) {
	var identity *model.ActivityModelIdentity
	if strings.TrimSpace(row.ModelIdentityJSON) != "" {
		var parsed model.ActivityModelIdentity
		if json.Unmarshal([]byte(row.ModelIdentityJSON), &parsed) == nil {
			identity = &parsed
		}
	}
	usageComplete = meta.UsageComplete == nil || *meta.UsageComplete
	reasoningLevel = parseOfficialLogReasoningLevel(row, identity, meta.ReasoningLevel)
	candidates := collectLogModelCandidates(row.ModelID, identity)

	for _, cand := range candidates {
		if f, canon := matchModelInSnapshot(snap, cand); f != "" {
			family = f
			if canonicalID == "" {
				canonicalID = canon
			}
			break
		}
	}
	if identities != nil {
		for _, cand := range candidates {
			info := identities.ResolveModelIdentity(cand)
			if info.IsOfficial && !info.Uncertain {
				if canonicalID == "" {
					canonicalID = info.CanonicalID
				}
				if family == "" {
					family = explicitModelFamily(info.CanonicalID)
				}
				break
			}
		}
		pricingKeys = identities.UsagePriceKeys(row.ModelID, true, identity)
	}
	if family == "" {
		for _, cand := range candidates {
			if f := explicitModelFamily(cand); f != "" {
				family = f
				if canonicalID == "" {
					canonicalID = model.NormalizeModelID(cand)
				}
				break
			}
		}
	}
	if canonicalID == "" && len(candidates) > 0 {
		canonicalID = model.NormalizeModelID(candidates[0])
	}
	if stripped := model.StripReasoningSuffixFromModelID(canonicalID); stripped != "" && stripped != canonicalID {
		canonicalID = stripped
		if identities != nil {
			for _, k := range identities.UsagePriceKeys(stripped, true, nil) {
				pricingKeys = appendUniquePriceKey(pricingKeys, k)
			}
		} else {
			pricingKeys = appendUniquePriceKey(pricingKeys, stripped)
		}
	}
	if canonicalID != "" {
		pricingKeys = appendUniquePriceKey(pricingKeys, canonicalID)
		lowerCanon := strings.ToLower(canonicalID)
		switch {
		case strings.HasPrefix(lowerCanon, "gemini-"):
			pricingKeys = appendUniquePriceKey(pricingKeys, "google/"+lowerCanon)
		case strings.HasPrefix(lowerCanon, "claude-"):
			pricingKeys = appendUniquePriceKey(pricingKeys, "anthropic/"+lowerCanon)
		case strings.HasPrefix(lowerCanon, "gpt-"):
			pricingKeys = appendUniquePriceKey(pricingKeys, "openai/"+lowerCanon)
		}
	}
	return family, canonicalID, reasoningLevel, pricingKeys, usageComplete
}

func appendUniquePriceKey(keys []string, item string) []string {
	item = strings.TrimSpace(item)
	if item == "" {
		return keys
	}
	for _, existing := range keys {
		if existing == item {
			return keys
		}
	}
	return append(keys, item)
}

func parseOfficialLogReasoningLevel(row store.OfficialWindowLogRow, identity *model.ActivityModelIdentity, level string) string {
	if lvl := model.NormalizeQuotaReasoningLevel(level); lvl != "" {
		return lvl
	}
	var rawCandidates []string
	if identity != nil {
		for _, ptr := range []*string{
			identity.UpstreamModelID,
			identity.RuntimeModelID,
			identity.RequestedModelID,
			identity.CatalogModelID,
			identity.ProviderModelID,
			identity.ResponseModelID,
		} {
			if ptr != nil && strings.TrimSpace(*ptr) != "" {
				rawCandidates = append(rawCandidates, *ptr)
			}
		}
	}
	rawCandidates = append(rawCandidates, row.ModelID)
	for _, cand := range rawCandidates {
		if lvl := model.InferReasoningLevelFromModelID(cand); lvl != "" {
			return lvl
		}
	}
	if row.ReasoningTokens > 0 {
		return "thinking"
	}
	return ""
}

func collectLogModelCandidates(rawModelID string, identity *model.ActivityModelIdentity) []string {
	seen := make(map[string]bool, 6)
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || store.IsTruncatedResponseModelID(v) || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	if identity != nil {
		for _, ptr := range []*string{
			identity.CanonicalModelID,
			identity.ResponseModelID,
			identity.UpstreamModelID,
			identity.ProviderModelID,
			identity.RuntimeModelID,
			identity.CatalogModelID,
			identity.RequestedModelID,
		} {
			if ptr != nil {
				add(*ptr)
			}
		}
	}
	add(rawModelID)
	return out
}

func matchModelInSnapshot(snap *model.AccountQuotaSnapshot, candidate string) (family string, canonical string) {
	if snap == nil {
		return "", ""
	}
	norm := model.NormalizeModelID(candidate)
	if norm == "" {
		return "", ""
	}
	for _, m := range snap.Models {
		if model.NormalizeModelID(m.ID) != norm &&
			(m.RuntimeModelID == "" || model.NormalizeModelID(m.RuntimeModelID) != norm) {
			continue
		}
		if m.Family != nil {
			f := strings.ToLower(strings.TrimSpace(*m.Family))
			if f == "claude" || strings.HasPrefix(f, "claude-") {
				return "claude", model.NormalizeModelID(m.ID)
			}
			if f == "gemini" || strings.HasPrefix(f, "gemini-") {
				return "gemini", model.NormalizeModelID(m.ID)
			}
		}
		if f := explicitModelFamily(m.ID); f != "" {
			return f, model.NormalizeModelID(m.ID)
		}
	}
	return "", ""
}

// 只解析估算所需的日志字段。旧日志没有额度字段，仍可用于当前周期的初估。
type quotaLogMetadata struct {
	UsageComplete     *bool    `json:"usage_complete"`
	ReasoningLevel    string   `json:"reasoning_level"`
	PlanTier          string   `json:"plan_tier"`
	Family            string   `json:"quota_family"`
	SnapshotSec       int64    `json:"quota_snapshot_at"`
	FiveHourReset     int64    `json:"quota_5h_reset"`
	FiveHourRemaining *float64 `json:"quota_5h_remaining"`
	WeeklyReset       int64    `json:"quota_weekly_reset"`
	WeeklyRemaining   *float64 `json:"quota_weekly_remaining"`
}

func (m quotaLogMetadata) window(window string) (int64, *float64) {
	if window == model.QuotaWindowWeekly {
		return m.WeeklyReset, m.WeeklyRemaining
	}
	return m.FiveHourReset, m.FiveHourRemaining
}
