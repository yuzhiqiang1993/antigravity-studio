package tray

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
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const dispatchLimit = 20

// 只留托盘用到的字段，错误正文和原始报文不进入视图状态。
type dispatchItem struct {
	model.SessionAttribution
	id, name, source, account, accountID             string
	label, target, issue                             string
	at, duration, ttft, total, context, output, read int64
	rate                                             float64
	official, subagent, pending, failed, estimated   bool
}

func (v *trayView) applySessions(rows []model.ActiveSessionNodeState) {
	v.active.Set(model.ActiveSessionCount(rows))
	v.updateDispatchRows(rows)
}

func (v *trayView) updateDispatchRows(rows []model.ActiveSessionNodeState) {
	if v.menu {
		return
	}
	live := make([]dispatchItem, 0, len(rows))
	started := make(map[string]int64, len(rows))
	now := time.Now().UnixMilli()
	for _, row := range rows {
		if row.RequestID == "" {
			continue
		}
		at := cmp.Or(v.startedAt[row.RequestID], now-int64(max(0, row.ElapsedSeconds))*1000)
		started[row.RequestID] = at
		kind, label, target := model.ResolveSessionActionLabelForLang(&row, v.Lang)
		if kind == "background_task" {
			label = v.T("trayDispatchBackgroundTaskShort")
			if row.BackgroundTaskCount > 1 {
				label = v.T("trayDispatchBackgroundTasksShort", "count", strconv.Itoa(row.BackgroundTaskCount))
			}
		} else if kind == "thinking" {
			label = v.T("trayDispatchThinkingShort")
		} else if kind == "responding" {
			label = v.T("trayDispatchStreamingShort")
		}
		row.DecisionReason = ""
		item := dispatchItem{
			SessionAttribution: row.SessionAttribution, id: row.RequestID, at: at,
			name:   cmp.Or(row.ModelName, row.RuntimeModelID, row.RequestedModelID),
			source: cmp.Or(row.ClientSourceName, row.SourceHost), account: row.AccountEmail, accountID: row.AccountID,
			official: row.IsOfficial, subagent: row.IsSubagent, label: label, target: target,
			total: row.TokenCount, context: row.ContextTokens, ttft: row.TimeToFirstTokenMs, rate: row.TokensPerSecond,
			duration: int64(row.ElapsedSeconds) * 1000,
		}
		switch row.FlowPhase {
		case model.PhaseDispatching, model.PhaseThinking, model.PhaseStreamingBack:
			item.pending = true
		case model.PhaseFailed, model.PhaseInterrupted:
			item.failed = true
		case model.PhaseCancelled:
			item.issue = "topologyTickerCancelled"
		}
		live = append(live, item)
	}
	v.startedAt = started
	v.sessions.Set(live)
}

func observed[T int | int64 | float64](n *T) T {
	if n != nil && *n > 0 {
		return *n
	}
	return 0
}

