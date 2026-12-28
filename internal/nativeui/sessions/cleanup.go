package sessions

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

const (
	inactive = iota
	shallow
	abnormal
	empty
)

type cleanupRule struct {
	enabled      [4]bool
	all, protect bool
	days, calls  int
}

func (r cleanupRule) active() bool { return r.enabled != [4]bool{} }

func protected(e *entry, live map[string]string) bool {
	return e.IsPinned || e.ActiveSubagentCount > 0 || live[e.ID] != ""
}

// 调用统计缺失时不能把深度会话当成一次性测试。与原会话页共用同一组边界。
func (r cleanupRule) checks(e *entry, now int64) [4]bool {
	n := max(e.StepCount, e.ModelCallCount)
	return [4]bool{
		e.UpdatedAtEpochMillis > 0 && now-e.UpdatedAtEpochMillis >= int64(r.days)*86_400_000,
		e.SubagentCount == 0 && e.ActiveSubagentCount == 0 && e.TotalTokens < 50_000 && e.ContextTokens < 30_000 && e.SizeBytes < 1<<20 && (n > 0 || e.IsEmpty) && n <= r.calls,
		e.IsAbnormal, e.IsEmpty,
	}
}

func (r cleanupRule) matches(e *entry, now int64, live map[string]string) bool {
	if !r.active() {
		return true
	}
	if r.protect && protected(e, live) {
		return false
	}
	for i, ok := range r.checks(e, now) {
		if r.enabled[i] && ok != r.all {
			return ok
		}
	}
	return r.all
}

type preview struct {
	counts  [4]int
	guarded int
	hits    []*entry
}

func (r cleanupRule) preview(items []*entry, now int64, live map[string]string) *preview {
	p := &preview{}
	for _, e := range items {
		if protected(e, live) {
			p.guarded++
			if r.protect {
				continue
			}
		}
		for i, ok := range r.checks(e, now) {
			if ok {
				p.counts[i]++
			}
		}
		if r.active() && r.matches(e, now, live) {
			p.hits = append(p.hits, e)
		}
	}
	return p
}

