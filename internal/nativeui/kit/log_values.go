package kit

import (
	"cmp"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"math"
	"strconv"
	"strings"
	"time"
)

// LogMetadata 是两处列表从同一条活动日志读取的字段。页面只额外解析各自的详情。
type LogMetadata struct {
	Parent       string                   `json:"parent_session_id"`
	ToolCalls    []model.ActivityToolCall `json:"tool_calls"`
	Breakdown    *model.ContextBreakdown  `json:"context_breakdown"`
	Limit        int64                    `json:"context_limit_tokens"`
	Complete     *bool                    `json:"usage_complete"`
	Precision    string                   `json:"speed_precision"`
	Plan         string                   `json:"plan_tier"`
	ReasonCode   string                   `json:"decision_reason_code"`
	Decision     string                   `json:"decision_reason"`
	Requested    string                   `json:"requested_model_id"`
	Upstream     string                   `json:"upstream_model_id"`
	Response     string                   `json:"response_model_id"`
	SecondReview bool                     `json:"is_second_review"`
	Runtime      string                   `json:"runtime_model_id"`
	Strategy     string                   `json:"routing_strategy"`
}

// LogMetrics 保留可比较的数值，避免中枢的历史记录持有原始报文。
type LogMetrics struct {
	First, Duration, Context, Limit, Total int64
	Input, Output                          int
	Rate, Cache                            float64
	Estimated, HasCache                    bool
}

