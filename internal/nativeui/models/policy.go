package models

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func decimal(n int64) string { return strconv.FormatInt(n, 10) }

func tokenLabel(n int64) string {
	if n <= 0 {
		return "—"
	}
	for _, base := range []int64{1000000, 1 << 20} {
		if n%base == 0 {
			return decimal(n/base) + "M"
		}
	}
	if n >= 1000000 {
		return strconv.FormatFloat(float64(n/100000)/10, 'f', -1, 64) + "M"
	}
	if n%1000 != 0 && n%1024 == 0 {
		return decimal(n/1024) + "K"
	}
	if n >= 1000 {
		return decimal(n/1000) + "K"
	}
	return decimal(n)
}

// 供应商上限按 1024 进位，压缩预设和手输阈值用 1000 进位。
func parseTokens(text string, base int64) int64 {
	text = strings.ToLower(strings.TrimSpace(text))
	text = strings.NewReplacer(",", "", "_", "").Replace(text)
	if text == "" {
		return 0
	}
	multiplier := int64(1)
	switch text[len(text)-1] {
	case 'k':
		multiplier = base
		text = text[:len(text)-1]
	case 'm':
		multiplier = base * base
		text = text[:len(text)-1]
	}
	if strings.Trim(text, "0123456789.") != "" || (multiplier == 1 && strings.Contains(text, ".")) {
		return 0
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value <= 0 {
		return 0
	}
	return int64(min(value*float64(multiplier), float64(math.MaxUint32+1)))
}

type policyTarget struct {
	kind, id, name    string
	capacity, output  int64
	current, defaults *model.ModelCompressionPolicy
}

func (t *policyTarget) assign(ids []string, list []model.ModelCompressionPolicyAssignment) {
	// 先查所有精确 ID，再回退同模型族。沿用实际命中的指派 ID，避免还原时留下旧策略。
	normalizers := []func(string) string{strings.ToLower, func(id string) string { return model.ModelFamilyBase(strings.ToLower(id)) }, func(id string) string {
		return model.ModelFamilyBase(model.StripContextWindowSuffix(strings.ToLower(id)))
	}}
	if t.kind == model.CompressionTargetProviderBinding {
		normalizers = []func(string) string{func(s string) string { return s }}
	}
	for _, normalize := range normalizers {
		for _, id := range ids {
			key := normalize(id)
			for i, a := range list {
				if key != "" && t.kind == a.TargetType && key == normalize(a.TargetID) {
					t.current = &list[i].Policy
					t.id = a.TargetID
					return
				}
			}
		}
	}
}

func (t *policyTarget) base() model.ModelCompressionPolicy {
	limit := int64(256000)
	if t.capacity > 0 {
		limit = max(4, t.capacity/2)
	}
	reserve := min(cmp.Or(t.output, int64(16384)), 16384, limit/2)
	p := model.ModelCompressionPolicy{
		Enabled: true, UseLastPlannerModel: true, Strategy: "CHECKPOINT_STRATEGY_SAME_MODEL",
		MaxOverheadRatio: "0.30", MovingWindowSize: "1", MaxUserRequests: 10,
		IncludeConversationLog: true, IncludeRunningTaskSnapshots: true, IncludeSubagentSnapshots: true, IncludeArtifactSnapshots: true,
		RetryConfig:   model.CustomModelCheckpointRetryConfig{InitialSleepDurationMs: 1000, ExponentialMultiplier: 2},
		MaxTokenLimit: limit, MaxOutputTokens: reserve, TokenThreshold: min(limit*54/100, limit-reserve),
	}
	if t.defaults != nil && t.defaults.MaxTokenLimit > 0 {
		p = *t.defaults
	}
	if t.capacity > 0 && p.Enabled {
		if resolved := model.ResolveEffectiveCompressionPolicy(&p, &t.capacity, new(cmp.Or(t.output, p.MaxOutputTokens))); resolved != nil {
			return *resolved
		}
	}
	return p
}

var presets = [][2]int64{{256000, 128000}, {384000, 210000}, {512000, 280000}, {640000, 350000}, {768000, 420000}, {896000, 490000}}

type policyDraft struct {
	*policyTarget
	basePolicy                       model.ModelCompressionPolicy
	limit, threshold                 *ui.Signal[string]
	limitUnit, thresholdUnit, preset *ui.Signal[int]
}

func newPolicyDraft(t *policyTarget) *policyDraft {
	base := t.base()
	p := cmp.Or(t.current, &base)
	selected := 0
	if t.current != nil && (p.MaxTokenLimit != base.MaxTokenLimit || p.TokenThreshold != base.TokenThreshold || p.MaxOutputTokens != base.MaxOutputTokens || !p.Enabled) {
		selected = len(presets) + 1
		for i, pair := range presets {
			if pair[0] == p.MaxTokenLimit && p.TokenThreshold <= pair[0]-max(128000, base.MaxOutputTokens) && p.TokenThreshold >= 50000 {
				selected = i + 1
			}
		}
	}
	return &policyDraft{
		policyTarget: t, basePolicy: base, preset: ui.NewSignal(selected),
		limit: ui.NewSignal(decimal(p.MaxTokenLimit)), threshold: ui.NewSignal(decimal(p.TokenThreshold)),
		limitUnit: ui.NewSignal(0), thresholdUnit: ui.NewSignal(0),
	}
}

func (d *policyDraft) selectPreset() {
	index := d.preset.Peek()
	if index > len(presets) {
		return
	}
	pair := [2]int64{d.basePolicy.MaxTokenLimit, d.basePolicy.TokenThreshold}
	if index > 0 {
		pair = presets[index-1]
	}
	d.limitUnit.Set(0)
	d.thresholdUnit.Set(0)
	d.limit.Set(decimal(pair[0]))
	d.threshold.Set(decimal(pair[1]))
}

func policyValue(text string, unit int, base int64) int64 {
	if unit == 0 {
		return parseTokens(text, 1000)
	}
	pct, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
	if err != nil || pct <= 0 || pct > 100 {
		return 0
	}
	return base * pct / 100
}

func (d *policyDraft) values() (int64, int64) {
	limit := policyValue(d.limit.Get(), d.limitUnit.Get(), cmp.Or(d.capacity, int64(256000)))
	return limit, policyValue(d.threshold.Get(), d.thresholdUnit.Get(), limit)
}

func (d *policyDraft) isDefault() bool {
	return d.preset.Get() == 0 && d.threshold.Get() == decimal(d.basePolicy.TokenThreshold)
}

func (d *policyDraft) validate(p *kit.Page) string {
	out := d.basePolicy.MaxOutputTokens
	planner := cmp.Or(d.output, out)
	if d.capacity > 0 && d.capacity-planner < 4 {
		return p.T("policyNoWorkingWindow")
	}
	if d.isDefault() {
		return ""
	}
	limit, threshold := d.values()
	switch {
	case limit > math.MaxUint32 || threshold > math.MaxUint32:
		return p.T("policyTokenValueTooLarge")
	case limit < 4:
		return p.T("policyLimitMustPositive")
	case threshold < 1:
		return p.T("policyThresholdMustPositive")
	case d.capacity > 0 && limit > d.capacity-planner:
		return p.T("policyLimitExceedsSafeLimit", "context", tokenLabel(d.capacity), "reserve", tokenLabel(planner), "limit", tokenLabel(limit), "safeLimit", tokenLabel(d.capacity-planner))
	case threshold >= limit:
		return p.T("policyThresholdExceedsLimit", "threshold", decimal(threshold), "limit", decimal(limit))
	case threshold+out > limit:
		return p.T("policySumExceedsLimit", "sum", decimal(threshold+out), "limit", decimal(limit))
	}
	return ""
}

func groupedTokens(n int64) string {
	text := decimal(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

func percent(n, total int64) string {
	if total <= 0 {
		return "0"
	}
	return strconv.FormatFloat(math.Round(float64(n)*1000/float64(total))/10, 'f', -1, 64)
}

func (d *policyDraft) field(p *kit.Page, label string, value *ui.Signal[string], unit *ui.Signal[int], base func() int64) {
	ui.Row().Style(line, s.Gap(4), s.Radius(8), s.Height(38), s.Background(func() s.Color { return kit.Colors().Surface }),
		s.Padding(3, 5), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
		ui.TextInput(value).Label(label).Placeholder(p.T("providerCustomTokenPlaceholder")).Style(fill, s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(14))
		bar := kit.Segmented(unit, p.T("modelsTokenUnit"), "%")
		bar.Style(s.Height(26), s.Padding(1), s.Radius(5), s.FontSize(10)).Label(label).OnChange(func() {
			denom := max(base(), 1)
			prev := policyValue(value.Peek(), 1-unit.Peek(), denom)
			if unit.Peek() == 1 {
				prev = min(100, (prev*100+denom/2)/denom)
			}
			value.Set(decimal(prev))
		})
		for i := range 2 {
			bar.Choice(i).Style(s.Padding(0, 8), s.MinHeight(22), s.Radius(4), s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))
		}
	})
}

func (d *policyDraft) controls(p *kit.Page) {
	labels := []string{p.T("policyPresetDefault")}
	for _, pair := range presets {
		labels = append(labels, tokenLabel(pair[0]))
	}
	labels = append(labels, p.T("policyPresetCustom"))
	seg := kit.Segmented(d.preset, labels...).FillEqually()
	seg.OnChange(d.selectPreset)
	for i, label := range labels {
		seg.Choice(i).Style(s.Padding(0, 2)).Tooltip(label)
	}
	for i, pair := range presets {
		seg.Choice(i + 1).Disabled(d.capacity > 0 && pair[0] > d.capacity-cmp.Or(d.output, d.basePolicy.MaxOutputTokens) || pair[0]-pair[1] < d.basePolicy.MaxOutputTokens)
	}
	ui.DynamicOn(d.preset.Get, func(idx int) {
		limit, initial, description := d.basePolicy.MaxTokenLimit, d.basePolicy.TokenThreshold, "policyDefaultDesc"
		custom := idx > len(presets)
		if custom {
			description = "policyCustomDesc"
		} else if idx > 0 {
			limit, initial, description = presets[idx-1][0], presets[idx-1][1], "policyPresetDesc"
		}
		kit.Muted(p.T(description))
		pair(func() {
			for i, key := range []string{"policyContextLimit", "policyCheckpoint"} {
				ui.Column().Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Radius(10),
					s.Padding(12, 14), s.Gap(8), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) })).Children(func() {
					values := func() (int64, int64) {
						a, b := d.values()
						if i == 0 {
							return a, cmp.Or(d.capacity, int64(256000))
						}
						return b, a
					}
					label := p.T(key)
					ui.Row().Style(line, s.Height(20)).Children(func() {
						ui.Text(func() string {
							if i == 1 && !custom {
								n, _ := values()
								return label + "  " + tokenLabel(n)
							}
							return label
						}).Style(fieldTitle, fill, s.SingleLine(true)).TooltipTruncated()
						ui.Text(func() string {
							n, total := values()
							if i == 0 {
								return tokenLabel(n)
							}
							return tokenLabel(n) + " · " + percent(n, total) + "%"
						}).Style(tonal, s.Padding(2, 6), s.FontSize(10), s.FontWeight(s.Bold), s.Radius(6))
					})
					if !custom {
						ui.Text(func() string { n, _ := values(); return groupedTokens(n) }).Style(s.FontSize(17), s.FontWeight(s.Bold))
					}
					ui.Text(p.T(key + "Help")).Style(fieldHint)
					kit.Spacer()
					if custom {
						if i == 0 {
							d.field(p, label, d.limit, d.limitUnit, func() int64 { return cmp.Or(d.capacity, int64(256000)) })
						} else {
							d.field(p, label, d.threshold, d.thresholdUnit, func() int64 { n, _ := d.values(); return n })
						}
						ui.Text(func() string {
							n, total := values()
							return groupedTokens(n) + " / " + groupedTokens(total) + " (" + percent(n, total) + "%)"
						}).Style(fieldHint)
					} else if i == 1 {
						d.slider(p, limit, initial)
					} else {
						ui.Text(func() string {
							a, b := d.values()
							text := p.T("policyBufferSummary", "buffer", tokenLabel(max(0, a-b)))
							if d.capacity > 0 {
								text += " · " + p.T("policyWindowPercent", "pct", percent(a, d.capacity))
							}
							return text
						}).Style(fieldHint, s.MinHeight(24))
					}
				})
			}
		})
	})
}

