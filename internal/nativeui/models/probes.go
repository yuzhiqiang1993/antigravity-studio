package models

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	ping = iota
	tools
	fast
)

type probe struct {
	result  model.ModelTestResult
	pending bool
}

type probeSet struct {
	provider            model.Provider
	bindings            []model.ProviderModelBinding
	rows                map[string][3]*ui.Signal[*probe]
	batch               *ui.Signal[bool]
	retryTotal, retried int
}

func newProbeSet(p model.Provider, bindings []model.ProviderModelBinding) *probeSet {
	set := &probeSet{provider: p, bindings: bindings, rows: make(map[string][3]*ui.Signal[*probe]), batch: ui.NewSignal(false)}
	for _, b := range bindings {
		set.rows[b.BindingID] = [3]*ui.Signal[*probe]{ui.NewSignal[*probe](nil), ui.NewSignal[*probe](nil), ui.NewSignal[*probe](nil)}
	}
	return set
}

// 修改名称、开关、用量上限时沿用已完成的测试。凭据、代理或模型地址变化后丢弃旧结果。
func (set *probeSet) reconcile(p model.Provider, bindings []model.ProviderModelBinding) *probeSet {
	if reflect.DeepEqual(p, set.provider) && reflect.DeepEqual(bindings, set.bindings) {
		return set
	}
	before := set.provider
	before.Name, before.Enabled, before.ModelsEndpoint = p.Name, p.Enabled, p.ModelsEndpoint
	if !reflect.DeepEqual(before, p) {
		return nil
	}
	next := newProbeSet(p, bindings)
	old := make(map[string]model.ProviderModelBinding, len(set.bindings))
	for _, b := range set.bindings {
		old[b.BindingID] = b
	}
	for _, b := range bindings {
		previous, found := old[b.BindingID]
		if !found || model.StripContextWindowSuffix(previous.ProviderModelID) != model.StripContextWindowSuffix(b.ProviderModelID) {
			continue
		}
		for kind, state := range set.rows[b.BindingID] {
			if kind == fast && (!b.ShowFast || !previous.ShowFast) {
				continue
			}
			if r := state.Peek(); r != nil && !r.pending {
				next.rows[b.BindingID][kind].Set(r)
			}
		}
	}
	return next
}

func duration(ms int64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.2f s", float64(ms)/1000)
	}
	return strconv.FormatInt(ms, 10) + " ms"
}

func (v *screen) tier(r model.ModelTestResult) string {
	switch r.ServiceTierStatus {
	case "confirmed":
		return v.T("modelsFastTestConfirmed")
	case "default":
		return v.T("modelsFastTestDefaultEcho")
	case "other":
		return v.T("modelsFastTestOtherTier", "tier", r.ResponseServiceTier)
	default:
		return v.T("modelsFastTestUnreported")
	}
}

func sanitizeResult(provider model.Provider, r *model.ModelTestResult, err error, start time.Time) model.ModelTestResult {
	var result model.ModelTestResult
	if r != nil {
		result = *r
	}
	if err != nil {
		result.Error = err.Error()
		result.Status = "error"
	}
	if result.LatencyMs <= 0 && !start.IsZero() {
		result.LatencyMs = time.Since(start).Milliseconds()
	}
	result.Error = redact(result.Error, provider)
	result.Message = redact(result.Message, provider)
	result.ResponseServiceTier = redact(result.ResponseServiceTier, provider)
	return result
}

