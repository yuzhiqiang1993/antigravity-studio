package overview

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只留页面需要的字段。标题以外不携带会话内容、命令参数、原始报文或上游错误正文。
type record struct {
	entry                                                      *kit.LogEntry
	alpha                                                      float32
	phase                                                      model.SessionFlowPhase
	id, session, parent, title, host, source, model, quota     string
	account, hostAccount, provider, strategy, reason, tool     string
	accountID, plan                                            string
	relayed                                                    bool
	requested, upstream, response, action, kind, status, issue string
	official, subagent, live, failed                           bool
	at, duration, ttft, firstText, generation, context, total  int64
	liveAnchor                                                 int64
	contextLimit                                               int64
	input, output, read, write, reasoning, retries, code       int
	rate                                                       string
}

func liveRecord(row model.ActiveSessionNodeState, at int64, lang string) record {
	_, action, _ := model.ResolveSessionActionLabelForLang(&row, lang)
	host := model.NormalizeCoreHostType(row.SourceHost)
	if host == "" {
		host = model.NormalizeOfficialCatalogHostType(row.ClientSourceName)
	}
	r := record{
		alpha: 1, phase: row.FlowPhase, id: row.RequestID, session: cmp.Or(row.SessionID, row.ParentSessionID), parent: row.ParentSessionID, title: row.SessionTitle,
		host: host, source: row.ClientSourceName, model: cmp.Or(row.ModelName, row.RuntimeModelID, row.RequestedModelID),
		quota: row.QuotaBadgeText, official: row.IsOfficial, subagent: row.IsSubagent, live: true,
		account: row.AccountEmail, accountID: row.AccountID, relayed: row.IsRelayed, hostAccount: row.HostAccountEmail, provider: row.ProviderName,
		strategy: row.RoutingStrategy, reason: row.DecisionReasonCode, tool: row.ToolCallName,
		requested: row.RequestedModelID, upstream: row.UpstreamModelID, response: row.ResponseModelID,
		kind: row.ActionKind, action: action, at: at, duration: int64(row.ElapsedSeconds) * 1000,
		ttft: row.TimeToFirstTokenMs, total: row.TokenCount, context: row.ContextTokens,
		input: -1, output: -1, read: -1, write: -1, reasoning: -1,
	}
	if row.IsRetiring {
		r.alpha = min(1, float32(row.ExitAlpha))
		r.live = false
	} else {
		r.liveAnchor = at
	}
	if !row.IsOfficial && r.provider == "" && !strings.Contains(row.AccountEmail, "@") {
		r.provider = row.AccountEmail
	}
	if row.TokensPerSecond > 0 && !math.IsInf(row.TokensPerSecond, 0) {
		r.rate = fmt.Sprintf("%.1f t/s", row.TokensPerSecond)
	}
	return r
}

func number(val *int) int {
	if val == nil {
		return -1
	}
	return *val
}
func millis(val *int64) int64 {
	if val == nil {
		return 0
	}
	return *val
}
func str(val *string) string { return strings.TrimSpace(model.StringOrEmpty(val)) }

func completedRecord(log model.ActivityLog, lang string) record {
	var meta kit.LogMetadata
	var identity model.ActivityModelIdentity
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &meta)
	}
	if log.ModelIdentityJSON != nil {
		_ = json.Unmarshal([]byte(*log.ModelIdentityJSON), &identity)
	}
	entry := meta.Entry(&kit.Page{Lang: lang}, &log, &identity)
	r := record{
		entry: &entry, id: log.ID, session: cmp.Or(str(log.SessionID), meta.Parent), parent: meta.Parent, title: entry.Title,
		host: model.NormalizeOfficialCatalogHostType(entry.Host), source: entry.Host,
		model: entry.Model, official: log.IsOfficialPassthrough, subagent: entry.Subagent, account: str(log.RoutedAccountEmail),
		accountID: entry.AccountID, plan: entry.Plan, relayed: entry.Relayed, hostAccount: str(log.HostAccountEmail), provider: entry.Provider, strategy: entry.Strategy,
		reason: entry.Reason, tool: entry.Tool, requested: cmp.Or(str(identity.RequestedModelID), meta.Requested), upstream: entry.Upstream, response: entry.Response, kind: entry.Kind,
		at: entry.At, duration: entry.Metrics.Duration, ttft: entry.Metrics.First, firstText: millis(log.FirstTextMs), generation: millis(log.GenerationDurationMs),
		contextLimit: entry.Metrics.Limit, context: max(0, entry.Metrics.Context),
		input: entry.Metrics.Input, output: entry.Metrics.Output, read: number(log.CacheReadTokens), write: number(log.CacheWriteTokens),
		reasoning: number(log.ReasoningTokens), total: entry.Metrics.Total, retries: entry.Retries, code: entry.Code,
	}
	if r.reason == "" && strings.HasPrefix(strings.ToLower(meta.Decision), "relay disabled") {
		r.reason = model.ReasonPoolDisabledUseHost
	}
	if entry.Metrics.Rate > 0 {
		r.rate = entry.Metrics.RateLabel(false)
	}
	r.status, r.issue, r.failed = outcome(log)
	if !r.failed && r.status == "topologyTickerSucceeded" && (model.IsAuxiliaryActionKind(r.kind) || str(log.ToolCallName) != "") {
		_, r.action, _ = model.ResolveActionLabelForLang(model.PhaseCompleted, r.kind, str(log.ToolCallName), "", lang)
	}
	return r
}