func (d *policyDraft) slider(p *kit.Page, limit, initial int64) {
	low, high, step := int64(50000), limit-max(128000, d.basePolicy.MaxOutputTokens), int64(1000)
	if high < low {
		high = limit - max(1, d.basePolicy.MaxOutputTokens)
		low = min(50000, max(1, high*4/10))
		step = 500
		if high-low < 5000 {
			step = 1
		}
	}
	if high <= low {
		return
	}
	high = low + (high-low)/step*step
	value := ui.NewSignal(float64(min(high, max(low, parseTokens(d.threshold.Peek(), 1000)))))
	update := func(n int64) { value.Set(float64(min(high, max(low, n)))); d.threshold.Set(decimal(n)) }
	ui.Row().Style(line, s.Gap(4)).Children(func() {
		small := s.Of(ghost, s.Height(22), s.Padding(0, 4), s.FontSize(10.5))
		action("", tokenLabel(low), func() { update(low) }).Style(small)
		ui.StepSlider(value, float64(low), float64(high), float64(step)).Style(fill).Label(p.T("policyCheckpoint")).OnChange(func() { d.threshold.Set(decimal(int64(value.Peek()))) })
		action("", p.T("policyMaxShort", "value", tokenLabel(high)), func() { update(high) }).Style(small)
		ui.Show(func() bool { return d.threshold.Get() != decimal(initial) }, func() { action("rotate-ccw", p.T("policyResetThreshold"), func() { update(initial) }).Style(small) })
	})
}

