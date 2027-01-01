package activity

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	dialogAction = s.Of(kit.DialogOutlineStyle, s.Height(32), s.PaddingX(12))
	detailNote   = s.Of(s.FontSize(10), s.LineHeight(1.625), s.TextColor(s.Palette.TextMuted))
)

func (a *screen) detailDialog(log *model.ActivityLog, panel ui.Element) {
	r := parse(log)
	r.resolveContext(a.profiles.Peek())
	title := a.T("activityDetailTitle")
	kit.StyleDialogPanel(panel, title, 760, .88).Style(kit.DialogInset, s.Height(760))
	closeDialog := func() { a.selected.Set(nil) }
	spec := kit.DialogSpec{Title: title, Icon: "file-text", CloseLabel: a.T("commonClose"), OnClose: closeDialog}
	if !a.Private && safeID.MatchString(log.ID) {
		spec.SubtitleView = func() {
			ui.Text(log.ID).Style(mono, s.TextColor(s.Palette.TextMuted), s.FontSize(13), s.SingleLine(true)).Selectable()
		}
	}
	spec.HeaderExtra = func() {
		color := statusColor(log)
		ui.Row().Style(badge, s.TextColor(color), s.BorderColor(color.Alpha(.28)), s.Background(color.Alpha(.08))).Children(func() {
			if pending(log) {
				pendingDot()
			}
			ui.Text(a.status(log)).Style(s.SingleLine(true)).TooltipTruncated()
		})
		if phase := a.action(r); phase != "" && phase != a.status(log) {
			ui.Text(phase).Style(badge, s.SingleLine(true)).TooltipTruncated()
		}
	}
	kit.DialogHeading(spec)
	ui.DynamicOn(func() bool {
		return !a.Private && a.prefs.Get().debug && text(log.CompressionState) != "prompt_prediction"
	}, func(debug bool) {
		var debugState *debugData
		if debug {
			debugState = a.loadDebug(r)
		}
		a.sections(r, debugState)
		ui.Row().Style(kit.DialogActions).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Gap(8)).Children(func() {
				a.copyButton("activityDetailCopySanitizedDiag", log.ID+":diag", func() string {
					doc, err := diagnostics(r)
					if err != nil {
						a.Error(err)
						return ""
					}
					return string(doc)
				})
				if debug {
					a.debugActions(r, debugState)
				} else {
					a.saveButton().Disabled(func() bool { return a.Busy("activity.export") }).OnClick(func() { a.export(func() ([]byte, error) { return diagnostics(r) }) })
				}
				if !a.Private && text(log.ErrorMessage) != "" {
					a.copyButton("activityDetailCopyError", log.ID+":error", func() string { return redact(text(log.ErrorMessage)) })
				}
				if failed(log) && (kit.LogFailureKey(log) == "activityFailureNetwork" || kit.LogFailureKey(log) == "activityFailureTimeout") {
					label := a.T("activityDetailOpenNetworkSettings")
					ui.ButtonBase().Group().Label(label).Style(dialogAction).OnClick(func() { closeDialog(); a.Navigate("network") }).Children(func() { kit.Icon("router", 14).Style(actionMotion); ui.Text(label) })
				}
			})
			kit.DialogOutlineButton(a.T("commonClose"), "", closeDialog)
		})
	})
}

