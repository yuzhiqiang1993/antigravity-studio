package overview

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只留页面需要的字段。标题以外不携带会话内容、命令参数、原始报文或上游错误正文。
type record struct {
	alpha                                                      float32
	phase                                                      model.SessionFlowPhase
	id, session, parent, title, host, source, model, quota     string
	account, hostAccount, provider, strategy, reason           string
	requested, upstream, response, action, kind, status, issue string
	official, subagent, live, failed                           bool
	at, duration, ttft, firstText, generation, context, total  int64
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
		account: row.AccountEmail, hostAccount: row.HostAccountEmail, provider: row.ProviderName,
		strategy: row.RoutingStrategy, reason: row.DecisionReasonCode,
		requested: row.RequestedModelID, upstream: row.UpstreamModelID, response: row.ResponseModelID,
		kind: row.ActionKind, action: action, at: at, duration: int64(row.ElapsedSeconds) * 1000,
		ttft: row.TimeToFirstTokenMs, total: row.TokenCount, context: row.ContextTokens,
		input: -1, output: -1, read: -1, write: -1, reasoning: -1,
	}
	if row.IsRetiring {
		r.alpha = min(1, float32(row.ExitAlpha))
	}
	if !row.IsOfficial && r.provider == "" && !strings.Contains(row.AccountEmail, "@") {
		r.provider = row.AccountEmail
	}
	if row.TokensPerSecond > 0 && !math.IsInf(row.TokensPerSecond, 0) {
		r.rate = fmt.Sprintf("%.1f t/s", row.TokensPerSecond)
	}
	return r
}

type logFacts struct {
	model.SessionAttribution
	Precision string `json:"speed_precision"`
	Complete  bool   `json:"usage_complete"`
	Parent    string `json:"parent_session_id"`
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
	var meta logFacts
	var identity model.ActivityModelIdentity
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &meta)
	}
	if log.ModelIdentityJSON != nil {
		_ = json.Unmarshal([]byte(*log.ModelIdentityJSON), &identity)
	}
	r := record{
		id: log.ID, session: cmp.Or(str(log.SessionID), meta.Parent), parent: meta.Parent, title: str(log.SessionTitle),
		host: model.NormalizeOfficialCatalogHostType(str(log.ClientSource)), source: str(log.ClientSource),
		model:    cmp.Or(identity.DetailedDisplayName(), str(log.ModelID), meta.RuntimeModelID, meta.RequestedModelID),
		official: log.IsOfficialPassthrough, subagent: log.IsSubagent, account: str(log.RoutedAccountEmail),
		hostAccount: str(log.HostAccountEmail), provider: str(log.ProviderName), strategy: cmp.Or(meta.RoutingStrategy, str(log.RoutingStrategy)),
		reason: meta.DecisionReasonCode, requested: cmp.Or(str(identity.RequestedModelID), meta.RequestedModelID),
		upstream: cmp.Or(str(identity.UpstreamModelID), str(identity.ProviderModelID), meta.UpstreamModelID),
		response: cmp.Or(str(identity.ResponseModelID), meta.ResponseModelID), kind: str(log.CompressionState),
		at: log.Timestamp, duration: log.DurationMs, ttft: millis(log.FirstTokenMs), firstText: millis(log.FirstTextMs), generation: millis(log.GenerationDurationMs),
		input: number(log.InputTokens), output: number(log.OutputTokens), read: number(log.CacheReadTokens), write: number(log.CacheWriteTokens),
		reasoning: number(log.ReasoningTokens), total: int64(number(log.TotalTokens)), retries: log.RetryCount, code: log.StatusCode,
	}
	if r.ttft <= 0 {
		r.ttft = r.firstText
	}
	if r.reason == "" && strings.HasPrefix(strings.ToLower(meta.DecisionReason), "relay disabled") {
		r.reason = model.ReasonPoolDisabledUseHost
	}
	if r.input >= 0 || r.read >= 0 || r.write >= 0 {
		r.context = int64(max(r.input, 0)) + int64(max(r.read, 0)) + int64(max(r.write, 0))
	}
	r.rate = measuredRate(log, meta)
	r.status, r.issue, r.failed = outcome(log)
	if !r.failed && r.status == "topologyTickerSucceeded" && (model.IsAuxiliaryActionKind(r.kind) || str(log.ToolCallName) != "") {
		_, r.action, _ = model.ResolveActionLabelForLang(model.PhaseCompleted, r.kind, str(log.ToolCallName), "", lang)
	}
	return r
}