func (v *screen) cleanupDialog(panel ui.Element) {
	v.dialogHeading(panel, "sessionsCleanupRuleDialogTitle", 540, v.T("sessionsCleanupRuleDialogSubtitle"))
	current := v.rule.Peek()
	if !current.active() {
		current = cleanupRule{enabled: [4]bool{true, true, true, true}, protect: true, days: 30, calls: 3}
	}
	var flags [4]*ui.Signal[bool]
	for i, enabled := range current.enabled {
		flags[i] = ui.NewSignal(enabled)
	}
	protect, mode := ui.NewSignal(current.protect), ui.NewSignal(0)
	if current.all {
		mode = ui.NewSignal(1)
	}
	days, calls := ui.NewSignal(float64(current.days)), ui.NewSignal(float64(current.calls))
	draft := ui.NewMemo(func() cleanupRule {
		r := cleanupRule{protect: protect.Get(), all: mode.Get() == 1, days: int(days.Get()), calls: int(calls.Get())}
		for i, f := range flags {
			r.enabled[i] = f.Get()
		}
		return r
	})
	// 在现有搜索、项目和来源范围内预览，保证批量勾选没有隐藏项。
	now := v.now().UnixMilli()
	base := ui.NewMemo(func() *results { f := v.filter(); f.rule = cleanupRule{}; return f.apply(v.data.Get(), now, nil) })
	stats := ui.NewMemo(func() *preview { return draft.Get().preview(base.Get().items, now, v.live.Get()) })
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(0), s.Gap(14), s.PaddingY(8)).Children(func() {
		ui.Column().Style(ruleCard, s.Padding(12), s.Background(s.Palette.Surface)).Children(func() {
			ui.Row().Style(line).Children(func() {
				ui.Text(v.T("sessionsCleanupMatchedHeader")).Style(grow, s.FontWeight(s.Semibold))
				ui.Text(func() string {
					return strconv.Itoa(len(stats.Get().hits)) + " / " + strconv.Itoa(len(base.Get().items))
				}).Style(s.FontSize(16), s.TextColor(kit.TitleColor), s.FontWeight(s.Bold))
			})
			ui.Row().Style(kit.ToolbarStyle).Children(func() {
				ui.Text(func() string {
					if mode.Get() == 1 {
						return v.T("sessionsCleanupMatchedAndHint")
					}
					return v.T("sessionsCleanupMatchedOrHint")
				}).Style(grow, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				bar := kit.Segmented(mode, v.T("sessionsCleanupMatchModeAny"), v.T("sessionsCleanupMatchModeAll"))
				bar.Label(v.T("sessionsQuickFilter")).Style(s.Height(28), s.Padding(2), s.Radius(8))
				for i := range 2 {
					bar.Choice(i).Style(segment, s.FontSize(11))
				}
			})
		})
		for i, key := range []string{"sessionsCleanupRuleInactiveTitle", "sessionsCleanupRuleLowInteractionTitle", "sessionsCleanupRuleAbnormalTitle", "sessionsCleanupEmptyTitle"} {
			ui.Column().Style(ruleCard).Children(func() {
				ui.Row().Style(line).Children(func() {
					kit.Checkbox(flags[i], "").Label(v.T(key))
					switch i {
					case inactive:
						kit.Icon("calendar", 14)
					case shallow:
						kit.Icon("zap", 14)
					case abnormal:
						kit.Icon("triangle-alert", 14).Style(s.TextColor(warnText))
					default:
						kit.Icon("ban", 14).Style(s.TextColor(s.Palette.TextMuted))
					}
					ui.Text(v.T(key)).Style(grow, s.FontWeight(s.Semibold), s.Cursor(s.CursorPointer)).OnClick(func() { flags[i].Set(!flags[i].Peek()) })
					ui.Text(func() string { return v.count("sessionsCleanupCountUnit", stats.Get().counts[i]) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					if i == inactive || i == shallow {
						ui.Text(func() string {
							if i == inactive {
								return v.T("sessionsCleanupInactiveDaysUnit", "days", strconv.Itoa(int(days.Get())))
							}
							return v.T("sessionsCleanupMaxCallsUnit", "calls", strconv.Itoa(int(calls.Get())))
						}).Style(s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor))
					}
				})
				switch i {
				case inactive:
					v.threshold(flags[i], days, true)
				case shallow:
					v.threshold(flags[i], calls, false)
				}
			})
		}
		ui.Row().Style(ruleCard, line, s.PaddingY(10), s.BorderStyle(s.Dashed), s.Background(s.Palette.Surface)).Children(func() {
			kit.Checkbox(protect, "").Label(v.T("sessionsCleanupExcludeProtectedTitle"))
			kit.Icon("shield-check", 14).Style(s.TextColor(kit.TitleColor))
			ui.Text(v.T("sessionsCleanupExcludeProtectedTitle")).Style(grow, s.Cursor(s.CursorPointer)).OnClick(func() { protect.Set(!protect.Peek()) })
			ui.Text(func() string { return v.count("sessionsCleanupProtectedCountUnit", stats.Get().guarded) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.When(protect, s.TextColor(s.Palette.Accent)))
		})
	})
	v.cleanupFooter(draft, stats)
}

var ruleCard = s.Of(s.Width(s.Fill), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(14))

func (v *screen) cleanupFooter(draft *ui.Memo[cleanupRule], stats *ui.Memo[*preview]) {
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Button(v.T("commonReset")).Style(plain).OnClick(func() { v.rule.Set(cleanupRule{}); v.close() })
		kit.Spacer()
		ui.Button(v.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(v.close)
		ui.Button(v.T("commonApply")).Style(button).OnClick(func() { v.rule.Set(draft.Peek()); v.close() })
		ui.PrimaryButton(func() string { return v.count("sessionsCleanupSelectMatched", len(stats.Get().hits)) }).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return len(stats.Get().hits) == 0 || v.Private }).OnClick(func() {
			hits := stats.Peek().hits
			v.rule.Set(draft.Peek())
			v.selectOnly(hits)
			v.close()
		})
	})
}

func (v *screen) threshold(on *ui.Signal[bool], value *ui.Signal[float64], days bool) {
	low, high, presets := 1.0, 20.0, []int{1, 3, 5, 10}
	label, key, field := "sessionsCleanupMaxCallsSliderLabel", "sessionsCleanupCallsShort", "calls"
	if days {
		low, high, presets = 7, 180, []int{14, 30, 60, 90}
		label, key, field = "sessionsCleanupInactiveSliderLabel", "sessionsCleanupDaysShort", "days"
	}
	ui.Show(on, func() {
		ui.Row().Style(kit.ToolbarStyle, s.Gap(6)).Children(func() {
			ui.StepSlider(value, low, high, 1).Label(v.T(label)).Style(grow, s.MinWidth(74))
			number := ui.NumberInput(value, low, high, 1).Label(v.T(label)).Style(s.Gap(2), s.Height(26))
			number.Input().Style(s.Width(46), s.FontSize(12), s.Height(26), s.PaddingX(5))
			number.Decrease().Style(s.Width(20), s.Height(24), s.Padding(0))
			number.Increase().Style(s.Width(20), s.Height(24), s.Padding(0))
			for _, n := range presets {
				text := v.T(key, field, strconv.Itoa(n))
				ui.ButtonBase().Label(text).Checked(func() bool { return value.Get() == float64(n) }).Style(small, s.Cursor(s.CursorPointer), kit.PrimaryCheckedStyle()).OnClick(func() { value.Set(float64(n)) }).Children(func() { ui.Text(text) })
			}
		})
		if !days {
			ui.Text(v.T("sessionsCleanupLowInteractionGuardHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
	})
}
