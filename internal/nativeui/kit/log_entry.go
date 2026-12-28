package kit

import (
	"cmp"
	s "github.com/egoist/mygo/style"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// LogEntry 同时供中枢和调用日志使用，不保存原始请求、错误正文或完整元数据。
type LogEntry struct {
	At                                                            int64
	Pending, Failed, Cancelled, Official, Relayed, Subagent       bool
	Code, Retries                                                 int
	Kind, Tool, Action, Checkpoint, StatusTag                     string
	Model, Response, Upstream                                     string
	AccountID, Email, Plan, Provider                              string
	Host, Title, Session, Strategy, Reason, DecisionKey, IssueKey string
	Metrics                                                       LogMetrics
}

func (meta *LogMetadata) Entry(p *Page, l *model.ActivityLog, identity *model.ActivityModelIdentity) LogEntry {
	entry := LogEntry{
		At: l.Timestamp, Pending: LogPending(l), Failed: LogFailed(l), Cancelled: LogCancelled(l),
		Official: LogOfficial(l), Relayed: l.IsRelayed, Subagent: l.IsSubagent, Code: l.StatusCode, Retries: l.RetryCount,
		Kind: logText(l.CompressionState), Tool: meta.Tool(l), Action: meta.Action(p, l),
		Model: meta.Model(l, identity), Response: cmp.Or(logText(identity.ResponseModelID), meta.Response),
		Upstream:  cmp.Or(logText(identity.UpstreamModelID), logText(identity.ProviderModelID), meta.Upstream),
		AccountID: logText(l.RoutedAccountID), Email: cmp.Or(logText(l.RoutedAccountEmail), logText(l.HostAccountEmail)), Plan: meta.Plan, Provider: logText(l.ProviderName),
		Host: logText(l.ClientSource), Title: logText(l.SessionTitle), Session: cmp.Or(meta.Parent, logText(l.SessionID)),
		Strategy: cmp.Or(logText(l.RoutingStrategy), meta.Strategy), Reason: meta.ReasonCode,
		DecisionKey: LogReasonKey(meta.ReasonCode, meta.Decision), Metrics: meta.Metrics(l, identity),
	}
	if entry.Failed {
		entry.IssueKey = LogFailureKey(l)
	}
	if LogHasCheckpoint(l) {
		entry.Checkpoint = strconv.Itoa(*l.CheckpointIndex)
	}
	if LogHasStatus(l) {
		entry.StatusTag = LogStatus(p, l)
		if entry.Cancelled && entry.StatusTag != entry.Action && l.StatusCode > 0 {
			entry.StatusTag = strconv.Itoa(l.StatusCode)
		}
	}
	return entry
}

func (e *LogEntry) Tier(tiers AccountTiers) string {
	if !e.Official {
		return ""
	}
	return tiers.ForLog(e.AccountID, e.Email, e.Plan)
}

func (e *LogEntry) Target(p *Page) string {
	if !e.Official {
		if p.Private || e.Provider == "" {
			return p.T("topologyTickerThirdPartyService")
		}
		return p.Mask(SafeMessage(e.Provider))
	}
	if e.Email != "" {
		if p.Private && (!strings.Contains(e.Email, "@") || p.Mask(e.Email) == e.Email) {
			return "•••"
		}
		return p.Mask(SafeMessage(e.Email))
	}
	return p.T("activityDetailOfficialAccount")
}

func (e *LogEntry) LayoutMetrics(p *Page) LogRowMetrics {
	return LogRowMetrics{Official: e.Official, Subagent: e.Subagent,
		HasStatus:  e.Retries > 0 || e.Checkpoint != "" || e.StatusTag != "",
		TargetName: e.Target(p), HasTier: e.Official && (e.Email != "" || e.AccountID != "" || e.Plan != "")}
}

func (e *LogEntry) Row(p *Page, layout LogTableLayout, width float32, tiers func() AccountTiers, metrics ui.Reader[LogMetrics]) LogRowData {
	display := func(value string) string { return p.Mask(SafeMessage(value)) }
	host := LogHost(p, e.Host)
	short := host
	switch host {
	case p.T("usageSourceApp"):
		short = "App"
	case p.T("usageSourceCli"):
		short = "CLI"
	case p.T("usageSourceIde"):
		short = "IDE"
	}
	title := LogSessionName(p, e.Title)
	r := LogRowData{
		Pending: e.Pending, Failed: e.Failed, Cancelled: e.Cancelled, StatusColor: LogStatusColor(e.Pending, e.Failed, e.Cancelled, e.Kind),
		Clock: LogClock(e.At, layout.Date), ActionLabel: display(e.Action), ToolName: e.Tool, Kind: e.Kind,
		Subagent: e.Subagent, Retries: e.Retries, Checkpoint: e.Checkpoint, StatusTag: e.StatusTag,
		HostKey: e.Host, HostShort: short, SessionTitle: title,
		ModelDisplay: display(cmp.Or(e.Model, p.T("modelsUnknownName"))), ResponseModel: display(e.Response),
		Official: e.Official, ShowBYOKTag: !e.Official && layout.RouteKey == "activityColRouteTarget",
		TargetText: e.Target(p), OwnerWidth: layout.OwnerWidth(width), Metrics: e.Metrics, Updates: metrics,
	}
	if e.Failed && e.IssueKey != "" {
		r.Failure = p.T(e.IssueKey)
	}
	if !layout.Cluster && e.Session != "" {
		id, _, _ := strings.Cut(e.Session, "::")
		r.RenderSession = func() {
			ui.Text("·").Style(MutedStyle)
			LogSessionTitle(p, id, title, false, SessionActions{})
		}
	}
	if e.Official {
		r.Tier = func() string { return e.Tier(tiers()) }
	}
	r.Summary = func(m LogMetrics) DispatchSummary {
		sum := DispatchSummary{Status: r.ActionLabel, StatusColor: r.StatusColor, StatusCode: e.Code, Subagent: e.Subagent, Retries: e.Retries,
			Clock: LogClock(e.At, false), Model: r.ModelDisplay, Target: r.TargetText, Official: e.Official, ClickHint: p.T("dispatchTableClickDetailHint")}
		if e.Title != "" || e.Session != "" {
			sum.SessionLine = host + " · " + title
		}
		if r.ResponseModel != "" && r.ResponseModel != sum.Model {
			sum.ActualLabel, sum.ActualModel = p.T("modelsRouteResponse"), r.ResponseModel
		} else if upstream := display(e.Upstream); upstream != "" && upstream != sum.Model {
			sum.ActualLabel, sum.ActualModel = p.T("modelsRouteSent"), upstream
		}
		if e.Official {
			strategy := e.Strategy
			if strategy == "" && e.Relayed {
				strategy = model.StrategyFailoverRelay
			}
			direct := strategy == "DIRECT_BYPASS" || e.Reason == model.ReasonPoolDisabledUseHost || e.Reason == model.ReasonRelayDisabledKeepHost || e.DecisionKey == "activitySelectionDisabled"
			sum.Strategy = LogStrategy(p, strategy, direct)
			if e.DecisionKey != "" {
				sum.Decision = p.T(e.DecisionKey, "target", sum.Target)
			}
		} else {
			sum.Strategy = p.T("topologyTickerThirdPartyService")
			sum.Decision = p.T("topologyTickerProvider", "provider", sum.Target)
		}
		if e.IssueKey != "" {
			sum.Issue = p.T(e.IssueKey)
			sum.Decision = ""
		}
		sum.Metrics = m.summary(p, e.Pending)
		return sum
	}
	return r
}

func (m LogMetrics) summary(p *Page, pending bool) []string {
	var items []string
	if m.First > 0 {
		items = append(items, p.T("activityMetricFirstToken")+" "+logDuration(m.First))
	}
	if m.Duration > 0 {
		key := "topologyTickerDuration"
		if pending {
			key = "topologyTickerElapsed"
		}
		items = append(items, p.T(key)+" "+logDuration(m.Duration))
	}
	if m.Rate > 0 {
		items = append(items, m.RateLabel(false))
	}
	if m.HasCache {
		items = append(items, p.T("topologyTickerCache")+" "+strconv.FormatFloat(m.Cache, 'f', -1, 64)+"%")
	}
	if m.Context > 0 {
		items = append(items, p.T("trayDispatchContextShort")+" "+FormatCompactTokens(p.Lang, m.Context))
	}
	if m.Input >= 0 {
		items = append(items, p.T("topologyTickerInput")+" "+FormatCompactTokens(p.Lang, int64(m.Input)))
	}
	if m.Output >= 0 {
		items = append(items, p.T("topologyTickerOutput")+" "+FormatCompactTokens(p.Lang, int64(m.Output)))
	}
	return items
}

// BindLogRow 仅绑定一次事件。实时记录通过 reader 更新，虚拟列表复用同一行及悬停说明。
func BindLogRow(el ui.Element, p *Page, row ui.Reader[LogRowData], layout func() LogTableLayout) {
	el.Children(func() {
		ui.Dynamic(func() {
			data := row.Get()
			LogRowContent(p, data, layout())
			if data.Failure != "" {
				ui.Text(data.Failure).Style(dispatchMono, s.FontSize(12.5), s.FontWeight(s.Medium), s.BreakAll(true), s.MaxLines(2),
					s.Margin(0, 14, 10, 14), s.Padding(6, 12), s.Radius(6), s.BorderWidth(1), s.TextColor(data.StatusColor),
					s.BorderColor(data.StatusColor.Alpha(.22)), s.Background(data.StatusColor.Alpha(.045)))
			}
		})
	})
	AttachDispatchTooltip(el, p, func(track bool) DispatchSummary {
		data := row.Peek()
		if track {
			data = row.Get()
		}
		m := data.Metrics
		if data.Updates != nil {
			if track {
				m = data.Updates.Get()
			} else {
				m = data.Updates.Peek()
			}
		}
		return data.Summary(m)
	}, func() string {
		if tier := row.Get().Tier; tier != nil {
			return tier()
		}
		return ""
	})
}

func LogSessionName(p *Page, title string) string {
	if p.Private {
		return p.T("activityFilterSession") + "  •••"
	}
	return SafeMessage(cmp.Or(title, p.T("activityFilterUntitledSession")))
}

// SessionActions 仅在日志页补充搜索高亮、项目路径和复制附加信息。
type SessionActions struct {
	Highlight func(string) ui.Element
	Workspace func() string
	Copy      func()
	Copied    func() bool
}

func LogSessionTitle(p *Page, id, label string, group bool, actions SessionActions) {
	item := ui.Row().Group().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(dispatchSecondary))
	if group {
		item.Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	}
	canCopy := !p.Private && id != ""
	if canCopy {
		if actions.Copy == nil {
			copied := ui.NewSignal(false)
			var stop func()
			var disposed bool
			ui.OnCleanup(func() {
				disposed = true
				if stop != nil {
					stop()
				}
			})
			actions.Copied = copied.Get
			actions.Copy = func() {
				ctx := ui.Current()
				WriteClipboardThen(ctx, SafeMessage(id), func(err error) {
					if disposed {
						return
					}
					if stop != nil {
						stop()
					}
					copied.Set(err == nil)
					if err != nil {
						p.Toast(p.T("commonCopyFailed"))
						return
					}
					p.Toast(p.T("commonCopied"))
					stop = ctx.After(1500*time.Millisecond, func() { copied.Set(false); stop = nil })
				})
			}
		}
		item.Label(p.T("sessionsCopySessionId")).Role(ui.RoleButton).Focusable().OnClick(actions.Copy).Tooltip(func() string {
			if actions.Copied() {
				return p.T("activityPayloadCopied")
			}
			tip := label
			if actions.Workspace != nil {
				if ws := actions.Workspace(); ws != "" {
					tip += "\n" + p.T("activitySessionProject", "project", ws)
				}
			}
			return tip + "\n" + p.T("activityCopySessionHint", "id", SafeMessage(id))
		}).Style(s.Hover(s.TextColor(s.Palette.Accent)), s.Pressed(s.Opacity(.7)), logFeedback)
	} else {
		item.Tooltip(label)
	}
	item.Children(func() {
		if group {
			Icon("message-square", 14).Style(s.TextColor(TitleColor))
		}
		if actions.Highlight != nil {
			actions.Highlight(label).Style(s.SingleLine(true), s.MinWidth(0))
		} else {
			ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0))
		}
		if canCopy {
			ui.Show(actions.Copied, func() { Icon("check", 12).Style(s.TextColor(s.Palette.Success)) }, func() {
				Icon("copy", 11).Style(s.Opacity(0), s.GroupHover(s.Opacity(.85)), s.GroupFocusWithin(s.Opacity(.85)), logFeedback)
			})
		}
	})
}