func (v *screen) failure(result model.ModelTestResult, kind int, name string, retry func()) {
	text := cmp.Or(result.Error, result.Message, v.T([]string{"modelsTestNoResult", "modelsToolTestNoResult", "modelsFastTestNoResult"}[kind]))
	code := result.StatusCode
	summary := v.T("modelsTestDiagnosisUpstream")
	switch code {
	case 401:
		summary = v.T("modelsTestDiagnosis401")
	case 403:
		summary = v.T("modelsTestDiagnosis403")
	case 404:
		summary = v.T("modelsTestDiagnosis404")
	case 429:
		summary = v.T("modelsTestDiagnosis429")
	case 0:
		summary = v.T("modelsTestDiagnosisNetwork")
	default:
		if code >= 200 && code < 300 {
			summary = ""
		}
	}
	hint := v.T("modelsTestUnknownError")
	if code >= 100 && code <= 599 {
		hint = "HTTP " + strconv.Itoa(code)
	}
	prompt := v.T("assistantModelCheck", "model", v.modelHint(name), "code", hint)
	status := duration(result.LatencyMs)
	if code > 0 {
		status = "HTTP " + strconv.Itoa(code) + " · " + status
	}
	if v.Private {
		text = ""
	}
	v.details.Set(&details{title: v.T([]string{"modelsTestFailureDetails", "modelsToolTestFailureDetails", "modelsFastTestFailureDetails"}[kind]),
		summary: summary, prompt: prompt, body: v.Mask(text), subtitle: v.Mask(name), httpCode: code, latency: result.LatencyMs, copyBody: v.Mask(name + "\n" + status + "\n\n" + text), retry: retry})
}

var chip = s.Of(s.Height(24), s.Gap(3), s.Padding(0, 6), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.68)), s.TextColor(s.Palette.TextMuted), s.FontSize(11), s.FontWeight(s.Semibold), s.Pressed(s.Scale(.97)), feedback)

func canTestTools(c model.ModelCapabilities) bool {
	if len(c.OutputModalities) > 0 {
		return c.Tools && slices.Contains(c.OutputModalities, "text")
	}
	return c.Tools && (!slices.Contains(c.Roles, model.ModelRoleImageGeneration) || slices.Contains(c.Roles, model.ModelRoleAgent) || slices.Contains(c.Roles, "chat"))
}

func (v *screen) toggleFast(p model.Provider, b model.ProviderModelBinding) {
	next := b
	next.ShowFast = !b.ShowFast
	key := "modelsFastToggleOff"
	if next.ShowFast {
		key = "modelsFastToggleOn"
	}
	v.saveBinding(p, b, next, func() { v.Toast(v.T(key, "name", b.EffectiveDisplayName())) })
}

func (v *screen) probeButtons(set *probeSet, b model.ProviderModelBinding) {
	if b.ShowFast || b.CanOfferFast(set.provider.Protocol) {
		ui.ButtonBase().Group().Style(chip, s.Gap(4), s.When(b.ShowFast, activeBadge, s.Padding(0, 6), s.Radius(7)),
			s.When(!b.Enabled, s.Opacity(.7)), s.Hover(s.Opacity(1), s.BorderColor(s.Palette.Accent.Alpha(.3)))).
			Label(v.T("modelsShowFast")).Tooltip(v.T("modelsFastHint")).Checked(b.ShowFast).Disabled(v.saving).OnClick(func() { v.toggleFast(set.provider, b) }).Children(func() {
			kit.Icon("zap", 11)
			ui.Text("Fast")
			switchTrack(b.BindingID, b.ShowFast, true)
		})
	} else {
		ui.Row().Style(line, s.Gap(4), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted)).Children(func() {
			if b.Enabled {
				kit.Icon("layers", 12)
				ui.Text(v.T("modelsStandardTierLabel")).Style(s.SingleLine(true)).TooltipTruncated()
			} else {
				dot(s.Palette.BorderStrong, 7)
				ui.Text(v.T("modelsOfficialStatusDisabled")).Style(s.SingleLine(true)).TooltipTruncated()
			}
		})
	}
	ui.Row().Style(line, s.Gap(3), s.MaxWidth(s.Fill), s.When(!b.Enabled, s.Opacity(.65), s.Hover(s.Opacity(1))), feedback).Children(func() {
		v.probeButton(set, b, ping)
		if canTestTools(b.Capabilities) {
			v.probeButton(set, b, tools)
		}
		if b.ShowFast && b.CanOfferFast(set.provider.Protocol) {
			ui.Row().Style(s.Enter(s.Opacity(.35)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}})).Children(func() { v.probeButton(set, b, fast) })
		}
	})
}