func (d *policyDraft) distribution(p *kit.Page) {
	ui.Column().Style(kit.PanelStyle, s.Padding(14), s.Gap(10), s.Radius(8), s.Background(func() s.Color { return kit.Colors().Lowest })).Children(func() {
		kit.Toolbar(func() {
			ui.Text(p.T("policyDistribution")).Style(fieldTitle)
			kit.Spacer()
			for i, key := range []string{"policyLegendNormal", "policyLegendArchive", "policyLegendUnused"} {
				color := []s.Color{successDot, warningDot, s.Palette.TextMuted}[i]
				ui.Row().Style(line, s.Gap(4)).Children(func() { dot(color, 6); ui.Text(p.T(key)).Style(s.FontSize(10)) })
			}
		})
		ui.Dynamic(func() {
			limit, threshold := d.values()
			capacity := max(1, cmp.Or(d.capacity, limit*2), limit)
			history := min(threshold, limit)
			ui.Row().Style(s.Height(10), s.Width(s.Fill), s.Radius(99), s.Background(s.Palette.Border), s.Overflow(s.Clip)).Label(p.T("policyDistribution")).Children(func() {
				for i, n := range []int64{history, limit - history} {
					if n > 0 {
						ui.Box().Style(s.Width(s.Percent(100*float32(n)/float32(capacity))), s.Height(10), s.Background([]s.Color{successDot, warningDot}[i]))
					}
				}
			})
			ui.Row().Style(line, s.FontSize(10), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("0")
				ui.Text(tokenLabel(threshold)).Style(s.TextColor(s.Palette.Warning))
				ui.Text(tokenLabel(limit)).Style(s.TextColor(s.Palette.Accent))
				ui.Text(tokenLabel(capacity))
			})
		})
	})
}

