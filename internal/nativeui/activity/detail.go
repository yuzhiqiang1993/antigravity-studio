package activity

import (
	"cmp"
	"regexp"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (a *screen) field(key, val string) {
	if val == "" {
		return
	}
	ui.Row().Style(line, s.Align(s.Start), s.Gap(12), s.FontSize(12)).Children(func() {
		ui.Text(a.T(key)).Style(s.MaxWidth(s.Percent(42)), s.TextColor(s.Palette.TextMuted))
		ui.Text(val).Style(s.Grow(1), s.MinWidth(0), s.TextAlign(s.End), s.FontWeight(s.Semibold), s.BreakAll(true)).Selectable()
	})
}

func (a *screen) route(r *record) {
	l := r.ActivityLog
	a.field("activityDetailTimestamp", stamp(l.Timestamp, true))
	if safeID.MatchString(l.ID) && !a.Private {
		ui.Row().Style(line).Children(func() {
			ui.Text("ID").Style(kit.MutedStyle)
			ui.Text(l.ID).Style(mono, s.FontSize(12), s.Grow(1), s.TextAlign(s.End), s.BreakAll(true)).Selectable()
			kit.IconButton("copy", a.T("commonCopy"), func() { a.copy(l.ID) }).Style(s.Height(22), s.Width(22))
		})
	}
	a.field("activityDetailMethod", clean(l.Method))
	a.field("activityDetailPath", a.path(l.Path))
	a.field("activityDetailClientSource", a.host(text(l.ClientSource)))
	if id := r.root(); id != "" {
		if text(l.SessionTitle) != "" || a.Private {
			a.field("activityDetailSessionTitle", a.session(text(l.SessionTitle), id))
		}
		if !a.Private {
			a.field("activityDetailStickySession", clean(cmp.Or(text(l.SessionID), id)))
		}
		kit.Toolbar(func() {
			if !a.Private {
				sid := clean(cmp.Or(text(l.SessionID), id))
				a.copyButton("sessionsCopySessionId", "session:"+sid, func() string { return sid }).Tooltip(sid)
			}
			ui.Button(a.T("activityFilterSessionTitle")).Style(dialogAction).OnClick(func() { a.bySession(id) })
			ui.Button(a.T("navSessions")).Style(dialogAction).OnClick(func() { a.selected.Set(nil); a.OpenSession(id) })
		})
	}
	if r.meta.Step != nil {
		a.field("activityDetailSessionStep", a.T("activityDetailStepNumber", "step", tokens(r.meta.Step)))
	}
	a.field("activityDetailToolCall", a.action(r))
	if state := text(l.CompressionState); state != "" {
		a.field("activityDetailContextStateLabel", a.purpose(state))
	}
	if l.RetryCount > 0 {
		a.field("activityRetryCount", strconv.Itoa(l.RetryCount))
	}
	if l.IsOfficialPassthrough {
		a.field("activityDetailRouteMode", a.T("activityDetailPassthroughMode"))
	} else if text(l.ProviderName) != "" || r.meta.BYOK != nil {
		a.field("activityDetailRouteMode", a.T("activityDetailForwardMode"))
		a.field("activityDetailProvider", a.Mask(clean(text(l.ProviderName))))
	}
	a.routingDetails(r)
	i := &r.identity
	requested := cmp.Or(text(i.RequestedModelID), r.meta.Requested, text(r.ModelID))
	sent, response := cmp.Or(text(i.UpstreamModelID), r.meta.Upstream), cmp.Or(text(i.ResponseModelID), r.meta.Response)
	a.field("modelsRouteRequested", a.Mask(clean(cmp.Or(requested, a.T("modelsRouteNotRecorded")))))
	a.field("modelsRouteSent", a.Mask(clean(sent)))
	a.field("modelsRouteResponse", a.Mask(clean(cmp.Or(response, a.T("modelsRouteNotRecorded")))))
	if i.RequestedServiceTier != "" || i.ResponseServiceTier != "" {
		a.field("activityRequestedTier", a.tier(i.RequestedServiceTier))
		a.field("activityReportedTier", a.tier(i.ResponseServiceTier))
	}
	if r.meta.BYOK != nil {
		a.byok(r.meta.BYOK)
	}
}

func (a *screen) tier(tier string) string {
	switch tier {
	case model.OpenAIFastTier, model.OpenAILegacyFastTier:
		return a.T("activityFastTier")
	case "default":
		return a.T("activityStandardTier")
	case "mixed":
		return a.T("activityMixedTiers")
	}
	return a.T("activityUnconfirmedTier")
}

func (a *screen) routingDetails(r *record) {
	l := r.ActivityLog
	a.field("activityDetailHostAccount", a.email(text(l.HostAccountEmail)))
	a.field("activityDetailRoutedAccount", a.email(text(l.RoutedAccountEmail)))
	if !a.Private {
		a.field("activityDetailRoutedAccountId", clean(text(l.RoutedAccountID)))
	}
	strategy := text(l.RoutingStrategy)
	if strategy == "" && l.IsRelayed {
		strategy = "FAILOVER_RELAY"
	}
	key := map[string]string{"RESET_FIRST": "accountsPoolStrategyResetFirst", "ROUND_ROBIN": "accountsPoolStrategyRoundRobin", "STICKY_SESSION": "accountsPoolStrategySticky", "FAILOVER_RELAY": "accountsPoolStrategyRelay"}[strategy]
	if key != "" {
		a.field("activityDetailStrategy", a.T(key))
	} else if !a.Private {
		a.field("activityDetailStrategy", clean(strategy))
	}
	if strategy != "" || l.IsOfficialPassthrough {
		status := "activityDetailStatusDirect"
		different := text(l.RoutedAccountEmail) != "" && text(l.HostAccountEmail) != "" && text(l.RoutedAccountEmail) != text(l.HostAccountEmail)
		switch {
		case strategy == "ROUND_ROBIN":
			status = "activityDetailStatusRoundRobin"
		case strategy == "STICKY_SESSION":
			status = "activityDetailStatusSticky"
		case different && strategy == "RESET_FIRST":
			status = "activityDetailStatusExpiring"
		case different && strategy == "FAILOVER_RELAY":
			status = "activityDetailStatusRelayed"
		}
		a.field("activityDetailRouteStatus", a.T(status))
	}
	if key := kit.LogReasonKey(r.meta.ReasonCode, r.meta.Decision); key != "" {
		a.field("activityDetailDecisionReason", a.T(key, "target", a.target(l)))
	}
}

var sourceKeys = map[string]string{
	model.ErrorSourceUpstreamAuth: "activityErrorSourceUpstreamAuth", model.ErrorSourceUpstreamTimeout: "activityErrorSourceTimeout",
	model.ErrorSourceUpstreamResponse: "activityErrorSourceUpstreamResponse", model.ErrorSourceUpstreamTransport: "activityErrorSourceUpstreamTransport",
	model.ErrorSourceUpstreamProtocol: "activityErrorSourceUpstreamProtocol", "ACCOUNT_POOL_PREFLIGHT": "activityErrorSourceAccountPoolPreflight",
	model.ErrorSourceStudioAdapter: "activityErrorSourceStudioAdapter", model.ErrorSourceStudioProxy: "activityErrorSourceStudioProxy",
	model.ErrorSourceRequestCancelled: "activityRequestCancelled", model.ErrorSourceDownstreamTransport: "activityErrorSourceDownstreamTransport",
	"TIMEOUT": "activityErrorSourceTimeout", "PROTOCOL": "activityErrorSourceProtocol", "TRANSPORT": "activityErrorSourceTransport",
}

// 请求头也能指定记录 ID，只有 Studio 自产格式允许拼到诊断提示词。
var safeID = regexp.MustCompile(`^(req_(\d{13}_[a-f0-9]{16}|\d{19}_\d{1,20})|(opt|title)_[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)

func (a *screen) errorSection(l *model.ActivityLog) {
	reason := kit.LogFailureKey(l)
	ui.Text(a.T(reason)).Style(s.TextColor(s.Palette.Danger)).Selectable()
	kit.Muted(a.T("activityFailureVerify"))
	if key := sourceKeys[text(l.ErrorSource)]; key != "" {
		a.field("activityDetailErrorSource", a.T(key))
	}
	msg := ""
	if !a.Private && text(l.ErrorMessage) != "" {
		msg = redact(text(l.ErrorMessage))
	}
	kit.Toolbar(func() {
		valid := safeID.MatchString(l.ID)
		hint := a.T("activityFailureCopyHint")
		if !valid {
			hint = a.T("activityFailureUnsafeID")
		}
		ui.Button(a.T("activityFailureAsk")).Style(dialogAction).Disabled(!valid).Tooltip(hint).OnClick(func() {
			if valid {
				a.copy(a.T("activityFailurePrompt", "id", l.ID))
			}
		})
		kit.Muted(hint)
	})
	if msg != "" {
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(192)).Children(func() { codeBlock(pretty(msg)) })
	}
}

var speedKeys = map[string]string{
	"single_chunk": "activitySpeedReasonSingleChunk", "buffered_burst": "activitySpeedReasonBufferedBurst",
	"non_streaming": "activitySpeedReasonNonStreaming", "zero_time_span": "activitySpeedReasonZeroTimeSpan",
	"zero_duration": "activitySpeedReasonZeroDuration", "missing_observation": "activitySpeedReasonMissingObservation",
	"insufficient_tokens": "activitySpeedReasonInsufficientTokens", "unsupported_content": "activitySpeedReasonUnsupportedContent",
}