func completedDispatch(log model.ActivityLog) dispatchItem {
	var attr model.SessionAttribution
	var identity model.ActivityModelIdentity
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &attr)
	}
	if log.ModelIdentityJSON != nil {
		_ = json.Unmarshal([]byte(*log.ModelIdentityJSON), &identity)
	}
	attr.RequestedModelID = cmp.Or(model.StringOrEmpty(identity.RequestedModelID), attr.RequestedModelID)
	attr.UpstreamModelID = cmp.Or(model.StringOrEmpty(identity.UpstreamModelID), attr.UpstreamModelID)
	attr.ResponseModelID = cmp.Or(model.StringOrEmpty(identity.ResponseModelID), attr.ResponseModelID)
	attr.HostAccountEmail = cmp.Or(model.StringOrEmpty(log.HostAccountEmail), attr.HostAccountEmail)
	attr.ProviderName = cmp.Or(model.StringOrEmpty(log.ProviderName), attr.ProviderName)
	attr.RoutingStrategy = cmp.Or(attr.RoutingStrategy, model.StringOrEmpty(log.RoutingStrategy))
	attr.StatusCode = log.StatusCode
	if strings.HasPrefix(strings.ToLower(attr.DecisionReason), "relay disabled") {
		attr.DecisionReasonCode = model.ReasonPoolDisabledUseHost
	}
	attr.DecisionReason = ""
	item := dispatchItem{
		SessionAttribution: attr, id: log.ID, at: log.Timestamp, duration: log.DurationMs,
		name:   cmp.Or(identity.DetailedDisplayName(), model.StringOrEmpty(log.ModelID), attr.RuntimeModelID, attr.RequestedModelID),
		source: model.StringOrEmpty(log.ClientSource), accountID: model.StringOrEmpty(log.RoutedAccountID), account: model.StringOrEmpty(log.RoutedAccountEmail),
		official: log.IsOfficialPassthrough, subagent: log.IsSubagent,
		ttft: cmp.Or(observed(log.FirstTokenMs), observed(log.FirstTextMs)), read: int64(observed(log.CacheReadTokens)),
		total: int64(observed(log.TotalTokens)), output: int64(observed(log.OutputTokens)),
	}
	item.context = int64(observed(log.InputTokens)) + item.read + int64(observed(log.CacheWriteTokens))
	if log.InputTokens == nil || *log.InputTokens < 0 || (log.CacheWriteTokens != nil && *log.CacheWriteTokens < 0) {
		item.read = 0
	}
	if observed(log.SpeedMetricsVersion) == model.SpeedMetricsVersionGeneration && model.StringOrEmpty(log.SpeedUnmeasurableReason) == "" {
		item.rate = observed(log.TokensPerSecond)
		item.estimated = store.IsActivitySpeedEstimated(model.StringOrEmpty(log.ExtraMetadataJSON), observed(log.ReasoningTokens),
			observed(log.FirstChunkPerformanceTokens), log.IsOfficialPassthrough, model.StringOrEmpty(log.ToolCallName))
	}
	source := strings.TrimSpace(model.StringOrEmpty(log.ErrorSource))
	if log.StatusCode == model.StatusClientClosedRequest || source == model.ErrorSourceRequestCancelled {
		item.issue = "topologyTickerCancelled"
		return item
	}
	item.failed = log.StatusCode >= 400 || log.StatusCode < 0 || source != "" || strings.TrimSpace(model.StringOrEmpty(log.ErrorMessage)) != ""
	switch source {
	case model.ErrorSourceUpstreamTransport:
		item.issue = "topologyTickerUpstreamTransport"
	case model.ErrorSourceDownstreamTransport:
		item.issue = "topologyTickerDownstreamTransport"
	case model.ErrorSourceUpstreamProtocol:
		item.issue = "topologyTickerUpstreamProtocol"
	case model.ErrorSourceStudioAdapter:
		item.issue = "topologyTickerConversionFailed"
	case model.ErrorSourceStudioProxy:
		item.issue = "topologyTickerProxyFailed"
	case "ACCOUNT_POOL_PREFLIGHT":
		item.issue = "topologyTickerNoEligibleAccount"
	}
	if log.StatusCode == 429 {
		item.issue = "topologyTickerRateLimited"
	}
	return item
}

// 后到的已完成日志优先于同 ID 在途快照，按请求起始时间倒序截取，随后才做异常筛选。
func mergeDispatch(first, last []dispatchItem) []dispatchItem {
	index := make(map[string]int, len(first)+len(last))
	out := make([]dispatchItem, 0, len(first)+len(last))
	for _, rows := range [][]dispatchItem{first, last} {
		for _, row := range rows {
			if row.id == "" {
				continue
			}
			if i, ok := index[row.id]; ok {
				out[i] = row
				continue
			}
			index[row.id] = len(out)
			out = append(out, row)
		}
	}
	slices.SortStableFunc(out, func(a, b dispatchItem) int { return cmp.Compare(b.at, a.at) })
	return out[:min(len(out), dispatchLimit)]
}

func (v *trayView) loadLogs() {
	v.loadingLogs, v.incoming = true, nil
	var rows []dispatchItem
	v.Load("logs", func() error {
		logs, err := v.Svc.GetRecentLogs(dispatchLimit)
		for _, log := range logs {
			if log.ID != "" && log.StatusCode != 0 {
				rows = append(rows, completedDispatch(log))
			}
		}
		return err
	}, func(err error) {
		if err == nil {
			v.logs.Set(mergeDispatch(rows, v.incoming))
		} else {
			v.Error(err)
		}
		v.loadingLogs, v.incoming = false, nil
	})
}

