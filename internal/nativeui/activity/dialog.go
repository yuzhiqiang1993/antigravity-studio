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
	dialogAction  = s.Of(control, s.Height(32), s.Radius(8), s.PaddingX(12), s.Background(s.Transparent), s.TextColor(s.Palette.Text), s.Pressed(s.Scale(.98)))
	dialogPrimary = s.Of(s.Height(32), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold), s.PaddingX(12), s.Pressed(s.Scale(.98)), feedback)
	detailNote    = s.Of(s.FontSize(10), s.LineHeight(1.625), s.TextColor(s.Palette.TextMuted))
)

func dialogLayout(panel ui.Element, width, height float32) {
	size := ui.Current().Size()
	panel.Style(s.Width(func() s.Length { return s.Px(min(width, size.Get().Width*.92)) }), s.Height(func() s.Length { return s.Px(min(height, size.Get().Height*.88)) }),
		s.Gap(16), s.FontSize(12), s.Padding(24), s.Radius(24), s.Background(func() s.Color { return kit.Colors().High }), s.BorderColor(s.Palette.Border),
		s.When(motionEnabled, s.Enter(s.Scale(.96), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}})))
}

func (a *screen) detailDialog(log *model.ActivityLog, panel ui.Element) {
	r := parse(log)
	r.resolveContext(a.profiles.Peek())
	title := a.T("activityDetailTitle")
	dialogLayout(panel.Label(title), 760, 760)
	closeDialog := func() { a.selected.Set(nil) }
	ui.Row().Style(line, s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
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
			})
			if !a.Private && safeID.MatchString(log.ID) {
				ui.Text(log.ID).Style(mono, detailNote, s.SingleLine(true)).Selectable()
			}
		})
		kit.IconButton("x", a.T("commonClose"), closeDialog)
	})
	ui.DynamicOn(func() bool {
		return !a.Private && a.prefs.Get().debug && text(log.CompressionState) != "prompt_prediction"
	}, func(debug bool) {
		var debugState *debugData
		if debug {
			debugState = a.loadDebug(r)
		}
		a.sections(r, debugState)
		ui.Row().Style(line, s.NoShrink(true), s.FontSize(12)).Children(func() {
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
				if failed(log) && (failureKey(log) == "activityFailureNetwork" || failureKey(log) == "activityFailureTimeout") {
					label := a.T("activityDetailOpenNetworkSettings")
					ui.ButtonBase().Group().Label(label).Style(dialogAction).OnClick(func() { closeDialog(); a.Navigate("network") }).Children(func() { kit.Icon("router", 14).Style(actionMotion); ui.Text(label) })
				}
			})
			ui.PrimaryButton(a.T("commonClose")).Style(dialogPrimary).OnClick(closeDialog)
		})
	})
}

// 详情连续滚动，原生版已有的分区按钮直接定位到对应卡片，切换时保留报文格式和展开状态。
func (a *screen) sections(r *record, d *debugData) {
	keys := []string{"activityDetailPurposeSection", "activityDetailTimingTitle", "activityDetailRouteSection", "activityDetailTokenSection"}
	if d != nil {
		keys = append(keys, "activityDetailDebugSection")
	}
	anchors := make([]ui.Element, len(keys))
	labels := make([]string, len(keys))
	for i, key := range keys {
		labels[i] = a.T(key)
	}
	selection := ui.NewSignal(-1)
	jump := func(index int) {
		options := ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true}
		if motionEnabled() {
			options.Animation = &ui.Animation{Duration: 180 * time.Millisecond, Ease: powerOut}
		}
		anchors[index].ScrollIntoView(options)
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
		anchors[0] = a.section(keys[0], func() { a.purposeDetails(r) })
		if len(r.meta.ToolCalls) > 0 || text(r.ToolCallName) != "" {
			a.section("activityToolProgressTitle", func() { a.tools(r) })
		}
		anchors[1] = a.section(keys[1], func() { a.timing(r) })
		anchors[2] = a.section(keys[2], func() { a.route(r) })
		anchors[3] = a.section(keys[3], func() { a.usage(r) })
		if cost := r.cost(); cost != "" {
			a.section("activityCostLabel", func() { a.costDetails(r, cost) })
		}
		if d != nil {
			anchors[4] = a.section(keys[4], func() { a.payloadView(d) })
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
		ui.Text(val).Style(mono, s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(tone), s.BreakAll(true)).Selectable()
	})
}