// 详情连续滚动，原生版已有的分区按钮直接定位到对应卡片，切换时保留报文格式和展开状态。
func (a *screen) sections(r *record, d *debugData) {
	keys := []string{"activityDetailPurposeSection", "activityDetailTimingTitle"}
	trace := timelineFor(r)
	if trace != nil {
		keys = append(keys, "activityTraceTitle")
	}
	keys = append(keys, "activityDetailRouteSection", "activityDetailTokenSection")
	if d != nil {
		keys = append(keys, "activityDetailDebugSection")
	}
	anchors := make(map[string]ui.Element, len(keys))
	anchor := func(key string, body func()) { anchors[key] = a.section(key, body) }
	labels := make([]string, len(keys))
	for i, key := range keys {
		labels[i] = a.T(key)
	}
	selection := ui.NewSignal(-1)
	jump := func(index int) {
		options := ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true}
		if kit.MotionEnabled() {
			options.Animation = &ui.Animation{Duration: 180 * time.Millisecond, Ease: powerOut}
		}
		anchors[keys[index]].ScrollIntoView(options)
	}
	bar := kit.Segmented(selection, labels...).FillEqually()
	bar.Label(a.T("activityDetailTitle")).OnChange(func() { jump(selection.Peek()) })
	for i, label := range labels {
		bar.Choice(i).Tooltip(label).Style(s.MinHeight(22), s.Padding(0, 4)).OnClick(func() { selection.Set(i); jump(i) })
	}
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(16), s.PaddingBottom(8)).Children(func() {
		if failed(r.ActivityLog) {
			a.section("activityDetailErrorSection", func() { a.errorSection(r.ActivityLog) })
		}
		anchor("activityDetailPurposeSection", func() { a.purposeDetails(r) })
		if len(r.meta.ToolCalls) > 0 || text(r.ToolCallName) != "" {
			a.section("activityToolProgressTitle", func() { a.tools(r) })
		}
		anchor("activityDetailTimingTitle", func() { a.timing(r) })
		if trace != nil {
			anchor("activityTraceTitle", func() { a.traceView(r, trace) })
		}
		anchor("activityDetailRouteSection", func() { a.route(r) })
		anchor("activityDetailTokenSection", func() { a.usage(r) })
		if cost := r.cost(); cost != "" {
			a.section("activityCostLabel", func() { a.costDetails(r, cost) })
		}
		if d != nil {
			anchor("activityDetailDebugSection", func() { a.payloadView(d) })
		}
	})
}

func (a *screen) section(key string, children func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.Radius(12), s.Padding(14), s.Gap(8), s.BorderColor(s.Palette.Border.Alpha(.60)),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) })).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.FontSize(12), s.FontWeight(s.Bold), s.When(key == "activityDetailErrorSection", s.TextColor(negative))).Children(func() {
			if key == "activityDetailErrorSection" {
				kit.Icon("triangle-alert", 14)
			}
			ui.Text(a.T(key))
		})
		separator()
		ui.Column().Style(s.Gap(8), s.PaddingTop(2)).Children(children)
	})
}

func (a *screen) copyButton(labelKey, id string, content func() string) ui.Element {
	label := a.T(labelKey)
	copied := func() bool { return a.copied.Get() == id }
	return ui.ButtonBase().Label(label).Group().Style(dialogAction).OnClick(func() {
		if val := content(); val != "" {
			a.feedbackCopy(id, val)
		}
	}).Children(func() {
		ui.Show(copied, func() { kit.Icon("check", 14).Style(actionMotion); ui.Text(a.T("commonCopied")) }, func() {
			switch labelKey {
			case "activityDetailCopySanitizedDiag":
				kit.Icon("shield-check", 14).Style(actionMotion)
			case "activityDetailCopyCurl":
				kit.Icon("terminal", 14).Style(actionMotion)
			case "activityDetailCopyError":
				kit.Icon("triangle-alert", 14).Style(actionMotion)
			default:
				kit.Icon("copy", 14).Style(actionMotion)
			}
			ui.Text(label).Style(s.SingleLine(true)).TooltipTruncated()
		})
	})
}

func (a *screen) saveButton() ui.Element {
	label := a.T("accountsExportSaveAction") + " JSON"
	return ui.ButtonBase().Group().Label(label).Tooltip(label).Style(dialogAction).Children(func() { kit.Icon("braces", 14).Style(actionMotion); ui.Text("JSON") })
}

func (a *screen) tile(key, val string, tone s.Color) {
	ui.Column().Style(s.MinWidth(0), s.Padding(6, 8), s.Gap(2), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.5)), s.Background(surfaceVariant(0)), s.Radius(8)).Children(func() {
		ui.Text(a.T(key)).Style(detailNote)
		ui.Text(val).Style(mono, s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(tone)).Selectable()
	})
}

func (a *screen) detailDuration(ms int64) string {
	if ms <= 0 {
		return missing
	}
	return kit.FormatDurationWithCompact(a.Lang, ms)
}

func (a *screen) detailTokenInt(n *int) string {
	if n == nil || *n < 0 {
		return missing
	}
	return kit.FormatTokenWithCompact(a.Lang, int64(*n))
}

