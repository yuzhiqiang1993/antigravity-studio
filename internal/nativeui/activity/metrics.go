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

func failed(l *model.ActivityLog) bool {
	return l.StatusCode >= 400 || text(l.ErrorSource) != "" || text(l.ErrorMessage) != ""
}

func pending(l *model.ActivityLog) bool { return l.StatusCode == 0 && !failed(l) }

func (a *screen) status(l *model.ActivityLog) string {
	switch {
	case pending(l):
		return a.T("activityPending")
	case text(l.ErrorSource) == model.ErrorSourceRequestCancelled || l.StatusCode == model.StatusClientClosedRequest:
		return a.T("activityRequestCancelled")
	case failed(l) && l.StatusCode < 400:
		if l.StatusCode == 0 {
			return a.T("activityStatusFailed")
		}
		return a.T("activityStatusFailed") + " (" + strconv.Itoa(l.StatusCode) + ")"
	}
	return strconv.Itoa(l.StatusCode)
}

func (a *screen) host(source string) string {
	switch strings.ToLower(source) {
	case "app", "standalone", "antigravity app", "antigravity", "standalone_app", "antigravity_app", "antigravity 2.0", "antigravity_2.0", "antigravity2.0", "hub", "desktop", "electron", "agyhub":
		return a.T("usageSourceApp")
	case "ide", "antigravity ide", "antigravity_ide", "antigravityide", "cockpit", "plugin", "cockpit plugin", "cockpit_plugin":
		return a.T("usageSourceIde")
	case "cli", "antigravity cli", "antigravity_cli", "antigravitycli", "agy", "terminal":
		return a.T("usageSourceCli")
	case "vscode", "extension", "vs code", "vs_code", "visual studio code", "visual_studio_code", "vscodium", "antigravity for vs code":
		return a.T("usageSourceVsCode")
	}
	if a.Private || source == "" {
		return a.T("activityDetailUnknownHost")
	}
	return clean(source)
}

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
	Failure        string                   `json:"failure_kind"`
	Parent         string                   `json:"parent_session_id"`
	ToolCalls      []model.ActivityToolCall `json:"tool_calls"`
	Breakdown      *model.ContextBreakdown  `json:"context_breakdown"`
	Limit          int64                    `json:"context_limit_tokens"`
	Complete       *bool                    `json:"usage_complete"`
	Precision      string                   `json:"speed_precision"`
	PricingMatched bool                     `json:"pricing_matched"`
	CostLowerBound bool                     `json:"cost_lower_bound"`
	Cost           float64                  `json:"cost_usd"`
	Savings        float64                  `json:"savings_usd"`
	Plan           string                   `json:"plan_tier"`
	ReasonCode     string                   `json:"decision_reason_code"`
	Decision       string                   `json:"decision_reason"`
	Requested      string                   `json:"requested_model_id"`
	Upstream       string                   `json:"upstream_model_id"`
	Response       string                   `json:"response_model_id"`
	Step           *int                     `json:"step_number"`
	SecondReview   bool                     `json:"is_second_review"`
	BYOK           *byokInfo                `json:"byok_diagnostics"`
}

type record struct {
	*model.ActivityLog
	meta     metadata
	identity model.ActivityModelIdentity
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

func (r *record) name() string {
	i := &r.identity
	return cmp.Or(text(i.UpstreamModelID), r.meta.Upstream, i.DetailedDisplayName(), text(r.ModelID), text(i.ResponseModelID), r.meta.Response, missing)
}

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

func (a *screen) action(r *record) string {
	state, tool := text(r.CompressionState), text(r.ToolCallName)
	if state == "agent_monitoring" && r.meta.SecondReview {
		state = "agent_review"
	}
	if tool == "" && len(r.meta.ToolCalls) > 0 {
		tool = r.meta.ToolCalls[0].Name
	}
	if state == "image_generation" {
		return a.T("activityContextImageGenDesc")
	}
	phase := model.PhaseCompleted
	if pending(r.ActivityLog) {
		phase = model.PhaseThinking
	}
	if !model.IsAuxiliaryActionKind(state) && tool == "" {
		if failed(r.ActivityLog) {
			return a.status(r.ActivityLog)
		}
		path := strings.ToLower(r.Path)
		switch {
		case path == "/":
			return a.T("activityEndpointPing")
		case path == "/health" || path == "/healthz":
			return a.T("activityEndpointHealth")
		case strings.Contains(path, "completecode"), strings.Contains(path, "inlinecompletion"):
			return a.T("activityTabAutocomplete")
		case strings.Contains(path, "fetchavailablemodels"):
			return a.T("activityEndpointModels")
		case strings.Contains(path, "quota"):
			return a.T("activityEndpointQuotas")
		case strings.Contains(path, "metrics"):
			return a.T("activityEndpointTelemetry")
		}
	}
	_, label, _ := model.ResolveActionLabelForLang(phase, state, tool, "", a.Lang)
	return label
}

func (r *record) first() int64 {
	if value(r.FirstTokenMs) > 0 {
		return *r.FirstTokenMs
	}
	return value(r.FirstTextMs)
}

func (r *record) speed() (float64, bool) {
	v := value(r.TokensPerSecond)
	if value(r.SpeedMetricsVersion) != model.SpeedMetricsVersionGeneration || text(r.SpeedUnmeasurableReason) != "" || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	switch r.meta.Precision {
	case model.SpeedPrecisionExact:
		return v, false
	case model.SpeedPrecisionEstimated:
		return v, true
	}
	chunk := value(r.FirstChunkPerformanceTokens)
	return v, r.meta.Complete == nil || !*r.meta.Complete || value(r.ReasoningTokens) > 0 || chunk < 1 || chunk > model.MaxExactFirstChunkTokens || r.IsOfficialPassthrough && text(r.ToolCallName) != ""
}

func (r *record) throughput() float64 {
	if r.DurationMs <= 0 || r.meta.Complete != nil && !*r.meta.Complete {
		return 0
	}
	n := max(value(r.OutputTokens), 0) + max(value(r.ReasoningTokens), 0)
	return float64(n) * 1000 / float64(r.DurationMs)
}

func (r *record) cachePercent() *float64 {
	read, total, _, _, multi := r.identity.GenerationCacheCoverage()
	if !multi {
		if r.InputTokens == nil || r.CacheReadTokens == nil || *r.InputTokens < 0 || *r.CacheReadTokens < 0 || value(r.CacheWriteTokens) < 0 {
			return nil
		}
		read = int64(*r.CacheReadTokens)
		total = read + int64(*r.InputTokens) + int64(value(r.CacheWriteTokens))
	}
	if total <= 0 {
		return nil
	}
	return new(math.Round(1000*float64(read)/float64(total)) / 10)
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

func (r *record) context() (int64, int64) {
	n := tokenSum(r.InputTokens, r.CacheReadTokens, r.CacheWriteTokens)
	limit := r.meta.Limit
	if b := r.meta.Breakdown; b != nil {
		if b.TotalTokens > 0 {
			n = b.TotalTokens
		}
		if b.ContextLimit > 0 {
			limit = b.ContextLimit
		}
	}
	return n, limit
}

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