func (v *trayView) dispatchPanel() {
	filter, expanded, note := ui.NewSignal(0), ui.NewSignal(""), ui.NewSignal(false)
	ui.DynamicOn(v.data.Get, func(d *trayData) { v.scheduleCard(d, note) })
	rows := ui.NewMemoFunc(func() []dispatchItem { return mergeDispatch(v.sessions.Get(), v.logs.Get()) }, slices.Equal)
	errors := ui.NewMemoFunc(func() []dispatchItem {
		var failed []dispatchItem
		for _, r := range rows.Get() {
			if r.failed {
				failed = append(failed, r)
			}
		}
		return failed
	}, slices.Equal)
	visible := ui.NewMemoFunc(func() []dispatchItem {
		if filter.Get() == 1 {
			return errors.Get()
		}
		return rows.Get()
	}, slices.Equal)
	ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(5), s.Padding(2, 0, 0), s.Wrap(true), s.NoShrink(true)).Children(func() {
		title := v.T("trayDispatchRecentLogsTitle")
		ui.Row().Style(s.Gap(6)).Children(func() { kit.Icon("activity", 13).Style(s.TextColor(kit.TitleColor)); ui.Text(title).Style(trayTitle) })
		ui.DynamicOn(func() [2]int { return [2]int{len(rows.Get()), len(errors.Get())} }, func(n [2]int) {
			all := v.T("trayDispatchFilterAll", "count", strconv.Itoa(n[0]))
			failed := v.T("trayDispatchFilterErrors", "count", strconv.Itoa(n[1]))
			seg := traySegment(filter, title, all, failed)
			seg.Style(s.MinHeight(27))
			seg.Choice(0).Style(s.Padding(2, 8), s.Radius(6), s.Checked(s.TextColor(trayText.Alpha(.93))))
			seg.Choice(1).OnClick(func() {
				if filter.Peek() == 1 {
					filter.Set(0)
				} else if n[1] > 0 {
					filter.Set(1)
				}
			}).Style(s.Padding(2, 8), s.Radius(6), s.When(n[1] > 0, s.TextColor(s.Palette.Danger)), s.Checked(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.16)))).Disabled(func() bool { return n[1] == 0 && filter.Get() == 0 })
		})
	})
	ui.Show(func() bool { return len(visible.Get()) > 0 }, func() {
		ui.ScrollView().Scrollbars(false).Style(trayLedger, s.Overflow(s.Scroll), s.Padding(0, 0, 4), s.MinHeight(0)).Children(func() {
			first := ui.NewMemo(func() string {
				if items := visible.Get(); len(items) > 0 {
					return items[0].id
				}
				return ""
			})
			ui.ForStore(visible, func(r dispatchItem) string { return r.id }, func(item *ui.Store[dispatchItem]) { v.dispatchRow(item, expanded, first) })
		})
	}, func() {
		ui.Column().Style(trayLedger, s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 16)).Children(func() {
			ui.Text(func() string {
				if filter.Get() == 1 {
					return v.T("trayDispatchEmptyErrorLogs")
				}
				return v.T("trayDispatchEmptyLogs")
			}).Style(trayCaption, s.FontSize(11.5), s.TextAlign(s.Center))
		})
	})
}

func (v *trayView) status(row dispatchItem) (string, s.Color) {
	switch {
	case row.pending:
		return cmp.Or(row.label, v.T("trayDispatchInFlightStatus")), s.Palette.Accent
	case row.failed && row.StatusCode >= 400:
		return v.T("trayDispatchFailedCode", "code", strconv.Itoa(row.StatusCode)), s.Palette.Danger
	case row.failed:
		return cmp.Or(row.label, v.T("topologyTickerFailed")), s.Palette.Danger
	case row.issue != "":
		return v.T(row.issue), s.Palette.TextMuted
	case row.duration <= 0:
		return "—", s.Palette.TextMuted
	default:
		return fmt.Sprintf("%.2fs", float64(row.duration)/1000), traySuccessDot
	}
}

func toggleRow(current *ui.Signal[string], key string) {
	if current.Peek() == key {
		current.Set("")
	} else {
		current.Set(key)
	}
}