func (a *screen) detailTotal(r *record) string {
	if r.TotalTokens != nil && *r.TotalTokens >= 0 {
		return kit.FormatTokenWithCompact(a.Lang, int64(*r.TotalTokens))
	}
	n := tokenSum(r.InputTokens, r.OutputTokens, r.ReasoningTokens, r.CacheReadTokens, r.CacheWriteTokens, r.UnattributedTokens)
	if n < 0 {
		return missing
	}
	return kit.FormatTokenWithCompact(a.Lang, n)
}

func (a *screen) timing(r *record) {
	first, gen := value(r.FirstTokenMs), value(r.GenerationDurationMs)
	v, approx := r.speed()
	total, speed, throughput := a.detailDuration(r.DurationMs), rate(v, approx), rate(r.throughput(), false)
	if pending(r.ActivityLog) {
		total = a.T("activityProcessing")
		speed, throughput = total, total
	}
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
		a.tile("activityDetailDuration", total, info)
		a.tile("activityDetailFirstToken", a.detailDuration(first), s.Palette.Accent)
		a.tile("activityDetailGenerationDuration", a.detailDuration(gen), s.Palette.Text)
		a.tile("activityDetailTps", speed, s.Palette.Accent)
		a.tile("activityDetailThroughput", throughput, s.Palette.Text)
	})
	if v > 0 {
		key := "activitySpeedExactNoteNoWindow"
		if approx {
			key = "activitySpeedEstimatedNoteNoWindow"
		}
		ui.Text(a.T(key)).Style(detailNote)
	} else if reason := speedKeys[text(r.SpeedUnmeasurableReason)]; reason != "" {
		ui.Text(a.T("activityStreamRateUnavailable", "reason", a.T(reason))).Style(detailNote)
	}
	if r.throughput() > 0 {
		ui.Text(a.T("activityEffectiveRateNote")).Style(detailNote)
	}
	if value(r.FirstTextMs) > 0 {
		a.field("activityFirstTextLabel", a.detailDuration(*r.FirstTextMs))
	}
	ui.Text(a.T("activityFirstTextExplanation")).Style(detailNote)
	if pending(r.ActivityLog) && r.first() == 0 {
		kit.Muted(a.T("activityWaitingFirstToken"))
	}
	if first > 0 && first < r.DurationMs {
		if gen <= 0 || gen > r.DurationMs-first {
			gen = r.DurationMs - first
		}
		parts := []struct {
			key   string
			ms    int64
			color s.Color
		}{{"activityTimingWait", first, s.Palette.Warning}, {"activityTimingDelivery", gen, s.Palette.Accent}, {"activityTimingFinish", r.DurationMs - first - gen, s.Palette.TextMuted}}
		ui.Row().Style(s.Height(10), s.Width(s.Fill), s.Radius(5), s.Overflow(s.Clip)).Children(func() {
			for _, p := range parts {
				if p.ms > 0 {
					ui.Box().Style(s.Height(10), s.Grow(float32(p.ms)), s.MinWidth(s.Percent(2)), s.Background(p.color)).Tooltip(a.T(p.key) + "  " + kit.FormatDurationWithCompact(a.Lang, p.ms))
				}
			}
		})
		kit.Toolbar(func() {
			for _, p := range parts {
				if p.ms > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Tooltip(kit.FormatDurationWithCompact(a.Lang, p.ms)).Children(func() {
						ui.Box().Style(s.Height(8), s.Width(8), s.Radius(2), s.Background(p.color))
						ui.Text(a.T(p.key) + " · " + kit.FormatCompactDuration(a.Lang, p.ms)).Style(detailNote)
					})
				}
			}
		})
		ui.Text(a.T("activityTimingExplanation")).Style(detailNote)
	}
	if r.StallCount > 0 || value(r.MaxChunkGapMs) > 0 {
		ui.Column().Style(warningBadge, s.Padding(10), s.Radius(8), s.BorderWidth(1), s.Gap(3)).Children(func() {
			ui.Text(a.T("activityDetailStallDetected", "count", strconv.Itoa(r.StallCount))).Style(s.FontWeight(s.Semibold))
			ui.Text(a.T("activityDetailStallDetail", "duration", a.detailDuration(value(r.StallDurationMs)), "gap", a.detailDuration(value(r.MaxChunkGapMs)))).Style(s.FontSize(11))
		})
	}
}