func outcome(log model.ActivityLog) (key, issue string, failed bool) {
	code, source := log.StatusCode, str(log.ErrorSource)
	if code == 499 || source == model.ErrorSourceRequestCancelled {
		return "topologyTickerCancelled", "", false
	}
	switch source {
	case model.ErrorSourceUpstreamAuth:
		issue = "activityErrorSourceUpstreamAuth"
	case model.ErrorSourceUpstreamTimeout:
		issue = "activityFailureTimeout"
	case model.ErrorSourceUpstreamProtocol:
		issue = "topologyTickerUpstreamProtocol"
	case model.ErrorSourceUpstreamTransport:
		issue = "topologyTickerUpstreamTransport"
	case model.ErrorSourceDownstreamTransport:
		issue = "topologyTickerDownstreamTransport"
	case model.ErrorSourceStudioAdapter:
		issue = "topologyTickerConversionFailed"
	case model.ErrorSourceStudioProxy:
		issue = "topologyTickerProxyFailed"
	case model.ErrorSourceUpstreamResponse:
		issue = "topologyTickerUpstreamError"
	case "ACCOUNT_POOL_PREFLIGHT":
		issue = "topologyTickerNoEligibleAccount"
	}
	switch {
	case code == 429:
		return "topologyTickerFailedCode", "topologyTickerRateLimited", true
	case code >= 400:
		return "topologyTickerFailedCode", issue, true
	case code >= 200 && code < 300 && (source == model.ErrorSourceUpstreamTransport || source == model.ErrorSourceDownstreamTransport):
		return "topologyTickerInterrupted", issue, true
	case source != "" || code < 0 || str(log.ErrorMessage) != "":
		return "topologyTickerFailed", issue, true
	case code >= 200 && code < 400:
		return "topologyTickerSucceeded", "", false
	default:
		return "topologyTickerUnknownStatus", "", false
	}
}

func mergeRecords(live, recent []record) []record {
	// 落库通知和在途广播来自不同线程。同一请求的终态总是优先。
	rows := make([]record, 0, len(live)+len(recent))
	seen := make(map[string]bool, len(recent))
	for _, src := range [][]record{recent, live} {
		for _, r := range src {
			if seen[r.id] || r.id == "" {
				continue
			}
			seen[r.id] = true
			rows = append(rows, r)
		}
	}
	slices.SortStableFunc(rows, func(a, b record) int { return cmp.Compare(b.at, a.at) })
	return rows
}

func (d *dashboard) client(r record) string {
	if r.host != "" {
		return model.HostDisplayName(r.host)
	}
	if !d.Private && r.source != "" {
		return d.display(r.source)
	}
	return d.T("activityDetailUnknownHost")
}

func (d *dashboard) title(r record) string {
	if d.Private {
		return "•••"
	}
	return d.display(cmp.Or(r.title, d.T("activityFilterUntitledSession")))
}

func (d *dashboard) account(value string) string {
	if d.Private && (!strings.Contains(value, "@") || d.Mask(value) == value) {
		return "•••"
	}
	return d.display(value)
}

