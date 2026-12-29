package activity

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const missing = "--"

func value[T int | int64 | float64 | string](p *T) T {
	if p != nil {
		return *p
	}
	var zero T
	return zero
}

func text(p *string) string { return strings.TrimSpace(value(p)) }

func short(raw string, limit int) string {
	if utf8.RuneCountInString(raw) <= limit {
		return raw
	}
	return string([]rune(raw)[:limit]) + "…"
}

func stamp(ms int64, full bool) string {
	if ms <= 0 {
		return missing
	}
	format := "15:04:05"
	if full {
		format = "2006-01-02 15:04:05.000"
	}
	return time.UnixMilli(ms).Format(format)
}

func duration(ms float64) string {
	if ms <= 0 {
		return missing
	}
	if ms < 1000 {
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.2f s", ms/1000)
}

func measured(ms float64, samples int) string {
	if samples <= 0 {
		return missing
	}
	return duration(ms)
}

func percent(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) + "%" }

func rate(v float64, estimated bool) string {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return missing
	}
	prefix := ""
	if estimated {
		prefix = "≈"
	}
	return fmt.Sprintf("%s%.1f t/s", prefix, v)
}

// 两种速率按样本数选主桶，不把估算值混进精确样本的中位数。
func primary(exact float64, n int, estimate float64, m int) (float64, bool) {
	if n > 0 && exact > 0 && (n >= m || estimate <= 0) {
		return exact, false
	}
	if m > 0 && estimate > 0 {
		return estimate, true
	}
	return 0, false
}

func summaryRate(v model.ActivityStatistics) string {
	if speed, approx := primary(v.ExactP50Tps, v.ExactTpsSamples, v.EstimatedP50Tps, v.EstimatedTpsSamples); speed > 0 {
		return rate(speed, approx)
	}
	if v.TpsSamples > 0 && v.AverageTps > 0 {
		return rate(v.AverageTps, false)
	}
	if v.E2eTpsSamples > 0 && (v.P50E2eTps > 0 || v.AverageE2eTps > 0) {
		return "E2E " + rate(cmp.Or(v.P50E2eTps, v.AverageE2eTps), false)
	}
	return missing
}

func failed(l *model.ActivityLog) bool               { return kit.LogFailed(l) }
func pending(l *model.ActivityLog) bool              { return kit.LogPending(l) }
func (a *screen) status(l *model.ActivityLog) string { return kit.LogStatus(a.Page, l) }

func (a *screen) host(source string) string { return kit.LogHost(a.Page, source) }

var purposes = map[string]string{
	"none": "activityContextNormal", "compression_task": "activityContextCompressionTaskDesc",
	"compressed": "activityContextCompressedDesc", "agent_monitoring": "activityContextAgentMonitoringDesc",
	"agent_review": "activityContextAgentReviewDesc", "prompt_optimize": "activityContextPromptOptimizeDesc",
	"prompt_prediction": "activityContextPromptPredictionDesc", "title_generation": "activityContextTitleGenDesc",
	"chapter_title": "activityContextChapterTitleDesc", "terminal_classifier": "activityContextTerminalClassifierDesc",
	"web_search": "activityContextWebSearchDesc", "image_generation": "activityContextImageGenDesc",
}

func (a *screen) purpose(state string) string {
	if key := purposes[state]; key != "" {
		return a.T(key)
	}
	if state == "" || a.Private {
		return a.T("commonUnknown")
	}
	return clean(state)
}

type metadata struct {
	kit.LogMetadata
	Failure        string    `json:"failure_kind"`
	PricingMatched bool      `json:"pricing_matched"`
	CostLowerBound bool      `json:"cost_lower_bound"`
	Cost           float64   `json:"cost_usd"`
	Savings        float64   `json:"savings_usd"`
	Step           *int      `json:"step_number"`
	BYOK           *byokInfo `json:"byok_diagnostics"`
}

type record struct {
	*model.ActivityLog
	meta          metadata
	identity      model.ActivityModelIdentity
	entry         kit.LogEntry
	layoutMetrics kit.LogRowMetrics
}

func parse(l *model.ActivityLog) *record {
	r := &record{ActivityLog: l}
	if raw := text(l.ModelIdentityJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &r.identity)
	}
	if raw := text(l.ExtraMetadataJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &r.meta)
	}
	return r
}

func (r *record) root() string {
	root, _, _ := strings.Cut(cmp.Or(strings.TrimSpace(r.meta.Parent), text(r.SessionID)), "::")
	return strings.TrimSpace(root)
}