func (v *trayView) dispatchRow(item *ui.Store[dispatchItem], expanded *ui.Signal[string], first ui.Reader[string]) {
	id := item.Peek().id
	open := func() bool { return expanded.Get() == id }
	name := func() string { return v.Mask(cmp.Or(item.Get().name, v.T("modelsUnknownName"))) }
	clock := func(layout string) string { return time.UnixMilli(item.Get().at).Format(layout) }
	ui.ButtonBase().Label(name).Expanded(open).OnClick(func() { toggleRow(expanded, id) }).
		Style(trayAction, s.Radius(0), s.Width(s.Fill), s.MinHeight(37), s.Gap(6), s.Padding(5, 9, 7, 12),
			s.When(func() bool { return first.Get() != id }, s.MinHeight(38), s.BorderWidth(1, 0, 0, 0), s.BorderColor(trayBorder.Alpha(.42))),
			s.Dynamic(func() s.Attr {
				return s.When(open() || item.Get().pending, s.Background(trayPrimary().Alpha(.08)), s.TextColor(kit.TitleColor()))
			})).Children(func() {
		ui.DynamicOn(func() [2]bool { r := item.Get(); return [2]bool{r.pending, r.failed} }, func([2]bool) {
			r := item.Peek()
			if r.pending {
				ui.Dynamic(func() { stateDot(kit.TitleColor(), true) })
			} else {
				_, tone := v.status(r)
				dot(tone)
			}
		})
		ui.Row().Style(s.Grow(1), s.Gap(8), s.MinWidth(0)).Children(func() {
			ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0), trayMono, s.FontSize(12), s.LetterSpacing(-.2), s.FontWeight(650), s.Y(-.5)).TooltipTruncated()
			ui.Show(func() bool { return item.Get().subagent }, func() {
				ui.Text(v.T("trayDispatchSubagentBadge")).Style(trayCaption, s.Background(trayBorder.Alpha(.5)), s.Padding(1, 6), s.Radius(4), s.SingleLine(true), s.MaxWidth(68), s.NoShrink(true))
			})
		})
		ui.Text(func() string { label, _ := v.status(item.Get()); return label }).Style(trayMono, s.Y(-.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.MaxWidth(112), s.When(func() bool { return item.Get().failed }, s.TextColor(s.Palette.Danger))).TooltipTruncated()
		ui.Text(func() string { return clock("15:04") }).Tooltip(func() string { return clock("15:04:05") }).Style(trayMono, trayCaption, s.Y(-.5), s.NoShrink(true), s.Width(36), s.TextAlign(s.End))
		trayDisclosure(open)
	})
	// 流式指标更新只更新展开内容，保留父行的键盘焦点与折叠动画进度。
	trayDetail(open, 4, func() { ui.Dynamic(func() { v.receipt(item.Get(), clock("15:04:05")) }) })
}

func trayDisclosure(open func() bool) {
	kit.Icon("chevron-right", 13).Style(s.TextColor(trayMuted), s.When(open, s.Rotate(90), s.TextColor(s.Palette.Accent)))
}

func trayDetail(open func() bool, gap int, body func()) {
	ui.Show(open, func() {
		ctx := ui.Current()
		ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Padding(2, 12, 10), s.FontSize(11), s.Background(s.Palette.Accent.Alpha(.07)),
			s.When(func() bool { return !ctx.Preferences().ReduceMotion }, traySlide, s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)))).Children(func() {
			ui.Column().Style(s.Padding(4, 0, 4, 10), s.Gap(gap)).Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Width(2), s.Top(2), s.Bottom(2), s.Radius(1), s.Background(s.Palette.Accent))
				body()
			})
		})
	})
}