func (v *screen) probeButton(set *probeSet, b model.ProviderModelBinding, kind int) {
	state := set.rows[b.BindingID][kind]
	label := v.T([]string{"modelsPingProbeShort", "modelsToolProbeShort", "modelsFastProbeShort"}[kind])
	tip := v.T([]string{"modelsTestConnection", "modelsTestTools", "modelsTestFastTooltip"}[kind])
	run := func() { v.testBinding(set, b, kind, nil) }
	ui.Dynamic(func() {
		r := state.Get()
		if kind == ping && set.batch.Get() || r != nil && r.pending {
			ui.Row().Style(line, chip, tone(s.Palette.Warning)).Tooltip(tip).Children(func() { spinner(11); ui.Text(v.T("modelsProbeTestingShort")).Style(s.SingleLine(true)) })
			return
		}
		if r != nil && r.result.Status != "success" {
			v.probeFailure(r.result, kind, b.EffectiveDisplayName(), label, run)
			return
		}
		icon := []string{"activity", "wrench", "zap"}[kind]
		caption, tooltip := label, tip
		btn := ui.ButtonBase().Group().OnClick(run).Style(chip, s.NoShrink(false), s.MinWidth(26),
			s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent.Alpha(.3))))
		if r != nil {
			elapsed := duration(r.result.LatencyMs)
			caption = elapsed
			btn.Style(tone(s.Palette.Success))
			tooltip = v.T([]string{"modelsTestClickToRetest", "modelsToolTestClickToRetest", "modelsFastTestClickToRetest"}[kind], "latency", elapsed, "summary", v.tier(r.result))
			if kind == ping {
				icon = "circle-check"
			}
			if kind == fast && r.result.ServiceTierStatus != "confirmed" {
				icon = "triangle-alert"
				btn.Style(tone(s.Palette.Warning))
				caption = v.T("modelsFastTestUnreported")
				if r.result.ServiceTierStatus == "default" {
					caption = "default"
				} else if r.result.ServiceTierStatus == "other" {
					caption = cmp.Or(r.result.ResponseServiceTier, "other")
				}
			}
		}
		btn.Label(tip + " · " + v.Mask(b.EffectiveDisplayName())).Tooltip(tooltip).Children(func() {
			ui.Box().Style(center, s.Width(12), s.Height(12)).Children(func() {
				normal := kit.Icon(icon, 12)
				if r != nil {
					normal.Style(s.GroupHover(s.Opacity(0)), s.GroupFocusWithin(s.Opacity(0)))
					kit.Icon("rotate-cw", 12).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
				}
			})
			ui.Text(caption).Style(s.When(r != nil, s.Font("monospace")), s.MaxWidth(72), s.SingleLine(true))
		})
	})
}

func (v *screen) probeFailure(result model.ModelTestResult, kind int, name, label string, run func()) {
	hint := v.T([]string{"modelsTestFailureDetails", "modelsToolTestFailureDetails", "modelsFastTestFailureDetails"}[kind])
	retry := v.T([]string{"modelsRetest", "modelsRetryToolTestTooltip", "modelsRetryFastTestTooltip"}[kind])
	code := v.T("providerTestFailed")
	if status := result.StatusCode; status > 0 && (status < 200 || status >= 300) {
		code = strconv.Itoa(status)
	} else if kind == tools && status > 0 {
		code = v.T("modelsToolNotTriggeredShort")
	}
	ui.Row().Style(line, chip, tone(s.Palette.Danger), s.Padding(0), s.Gap(0)).Children(func() {
		ui.ButtonBase().Label(label+" !").Tooltip(hint).Style(s.Height(22), s.NoShrink(false), s.Padding(0, 6),
			s.Gap(4)).OnClick(func() { v.failure(result, kind, name, run) }).Children(func() {
			kit.Icon("circle-alert", 12)
			ui.Text(code).Style(s.Font("monospace"), s.SingleLine(true)).TooltipTruncated()
		})
		ui.Box().Style(s.Height(12), s.Width(1), s.Background(s.Palette.Danger.Alpha(.22)))
		ui.ButtonBase().Label(retry).Tooltip(retry).Style(s.Width(20), s.Height(22), s.Hover(s.Background(s.Palette.Danger.Alpha(.08))),
			feedback).OnClick(run).Children(func() { kit.Icon("rotate-cw", 11) })
	})
}