func (a *screen) timing(r *record) {
	first, gen := value(r.FirstTokenMs), value(r.GenerationDurationMs)
	v, approx := r.speed()
	total, speed, throughput := duration(float64(r.DurationMs)), rate(v, approx), rate(r.throughput(), false)
	if pending(r.ActivityLog) {
		total = a.T("activityProcessing")
		speed, throughput = total, total
	}
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
		a.tile("activityDetailDuration", total, info)
		a.tile("activityDetailFirstToken", duration(float64(first)), s.Palette.Accent)
		a.tile("activityDetailGenerationDuration", duration(float64(gen)), s.Palette.Text)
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
		a.field("activityFirstTextLabel", duration(float64(*r.FirstTextMs)))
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
					ui.Box().Style(s.Height(10), s.Grow(float32(p.ms)), s.MinWidth(s.Percent(2)), s.Background(p.color)).Tooltip(a.T(p.key) + "  " + duration(float64(p.ms)))
				}
			}
		})
		kit.Toolbar(func() {
			for _, p := range parts {
				if p.ms > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Box().Style(s.Height(8), s.Width(8), s.Radius(2), s.Background(p.color))
						ui.Text(a.T(p.key) + " · " + strconv.FormatInt(p.ms, 10) + "ms").Style(detailNote)
					})
				}
			}
		})
		ui.Text(a.T("activityTimingExplanation")).Style(detailNote)
	}
	if r.StallCount > 0 || value(r.MaxChunkGapMs) > 0 {
		ui.Column().Style(warningBadge, s.Padding(10), s.Radius(8), s.BorderWidth(1), s.Gap(3)).Children(func() {
			ui.Text(a.T("activityDetailStallDetected", "count", strconv.Itoa(r.StallCount))).Style(s.FontWeight(s.Semibold))
			ui.Text(a.T("activityDetailStallDetail", "duration", duration(float64(value(r.StallDurationMs))), "gap", duration(float64(value(r.MaxChunkGapMs))))).Style(s.FontSize(11))
		})
	}
}

func (a *screen) usage(r *record) {
	n, limit := r.context()
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		if n >= 0 {
			a.tile("activityDetailContextTokens", strconv.FormatInt(n, 10), s.Palette.Accent)
		}
		a.tile("activityTokenInputUncached", tokens(r.InputTokens), s.Palette.Text)
		a.tile("activityDetailCompletionTokens", tokens(r.OutputTokens), s.Palette.Text)
		a.tile("activityDetailTotalTokens", r.total(), s.Palette.Text)
	})
	if n >= 0 {
		separator()
		a.contextBreakdown(r, n, limit)
	}
	cache := tokens(r.CacheReadTokens)
	if cache == missing && r.InputTokens != nil {
		cache = a.T("activityCacheUnreported")
	}
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		a.tile("activityDetailReasoningTokens", tokens(r.ReasoningTokens), s.Palette.Text)
		a.tile("activityDetailCacheReadTokens", cache, s.Palette.Text)
		if r.CacheWriteTokens != nil {
			a.tile("activityCacheWriteLabel", tokens(r.CacheWriteTokens), s.Palette.Text)
		}
		if r.UnattributedTokens != nil {
			a.tile("activityDetailUnattributedTokens", tokens(r.UnattributedTokens), s.Palette.Text)
		}
		a.tile("activityDetailCacheHitRate", r.cacheHit(), s.Palette.Accent)
	})
}

func (a *screen) contextBreakdown(r *record, n, limit int64) {
	ui.Text(a.T("modelsContextUsage")).Style(s.FontWeight(s.Bold))
	if limit > 0 {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(fmt.Sprintf("%.1f%%", float64(n)/float64(limit)*100)).Style(mono, s.FontWeight(s.Bold), s.FontSize(28))
			kit.Muted(a.T("modelsContextUsed", "used", strconv.FormatInt(n, 10), "limit", strconv.FormatInt(limit, 10)))
		})
		ui.Row().Style(s.Height(8), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.Border.Alpha(.4))).Children(func() {
			ui.Box().Style(s.Height(8), s.Width(s.Percent(min(100, float32(n)/float32(limit)*100))), s.Background(s.Palette.Accent))
		})
		if n <= limit {
			ui.Text(a.T("modelsContextRemaining", "amount", strconv.FormatInt(limit-n, 10))).Style(s.TextColor(success))
		} else {
			ui.Text(a.T("modelsContextOver", "amount", strconv.FormatInt(n-limit, 10))).Style(s.TextColor(negative))
		}
	} else {
		a.field("activityDetailContextTokens", strconv.FormatInt(n, 10))
		kit.Muted(a.T("modelsContextLimitUnknown"))
	}
	if b := r.meta.Breakdown; b != nil {
		if b.PhysicalContextLimit > 0 {
			a.field("modelsContextPhysicalLimit", strconv.FormatInt(b.PhysicalContextLimit, 10))
		}
		a.field("modelsContextSystemPrompt", strconv.FormatInt(b.SystemPromptTokens, 10))
		a.field("modelsContextTools", strconv.FormatInt(b.ToolsTokens, 10))
		a.field("modelsContextMessages", strconv.FormatInt(b.MessagesTokens, 10))
		a.field("modelsContextMcp", strconv.FormatInt(b.McpTokens, 10))
		a.field("modelsContextSkills", strconv.FormatInt(b.SkillsTokens, 10))
		if b.CompressionThreshold > 0 {
			a.field("policyCheckpoint", strconv.FormatInt(b.CompressionThreshold, 10))
		}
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