func logText(p *string) string { return strings.TrimSpace(model.StringOrEmpty(p)) }
func logNumber(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func LogFailed(l *model.ActivityLog) bool {
	return l.StatusCode >= 400 || logText(l.ErrorSource) != "" || logText(l.ErrorMessage) != ""
}
func LogPending(l *model.ActivityLog) bool { return l.StatusCode == 0 && !LogFailed(l) }
func LogCancelled(l *model.ActivityLog) bool {
	return l.StatusCode == model.StatusClientClosedRequest || logText(l.ErrorSource) == model.ErrorSourceRequestCancelled
}
func LogOfficial(l *model.ActivityLog) bool {
	return l.IsOfficialPassthrough || LogPending(l) && logText(l.ProviderName) == ""
}
func LogStatusColor(pending, failed, cancelled bool, kind string) s.Color {
	switch {
	case cancelled:
		return s.Palette.TextMuted
	case failed:
		return s.Palette.Danger
	case kind == "retrying":
		return s.Palette.Warning
	case pending:
		return s.Palette.Accent
	default:
		return s.Palette.Success
	}
}
func LogStatus(p *Page, l *model.ActivityLog) string {
	switch {
	case LogPending(l):
		return p.T("activityPending")
	case LogCancelled(l):
		return p.T("activityRequestCancelled")
	case LogFailed(l) && l.StatusCode < 400:
		if l.StatusCode == 0 {
			return p.T("activityStatusFailed")
		}
		return p.T("activityStatusFailed") + " (" + strconv.Itoa(l.StatusCode) + ")"
	}
	return strconv.Itoa(l.StatusCode)
}

func LogHasStatus(l *model.ActivityLog) bool {
	if LogPending(l) || l.StatusCode == 200 && !LogFailed(l) {
		return false
	}
	return logText(l.ErrorMessage) == "" || !LogCancelled(l) && l.StatusCode >= 400 && l.StatusCode <= 999
}

func LogHasCheckpoint(l *model.ActivityLog) bool {
	return logText(l.CompressionState) == "compression_task" && l.CheckpointIndex != nil
}

func (meta *LogMetadata) Tool(l *model.ActivityLog) string {
	if tool := logText(l.ToolCallName); tool != "" {
		return tool
	}
	if len(meta.ToolCalls) > 0 {
		return meta.ToolCalls[0].Name
	}
	return ""
}

func (meta *LogMetadata) Model(l *model.ActivityLog, i *model.ActivityModelIdentity) string {
	return LogModelDisplayName(i, logText(l.ModelID), cmp.Or(logText(i.UpstreamModelID), logText(i.ProviderModelID), meta.Upstream), cmp.Or(logText(i.RuntimeModelID), meta.Runtime), cmp.Or(logText(i.RequestedModelID), meta.Requested), cmp.Or(logText(i.ResponseModelID), meta.Response))
}

func (meta *LogMetadata) Action(p *Page, l *model.ActivityLog) string {
	state, tool := logText(l.CompressionState), meta.Tool(l)
	if state == "agent_monitoring" && meta.SecondReview {
		state = "agent_review"
	}
	if state == "image_generation" {
		return p.T("activityContextImageGenDesc")
	}
	phase := model.PhaseCompleted
	if LogPending(l) {
		phase = model.PhaseThinking
	}
	if !model.IsAuxiliaryActionKind(state) && tool == "" {
		if LogFailed(l) {
			return LogStatus(p, l)
		}
		path := strings.ToLower(l.Path)
		switch {
		case path == "/":
			return p.T("activityEndpointPing")
		case path == "/health" || path == "/healthz":
			return p.T("activityEndpointHealth")
		case strings.Contains(path, "completecode"), strings.Contains(path, "inlinecompletion"):
			return p.T("activityTabAutocomplete")
		case strings.Contains(path, "fetchavailablemodels"):
			return p.T("activityEndpointModels")
		case strings.Contains(path, "quota"):
			return p.T("activityEndpointQuotas")
		case strings.Contains(path, "metrics"):
			return p.T("activityEndpointTelemetry")
		}
	}
	_, label, _ := model.ResolveActionLabelForLang(phase, state, tool, "", p.Lang)
	return label
}

func (meta *LogMetadata) Speed(l *model.ActivityLog) (float64, bool) {
	v := float64(0)
	if l.TokensPerSecond != nil {
		v = *l.TokensPerSecond
	}
	if logNumber(l.SpeedMetricsVersion) != model.SpeedMetricsVersionGeneration || logText(l.SpeedUnmeasurableReason) != "" || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	switch meta.Precision {
	case model.SpeedPrecisionExact:
		return v, false
	case model.SpeedPrecisionEstimated:
		return v, true
	}
	chunk := logNumber(l.FirstChunkPerformanceTokens)
	return v, meta.Complete == nil || !*meta.Complete || logNumber(l.ReasoningTokens) > 0 || chunk < 1 || chunk > model.MaxExactFirstChunkTokens || l.IsOfficialPassthrough && logText(l.ToolCallName) != ""
}

func LogCache(l *model.ActivityLog, identity *model.ActivityModelIdentity) (float64, bool) {
	read, total, _, _, multi := identity.GenerationCacheCoverage()
	if !multi {
		if l.InputTokens == nil || l.CacheReadTokens == nil || *l.InputTokens < 0 || *l.CacheReadTokens < 0 || l.CacheWriteTokens != nil && *l.CacheWriteTokens < 0 {
			return 0, false
		}
		read = int64(*l.CacheReadTokens)
		total = read + int64(*l.InputTokens) + int64(max(0, logNumber(l.CacheWriteTokens)))
	}
	if total <= 0 {
		return 0, false
	}
	return math.Round(1000*float64(read)/float64(total)) / 10, true
}

func (meta *LogMetadata) Context(l *model.ActivityLog) (int64, int64) {
	n, limit := int64(-1), meta.Limit
	for _, v := range []*int{l.InputTokens, l.CacheReadTokens, l.CacheWriteTokens} {
		if v != nil && *v >= 0 {
			n = max(n, 0) + int64(*v)
		}
	}
	if b := meta.Breakdown; b != nil {
		if b.TotalTokens > 0 {
			n = b.TotalTokens
		}
		if b.ContextLimit > 0 {
			limit = b.ContextLimit
		}
	}
	return n, limit
}
func LogFirst(l *model.ActivityLog) int64 {
	if l.FirstTokenMs != nil && *l.FirstTokenMs > 0 {
		return *l.FirstTokenMs
	}
	if l.FirstTextMs != nil {
		return *l.FirstTextMs
	}
	return 0
}

func (meta *LogMetadata) Metrics(l *model.ActivityLog, identity *model.ActivityModelIdentity) LogMetrics {
	n, limit := meta.Context(l)
	speed, approx := meta.Speed(l)
	cache, ok := LogCache(l, identity)
	return LogMetrics{First: LogFirst(l), Duration: l.DurationMs, Context: n, Limit: limit, Total: int64(logNumber(l.TotalTokens)), Input: logNumber(l.InputTokens), Output: logNumber(l.OutputTokens), Rate: speed, Estimated: approx, Cache: cache, HasCache: ok}
}

func LogClock(ms int64, withDate bool) string {
	if ms <= 0 {
		return "—"
	}
	layout := "15:04:05"
	if withDate {
		layout = "01-02 15:04:05"
	}
	return time.UnixMilli(ms).Format(layout)
}
func logDuration(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + "ms"
	}
	return fmt.Sprintf("%.2fs", float64(ms)/1000)
}
func logPercent(pct float64) string {
	if pct >= 10 {
		return fmt.Sprintf("%.0f%%", math.Round(pct))
	}
	if pct > 0 {
		return fmt.Sprintf("%.1f%%", pct)
	}
	return "0%"
}
func logTokens(n int64) string {
	if n < 0 {
		return "—"
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return strconv.FormatInt(n, 10)
}
func (m LogMetrics) RateLabel(compact bool) string {
	if m.Rate <= 0 {
		return "—"
	}
	prefix := ""
	if m.Estimated {
		prefix = "≈"
	}
	if compact {
		return fmt.Sprintf("%s%.0ft/s", prefix, math.Round(m.Rate))
	}
	return fmt.Sprintf("%s%.1f t/s", prefix, m.Rate)
}
func (m LogMetrics) CacheLabel() string {
	if !m.HasCache {
		return "—"
	}
	return logPercent(m.Cache)
}