func (v *screen) policyDialog(t *policyTarget, panel ui.Element) {
	d := newPolicyDraft(t)
	title := v.T("modelsCompressionPolicy")
	win := ui.Current().Size()
	dialogPanel(panel, title).Style(s.Dynamic(func() s.Attr {
		b := win.Get()
		h := float32(520)
		if t.kind == model.CompressionTargetProviderBinding {
			h += 96
		}
		if b.Width < 640 {
			h += 165
		}
		return s.Of(s.Width(840), s.Height(min(h, b.Height*.9)))
	}))
	ui.Row().Style(line).Children(func() {
		ui.Column().Style(fill, s.Gap(4)).Children(func() {
			ui.Row().Style(line).Children(func() {
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).TooltipTruncated()
				ui.Text(v.Mask(t.name)).Style(activeBadge, s.FontSize(10), s.SingleLine(true)).TooltipTruncated()
			})
			if t.capacity > 0 {
				output := cmp.Or(t.output, d.basePolicy.MaxOutputTokens)
				kit.Muted(v.T("policyModelContext", "context", groupedTokens(t.capacity), "output", groupedTokens(output), "available", groupedTokens(max(0, t.capacity-output))))
			}
		})
		kit.IconButton("x", v.T("commonClose"), func() { v.policy.Set(nil) }).Style(ghost).Disabled(v.saving)
	})
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0), s.Gap(14)).Children(func() {
		d.controls(v.Page)
		if t.kind == model.CompressionTargetProviderBinding {
			kit.Muted(v.T("policyCliGatewayHelp"))
		}
		d.distribution(v.Page)
		if t.kind == model.CompressionTargetProviderBinding {
			ui.Row().Style(line, outline, s.Padding(8, 12), s.Radius(8)).Children(func() { kit.Icon("gauge", 14); kit.Muted(v.T("modelsReasoningConfig")) })
		}
	})
	ui.Row().Style(line, s.Gap(10), s.Wrap(true)).Children(func() {
		ui.Dynamic(func() {
			limit, threshold := d.values()
			initial := cmp.Or(t.current, &d.basePolicy)
			msg, icon, color := v.T("policyRestartHostHint"), "rotate-cw", s.Palette.TextMuted
			if limit != initial.MaxTokenLimit || threshold != initial.TokenThreshold {
				msg, color = v.T("policyRestartHostModifiedHint"), s.Palette.Warning
			}
			if problem := d.validate(v.Page); problem != "" {
				msg, icon, color = problem, "circle-alert", s.Palette.Danger
			}
			ui.Row().Style(line, s.Gap(6), s.Grow(1), s.MinWidth(125), s.TextColor(color)).Children(func() { kit.Icon(icon, 14); ui.Text(msg).Style(s.FontSize(12), s.MaxLines(2)).Tooltip(msg) })
		})
		action("", v.T("commonCancel"), func() { v.policy.Set(nil) }).Style(outline).Disabled(v.saving)
		action("", v.T("policySaveStrategy"), func() { v.savePolicy(d) }).Style(primary).Disabled(func() bool { return v.saving() || d.validate(v.Page) != "" })
	})
}