func measuredRate(log model.ActivityLog, meta logFacts) string {
	if log.TokensPerSecond == nil || *log.TokensPerSecond <= 0 || math.IsNaN(*log.TokensPerSecond) || math.IsInf(*log.TokensPerSecond, 0) ||
		number(log.SpeedMetricsVersion) != model.SpeedMetricsVersionGeneration || str(log.SpeedUnmeasurableReason) != "" {
		return ""
	}
	first := number(log.FirstChunkPerformanceTokens)
	estimate := !meta.Complete || number(log.ReasoningTokens) > 0 || first < 1 || first > model.MaxExactFirstChunkTokens || (log.IsOfficialPassthrough && str(log.ToolCallName) != "")
	text := fmt.Sprintf("%.1f t/s", *log.TokensPerSecond)
	if meta.Precision == model.SpeedPrecisionEstimated || (meta.Precision != model.SpeedPrecisionExact && estimate) {
		return "≈" + text
	}
	return text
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
	if r.direct() {
		return d.T("hostDirectLabel")
	}
	if r.strategy == "" {
		return d.T("trayDispatchStrategyUnrecorded")
	}
	strategy := strings.ToUpper(strings.TrimSpace(r.strategy))
	switch strategy {
	case "FAILOVER":
		strategy = model.StrategyFailoverRelay
	case "STICKY":
		strategy = model.StrategyStickySession
	case "SWRR":
		strategy = model.StrategyRoundRobin
	case model.StrategyFailoverRelay, model.StrategyStickySession, model.StrategyResetFirst, model.StrategyRoundRobin:
	default:
		return d.T("trayDispatchStrategyUnrecorded")
	}
	return model.SelectionStrategyLabel(strategy, d.Lang)
}

var reasonKeys = map[string]string{
	model.ReasonSelectedPrimaryHost: "activitySelectionHost", model.ReasonKeepCurrentRelayServing: "activitySelectionContinueBackup",
	model.ReasonTempBackupModelPermission: "activitySelectionFailover", model.ReasonPrimaryUnavailableFailover: "activitySelectionFailover",
	model.ReasonKeepRelayServingAfterFailure: "activitySelectionContinueBackup", model.ReasonFailoverNextBackup: "activitySelectionRetryBackup",
	model.ReasonFailoverNextBackupKeepMapping: "activitySelectionRetryBackup", model.ReasonRestoredPrimaryAfterFailure: "activitySelectionRestored",
	model.ReasonResetFirstEarliestWeekly: "activitySelectionWeeklyReset", model.ReasonAuxiliaryWithoutBinding: "activitySelectionAuxiliary",
	model.ReasonStickyReusedBinding: "activitySelectionSticky", model.ReasonStickyInheritedParent: "activitySelectionParent",
	model.ReasonStickyBoundNew: "activitySelectionBind", model.ReasonStickyTempModelPermission: "activitySelectionFailover",
	model.ReasonAuxiliaryReusedSameFamily: "activitySelectionAuxiliary", model.ReasonAuxiliaryReusedOtherFamily: "activitySelectionAuxiliary",
	model.ReasonSWRRSelected: "activitySelectionRoundRobin", model.ReasonSWRRSelectedAfterFailure: "activitySelectionRoundRobinRetry",
	model.ReasonLastGaspHost: "activitySelectionFallback", model.ReasonLastGaspBackup: "activitySelectionFallback",
	model.ReasonCircuitBreakerSoftBypass: "activitySelectionFallback", model.ReasonSingleAccountAdmitted: "activitySelectionDirect",
	model.ReasonSingleAccountKeepAdmitted: "activitySelectionDirect", model.ReasonPoolDisabledUseHost: "activitySelectionDisabled",
	model.ReasonRelayDisabledKeepHost: "activitySelectionDisabled",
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
	return d.T(cmp.Or(reasonKeys[r.reason], "activitySelectionServing"), "target", d.target(r))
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
func tokens(n int64) string {
	if n < 0 {
		return "—"
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}