func (a *screen) usage(r *record) {
	n, limit := r.context()
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		if n >= 0 {
			a.tile("activityDetailContextTokens", kit.FormatTokenWithCompact(a.Lang, n), s.Palette.Accent)
		}
		a.tile("activityTokenInputUncached", a.detailTokenInt(r.InputTokens), s.Palette.Text)
		a.tile("activityDetailCompletionTokens", a.detailTokenInt(r.OutputTokens), s.Palette.Text)
		a.tile("activityDetailTotalTokens", a.detailTotal(r), s.Palette.Text)
	})
	if n >= 0 {
		separator()
		a.contextBreakdown(r, n, limit)
	}
	cache := a.detailTokenInt(r.CacheReadTokens)
	if cache == missing && r.InputTokens != nil {
		cache = a.T("activityCacheUnreported")
	}
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		a.tile("activityDetailReasoningTokens", a.detailTokenInt(r.ReasoningTokens), s.Palette.Text)
		a.tile("activityDetailCacheReadTokens", cache, s.Palette.Text)
		if r.CacheWriteTokens != nil {
			a.tile("activityCacheWriteLabel", a.detailTokenInt(r.CacheWriteTokens), s.Palette.Text)
		}
		if r.UnattributedTokens != nil {
			a.tile("activityDetailUnattributedTokens", a.detailTokenInt(r.UnattributedTokens), s.Palette.Text)
		}
		a.tile("activityDetailCacheHitRate", r.cacheHit(), s.Palette.Accent)
	})
}

func (a *screen) contextBreakdown(r *record, n, limit int64) {
	fmtTok := func(v int64) string { return kit.FormatTokenWithCompact(a.Lang, v) }
	ui.Text(a.T("modelsContextUsage")).Style(s.FontWeight(s.Bold))
	if limit > 0 {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(fmt.Sprintf("%.1f%%", float64(n)/float64(limit)*100)).Style(mono, s.FontWeight(s.Bold), s.FontSize(28))
			kit.Muted(a.T("modelsContextUsed", "used", fmtTok(n), "limit", fmtTok(limit)))
		})
		ui.Row().Style(s.Height(8), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.Border.Alpha(.4))).Children(func() {
			ui.Box().Style(s.Height(8), s.Width(s.Percent(min(100, float32(n)/float32(limit)*100))), s.Background(s.Palette.Accent))
		})
		if n <= limit {
			ui.Text(a.T("modelsContextRemaining", "amount", fmtTok(limit-n))).Style(s.TextColor(success))
		} else {
			ui.Text(a.T("modelsContextOver", "amount", fmtTok(n-limit))).Style(s.TextColor(negative))
		}
	} else {
		a.field("activityDetailContextTokens", fmtTok(n))
		kit.Muted(a.T("modelsContextLimitUnknown"))
	}
	if b := r.meta.Breakdown; b != nil {
		if b.PhysicalContextLimit > 0 {
			a.field("modelsContextPhysicalLimit", fmtTok(b.PhysicalContextLimit))
		}
		a.field("modelsContextSystemPrompt", fmtTok(b.SystemPromptTokens))
		a.field("modelsContextTools", fmtTok(b.ToolsTokens))
		a.field("modelsContextMessages", fmtTok(b.MessagesTokens))
		a.field("modelsContextMcp", fmtTok(b.McpTokens))
		a.field("modelsContextSkills", fmtTok(b.SkillsTokens))
	} else {
		kit.Muted(a.T("modelsContextNoBreakdown"))
	}
}

func (a *screen) costDetails(r *record, cost string) {
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		a.tile("activityCostLabel", cost, warning)
		if r.meta.Savings > 0 {
			a.tile("activityDetailSavings", fmt.Sprintf("≈$%.4f", r.meta.Savings), success)
		}
		if p := r.cachePercent(); p != nil {
			a.tile("activityDetailCacheHitRate", fmt.Sprintf("%.1f%%", *p), s.Palette.Text)
		}
	})
	ui.Text(a.T("activityCostEstimate")).Style(detailNote)
	if r.meta.CostLowerBound {
		ui.Text(a.T("activityCostLowerBound")).Style(detailNote)
	}
}