func (v *screen) savePolicy(d *policyDraft) {
	var policy *model.ModelCompressionPolicy
	if !d.isDefault() {
		next := *cmp.Or(d.current, &d.basePolicy)
		next.Enabled = true
		next.MaxTokenLimit, next.TokenThreshold = d.values()
		next.MaxOutputTokens = d.basePolicy.MaxOutputTokens
		next.Strategy = cmp.Or(next.Strategy, "CHECKPOINT_STRATEGY_SAME_MODEL")
		policy = &next
	}
	if policy == nil && d.current == nil || policy != nil && d.current != nil && *policy == *d.current {
		v.policy.Set(nil)
		v.Toast(v.T("policySavedSuccess"))
		return
	}
	svc, kind, id := v.Svc, d.kind, d.id
	save := func() {
		v.Do(saveKey, func() error { return svc.SaveCompressionPolicy(kind, id, policy) }, func() {
			if v.policy.Peek() == d.policyTarget {
				v.policy.Set(nil)
			}
			v.Toast(v.T("policySavedRestartRequired"))
			v.reload()
		})
	}
	if policy == nil && d.current != nil {
		v.Confirm(v.T("commonReset"), v.Mask(d.name)+" · "+v.T("policyPresetDefault"), save)
		return
	}
	save()
}