// 已落库的记录直接采用调用日志的展示数据。在途数据来自实时会话，只在这里适配一次。
func (d *dashboard) logMetrics(r record) kit.LogMetrics {
	if r.entry != nil {
		return r.entry.Metrics
	}
	metrics := kit.LogMetrics{First: r.ttft, Duration: r.duration, Context: r.context, Limit: r.contextLimit, Total: r.total, Input: r.input, Output: r.output}
	if r.rate != "" {
		metrics.Estimated = strings.HasPrefix(r.rate, "≈")
		metrics.Rate, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimPrefix(r.rate, "≈"), " t/s"), 64)
	}
	if r.input >= 0 && r.read >= 0 && r.context > 0 {
		metrics.HasCache = true
		metrics.Cache = math.Round(float64(r.read)*1000/float64(r.context)) / 10
	}
	return metrics
}

func (d *dashboard) logEntry(r record) kit.LogEntry {
	if r.entry != nil {
		return *r.entry
	}
	return kit.LogEntry{
		At: r.at, Pending: r.live, Failed: r.failed, Cancelled: r.status == "topologyTickerCancelled", Official: r.official, Relayed: r.relayed, Subagent: r.subagent,
		Code: r.code, Retries: r.retries, Kind: r.kind, Tool: r.tool, Action: d.status(r), Model: r.model, Response: r.response, Upstream: r.upstream,
		AccountID: r.accountID, Email: cmp.Or(r.account, r.hostAccount), Plan: r.plan, Provider: r.provider, Host: cmp.Or(r.host, r.source),
		Title: r.title, Session: r.session, Strategy: r.strategy, Reason: r.reason, DecisionKey: kit.LogReasonKey(r.reason, ""), IssueKey: r.issue,
	}
}

func (d *dashboard) target(r record) string {
	if !r.official {
		if d.Private || r.provider == "" {
			return d.T("topologyTickerThirdPartyService")
		}
		return d.display(r.provider)
	}
	if r.account != "" {
		return d.account(r.account)
	}
	if r.direct() {
		if r.hostAccount != "" {
			return d.account(r.hostAccount)
		}
		return d.T("topologyTickerClientDirect")
	}
	return d.T("topologyTickerAccountUnconfirmed")
}
func (r record) direct() bool {
	return r.strategy == "DIRECT_BYPASS" || r.reason == model.ReasonPoolDisabledUseHost || r.reason == model.ReasonRelayDisabledKeepHost
}

func (d *dashboard) route(r record) string {
	if !r.official {
		return d.target(r)
	}
	return kit.LogStrategy(d.Page, r.strategy, r.direct())
}

func (d *dashboard) decision(r record) string {
	if !r.official {
		if r.provider == "" {
			return d.T("topologyTickerProviderMissing")
		}
		return d.T("topologyTickerProvider", "provider", d.target(r))
	}
	if r.account == "" {
		if r.direct() {
			return d.T("topologyTickerRelayDisabled")
		}
		return d.T("topologyTickerAccountMissing")
	}
	return d.T(cmp.Or(kit.LogReasonKey(r.reason, ""), "activitySelectionServing"), "target", d.target(r))
}

func (d *dashboard) status(r record) string {
	if r.action != "" {
		return d.display(r.action)
	}
	return d.T(r.status, "code", count(r.code))
}
func (r record) color() s.Color {
	switch {
	case r.failed || r.phase == model.PhaseFailed || r.phase == model.PhaseInterrupted || r.phase == model.PhaseCancelled:
		return s.Palette.Danger
	case r.phase == model.PhaseCompleted || r.phase == model.PhaseFinished:
		return s.Palette.Success
	case r.kind == "retrying":
		return s.Palette.Warning
	case r.live:
		return s.Palette.Accent
	case r.status == "topologyTickerSucceeded":
		return s.Palette.Success
	default:
		return s.Palette.TextMuted
	}
}

func (r record) liveDuration(nowMs int64) int64 {
	if !r.live || r.liveAnchor <= 0 || nowMs <= r.liveAnchor {
		return r.duration
	}
	return max(r.duration, nowMs-r.liveAnchor)
}

func (r record) clock() string {
	if r.at <= 0 {
		return "—"
	}
	return time.UnixMilli(r.at).Format("15:04:05")
}
func (r record) cache() string {
	if r.input < 0 || r.read < 0 || r.context <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", float64(r.read)*100/float64(r.context))
}
func elapsed(ms int64) string {
	if ms < 0 {
		return "—"
	}
	return fmt.Sprintf("%.2f s", float64(ms)/1000)
}
func firstTime(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d ms", ms)
}