func (v *screen) testBinding(set *probeSet, b model.ProviderModelBinding, kind int, after func()) {
	if v.probes[set.provider.ID] != set || kind == ping && set.batch.Peek() {
		return
	}
	state := set.rows[b.BindingID][kind]
	if r := state.Peek(); r != nil && r.pending {
		return
	}
	state.Set(&probe{pending: true})
	req := model.TestModelRequest{BindingID: b.BindingID, ModelID: b.ProviderModelID, CheckTools: kind == tools, ToolProbeStream: kind == tools, CheckFast: kind == fast}
	svc, provider := v.Svc, set.provider
	var result model.ModelTestResult
	v.Load("models.probe."+strconv.Itoa(kind)+"."+b.BindingID, func() error {
		start := time.Now()
		r, err := svc.TestModelConnection(req)
		result = sanitizeResult(provider, r, err, start)
		return nil
	}, func(error) {
		if v.probes[provider.ID] != set {
			return
		}
		state.Set(&probe{result: result})
		if after != nil {
			after()
			return
		}
		name := b.EffectiveDisplayName()
		if result.Status != "success" {
			if v.tab.Peek() == provider.ID && v.details.Peek() == nil && v.editor.Peek() == nil && v.policy.Peek() == nil && v.modelForm.Peek() == nil {
				v.failure(result, kind, name, func() { v.testBinding(set, b, kind, nil) })
			}
			return
		}
		status := v.T("modelsConnectionPassed", "model", name, "latency", duration(result.LatencyMs))
		if kind == tools {
			status = name + " · " + v.T("modelsToolTestPassed") + " · " + duration(result.LatencyMs)
		}
		if kind == fast {
			status = name + " · " + v.tier(result) + " · " + duration(result.LatencyMs)
		}
		v.Toast(status)
	})
}

type summary struct {
	passed, pending int
	failed          []model.ProviderModelBinding
	min, max, total int64
}

func (set *probeSet) summary() summary {
	var s summary
	for _, b := range set.bindings {
		row := set.rows[b.BindingID]
		for _, kind := range []int{tools, fast} {
			if status := row[kind].Get(); status != nil && status.pending {
				s.pending++
			}
		}
		r := row[ping].Get()
		switch {
		case r == nil:
			continue
		case r.pending:
			s.pending++
		case r.result.Status != "success":
			s.failed = append(s.failed, b)
		default:
			ms := r.result.LatencyMs
			if s.passed == 0 || ms < s.min {
				s.min = ms
			}
			s.max = max(s.max, ms)
			s.total += ms
			s.passed++
		}
	}
	return s
}