func (v *trayView) receipt(row dispatchItem, clock string) {
	parts := []string{v.Mask(cmp.Or(row.source, v.T("topologyTickerUnknownSource")))}
	if !row.official {
		parts = append(parts, v.T("trayDispatchThirdPartyService"))
	} else if row.RoutingStrategy != "" {
		parts = append(parts, v.Mask(model.SelectionStrategyLabel(row.RoutingStrategy, v.Lang)))
	}
	if reason := v.reason(row); reason != "" {
		parts = append(parts, reason)
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Text(strings.Join(parts, " · ")).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Medium))
		ui.Text(clock).Style(trayCaption, trayMono, s.NoShrink(true))
	})
	tier := ""
	serving := cmp.Or(row.ProviderName, v.T("topologyTickerProviderMissing"))
	if row.official {
		serving = cmp.Or(row.account, row.HostAccountEmail, v.T("topologyTickerAccountUnconfirmed"))
		d := v.data.Get()
		if acc := pool.ResolveHostAccount(d.accounts, model.AccountDecisionContext{HostAccountID: row.accountID, HostAccountEmail: serving}); acc != nil {
			tier = d.tier(*acc)
		}
	}
	tip := v.Mask(serving)
	if row.official && row.HostAccountEmail != "" && row.HostAccountEmail != serving {
		tip = v.T("trayDispatchDetailHost", "host", v.Mask(row.HostAccountEmail), "serving", v.Mask(serving))
	}
	ui.Row().Tooltip(tip).Style(s.Gap(6)).Children(func() {
		ui.Text(v.T("trayDispatchDetailServing")).Style(trayCaption)
		ui.Text(v.Mask(serving)).Style(trayMono, trayLine, s.FontWeight(s.Semibold)).Selectable()
		if tier != "" {
			kit.DrawTierBadge(v.Page, tier, true)
		}
	})
	for _, field := range [][2]string{{"modelsRouteRequested", row.RequestedModelID}, {"modelsRouteSent", row.UpstreamModelID}, {"modelsRouteResponse", row.ResponseModelID}} {
		if field[0] == "modelsRouteSent" && field[1] == "" {
			continue
		}
		ui.Text(v.T("modelsLabelValue", "label", v.T(field[0]), "value", v.Mask(cmp.Or(field[1], v.T("modelsRouteNotRecorded"))))).Style(trayCaption).Selectable()
	}
	if row.pending && row.target != "" && !v.Private {
		ui.Text(row.label+" · "+row.target).Style(s.TextColor(kit.TitleColor), s.MaxLines(2))
	}
	if metrics := v.metrics(row); metrics != "" {
		ui.Text(metrics).Style(trayMono)
	}
}

func (v *trayView) reason(row dispatchItem) string {
	if row.issue != "" {
		return v.T(row.issue)
	}
	if row.failed {
		return v.T("topologyTickerFailed")
	}
	switch row.DecisionReasonCode {
	case model.ReasonSelectedPrimaryHost, model.ReasonPoolDisabledUseHost, model.ReasonRelayDisabledKeepHost:
		return v.T("trayDispatchReasonHost")
	case model.ReasonStickyReusedBinding, model.ReasonStickyInheritedParent:
		return v.T("trayDispatchReasonSticky")
	case model.ReasonStickyBoundNew:
		return v.T("trayDispatchReasonBound")
	case model.ReasonResetFirstEarliestWeekly:
		return v.T("trayDispatchReasonWeeklyReset")
	case model.ReasonPrimaryUnavailableFailover:
		return v.T("trayDispatchReasonFailover")
	case model.ReasonFailoverNextBackup, model.ReasonFailoverNextBackupKeepMapping, model.ReasonSWRRSelectedAfterFailure:
		return v.T("trayDispatchReasonRetry")
	case model.ReasonSWRRSelected:
		return v.T("trayDispatchReasonRoundRobin")
	}
	return ""
}

func (v *trayView) metrics(row dispatchItem) string {
	var parts []string
	if row.context > 0 {
		parts = append(parts, v.T("trayDispatchContextShort")+" "+compactCount(row.context))
	} else if row.total > 0 {
		parts = append(parts, v.T("trayDispatchTotalShort")+" "+compactCount(row.total))
	}
	if row.output > 0 {
		parts = append(parts, v.T("trayDispatchOutputShort")+" "+compactCount(row.output))
	}
	if row.rate > 0 && !math.IsInf(row.rate, 0) {
		rate := fmt.Sprintf("%.1f %s", row.rate, v.T("trayTokensPerSecondUnit"))
		if row.estimated {
			rate = "≈" + rate
		}
		parts = append(parts, rate)
	} else if row.ttft > 0 {
		parts = append(parts, fmt.Sprintf("%s %.2fs", v.T("trayDispatchTtftShort"), float64(row.ttft)/1000))
	}
	if row.read > 0 && row.context > 0 {
		parts = append(parts, v.T("trayDispatchCacheBadge", "pct", fmt.Sprint(math.Round(100*float64(row.read)/float64(row.context)))))
	}
	return strings.Join(parts, "  ")
}