func (r *record) name() string { return cmp.Or(r.meta.Model(r.ActivityLog, &r.identity), missing) }

func (a *screen) target(l *model.ActivityLog) string {
	if !l.IsOfficialPassthrough && text(l.ProviderName) != "" {
		return a.Mask(clean(text(l.ProviderName)))
	}
	if email := cmp.Or(text(l.RoutedAccountEmail), text(l.HostAccountEmail)); email != "" {
		return a.email(email)
	}
	if l.IsOfficialPassthrough {
		return a.T("activityDetailOfficialAccount")
	}
	return missing
}

func (a *screen) email(email string) string {
	if email != "" && a.Private && !strings.Contains(email, "@") {
		return "•••"
	}
	return a.Mask(clean(email))
}

func (a *screen) action(r *record) string { return r.meta.Action(a.Page, r.ActivityLog) }
func (r *record) first() int64            { return kit.LogFirst(r.ActivityLog) }
func (r *record) speed() (float64, bool)  { return r.meta.Speed(r.ActivityLog) }

func (r *record) throughput() float64 {
	if r.DurationMs <= 0 || r.meta.Complete != nil && !*r.meta.Complete {
		return 0
	}
	n := max(value(r.OutputTokens), 0) + max(value(r.ReasoningTokens), 0)
	return float64(n) * 1000 / float64(r.DurationMs)
}

func (r *record) cachePercent() *float64 {
	if v, ok := kit.LogCache(r.ActivityLog, &r.identity); ok {
		return &v
	}
	return nil
}

func (r *record) cacheHit() string {
	if n := r.cachePercent(); n != nil {
		return percent(*n)
	}
	return missing
}

func tokens(n *int) string {
	if n == nil || *n < 0 {
		return missing
	}
	return strconv.Itoa(*n)
}

func tokenSum(parts ...*int) int64 {
	var total int64 = -1
	for _, part := range parts {
		if part != nil && *part >= 0 {
			total = max(total, 0) + int64(*part)
		}
	}
	return total
}

func (r *record) total() string {
	if r.TotalTokens != nil && *r.TotalTokens >= 0 {
		return tokens(r.TotalTokens)
	}
	n := tokenSum(r.InputTokens, r.OutputTokens, r.ReasoningTokens, r.CacheReadTokens, r.CacheWriteTokens, r.UnattributedTokens)
	if n < 0 {
		return missing
	}
	return strconv.FormatInt(n, 10)
}

func (r *record) context() (int64, int64) { return r.meta.Context(r.ActivityLog) }
func contextText(n, limit int64) string {
	if n < 0 {
		return missing
	}
	if limit > 0 {
		return percent(100 * float64(n) / float64(limit))
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return strconv.FormatInt(n, 10)
}

func (r *record) cost() string {
	if !r.meta.PricingMatched || r.meta.Cost <= 0 {
		return ""
	}
	prefix, amount := "≈", math.Round(r.meta.Cost*1000)/1000
	if r.meta.CostLowerBound {
		prefix, amount = "≥", math.Floor(r.meta.Cost*1000)/1000
	}
	if amount == 0 {
		return "<$0.001"
	}
	return fmt.Sprintf("%s$%.3f", prefix, amount)
}

func (r *record) candidates() []string {
	i := &r.identity
	return []string{text(i.VariantID), text(i.ProviderModelID), text(i.RuntimeModelID), text(i.CatalogModelID), text(i.UpstreamModelID), text(i.ResponseModelID), text(i.RequestedModelID), text(i.DisplayName), text(r.ModelID)}
}

// 仅缺少当时上限的记录才回退到服务端批量解析结果，不按模型名猜窗口。
func contextIDs(logs []model.ActivityLog) []string {
	var ids []string
	seen := make(map[string]bool)
	for i := range logs {
		r := parse(&logs[i])
		if n, limit := r.context(); n <= 0 || limit > 0 {
			continue
		}
		for _, id := range r.candidates() {
			if id != "" && !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	return ids
}

func (r *record) resolveContext(profiles map[string]model.EffectiveContextProfile) {
	if _, limit := r.context(); limit > 0 || len(profiles) == 0 {
		return
	}
	for _, id := range r.candidates() {
		if p := profiles[id]; p.WorkingLimit > 0 {
			r.meta.Limit = p.WorkingLimit
			return
		}
	}
}