func (v *screen) batchToolbar(set *probeSet) {
	ui.Dynamic(func() {
		r := set.summary()
		total := len(set.bindings)
		passed, count := strconv.Itoa(r.passed), strconv.Itoa(total)
		all := func() { v.batch(set) }
		if set.batch.Get() || r.pending > 0 {
			label := v.T("modelsTesting")
			if set.retryTotal > 0 {
				label = v.T("modelsRetryTestingProgress", "done", strconv.Itoa(set.retried), "total", strconv.Itoa(set.retryTotal))
			}
			action("loader-circle", label, all).Style(tonal).Disabled(true)
			return
		}
		tip := v.T("modelsBatchTestTooltip", "count", count)
		if r.passed == 0 && len(r.failed) == 0 {
			action("activity", v.T("modelsBatchTest"), all).Style(tonal).Disabled(total == 0).Tooltip(tip)
			return
		}
		latency := ""
		if r.passed == 1 {
			latency = v.T("modelsTestLatencySingleTooltip", "latency", duration(r.min))
		} else if r.passed > 1 {
			latency = v.T("modelsTestLatencyAvgRangeTooltip", "avg", duration(r.total/int64(r.passed)), "min", duration(r.min), "max", duration(r.max))
		}
		if len(r.failed) > 0 {
			names := make([]string, 0, len(r.failed))
			for _, b := range r.failed {
				names = append(names, v.Mask(b.EffectiveDisplayName()))
			}
			failedTip := v.T("modelsFailedSummaryTooltip", "models", strings.Join(names, v.T("modelsListSeparator")))
			if latency != "" {
				failedTip += "\n" + latency
			}
			label := v.T("modelsSummaryWithFailed", "passed", passed, "total", count, "failed", strconv.Itoa(len(r.failed)))
			ui.Row().Style(line, tone(s.Palette.Danger), s.Gap(0), s.BorderWidth(1), s.Radius(8), s.Height(32)).Children(func() {
				ui.MenuButton(label, func(m *ui.Menu) {
					for _, b := range r.failed {
						m.Item(v.Mask(b.EffectiveDisplayName())).OnClick(func() {
							if row := set.rows[b.BindingID][ping].Peek(); row != nil && !row.pending && row.result.Status != "success" {
								v.failure(row.result, ping, b.EffectiveDisplayName(), func() { v.testBinding(set, b, ping, nil) })
							}
						})
					}
				}).Style(s.TextColor(s.Palette.Danger), s.Background(s.Transparent), s.BorderWidth(0), s.FontSize(12)).Tooltip(failedTip)
				action("rotate-cw", v.T("modelsRetryFailedShort"), func() { v.retry(set, r.failed) }).Style(s.Height(30)).Tooltip(v.T("modelsRetryFailedTooltip", "count", strconv.Itoa(len(r.failed))))
			})
			action("activity", v.T("modelsRetestAllShort"), all).Style(outline).Tooltip(v.T("modelsRetestAll"))
			return
		}
		key, icon, caption := "modelsPartialTestedShort", "activity", v.T("modelsBatchTest")
		if r.passed == total {
			key, icon, caption, tip = "modelsPassedShort", "rotate-cw", v.T("modelsRetest"), v.T("modelsRetestAll")
		} else {
			latency = v.T("modelsPartialTestedTooltip", "passed", passed, "untested", strconv.Itoa(total-r.passed)) + "\n" + latency
		}
		ui.Row().Style(line, tone(s.Palette.Success), s.BorderWidth(1), s.Radius(8), s.Padding(0, 0, 0, 10),
			s.Gap(6), s.Height(32), s.FontWeight(s.Semibold), s.FontSize(12)).Children(func() {
			kit.Icon("circle-check", 14)
			ui.Text(v.T(key, "passed", passed, "total", count)).Style(s.SingleLine(true)).Tooltip(latency)
			ui.Box().Style(s.Height(16), s.Width(1), s.Background(s.Palette.Success.Alpha(.25)))
			action(icon, caption, all).Style(s.Height(30), s.Padding(0, 8)).Tooltip(tip)
		})
	})
}

func (v *screen) batch(set *probeSet) {
	if len(set.bindings) == 0 || v.probes[set.provider.ID] != set || set.batch.Peek() || set.summary().pending != 0 {
		return
	}
	provider, svc := set.provider, v.Svc
	set.batch.Set(true)
	results := make(map[string]model.ModelTestResult)
	v.Load("models.batch."+provider.ID, func() error {
		rows, err := svc.TestProviderModels(provider.ID)
		for _, r := range rows {
			results[r.BindingID] = sanitizeResult(provider, &r, nil, time.Time{})
		}
		return safeError(err, provider)
	}, func(err error) {
		if v.probes[provider.ID] != set {
			return
		}
		set.batch.Set(false)
		if err != nil {
			v.Error(err)
			return
		}
		for id, row := range set.rows {
			row[ping].Set(&probe{result: results[id]})
		}
		passed := set.summary().passed
		v.Toast(v.T("modelsBatchSummary", "passed", strconv.Itoa(passed), "failed", strconv.Itoa(len(set.bindings)-passed)))
	})
}

func (v *screen) retry(set *probeSet, failed []model.ProviderModelBinding) {
	remaining, recovered := len(failed), 0
	set.retryTotal, set.retried = len(failed), 0
	for _, b := range failed {
		v.testBinding(set, b, ping, func() {
			if set.rows[b.BindingID][ping].Peek().result.Status == "success" {
				recovered++
			}
			remaining--
			set.retried++
			if remaining == 0 {
				set.retryTotal, set.retried = 0, 0
				v.Toast(v.T("modelsRetrySummary", "passed", strconv.Itoa(recovered), "failed", strconv.Itoa(len(failed)-recovered)))
			}
		})
	}
}
