package models

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"time"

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
	var capacityPtr, outputPtr *int64
	if t.capacity > 0 {
		capacityPtr = &t.capacity
	}
	if t.output > 0 {
		outputPtr = &t.output
	}
	p := model.DefaultBYOKCompressionPolicy(capacityPtr, outputPtr)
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

var presetLimits = []int64{256000, 384000, 512000, 640000, 768000, 896000}

type policyGaugeID string

type policyDraft struct {
	*policyTarget
	basePolicy          model.ModelCompressionPolicy
	limit               *ui.Signal[string]
	limitUnit, preset   *ui.Signal[int]
	passthroughHintBase int64
}

func newPolicyDraft(t *policyTarget) *policyDraft {
	base := t.base()
	p := cmp.Or(t.current, &base)
	selected := 0
	if t.current != nil && (p.MaxTokenLimit != base.MaxTokenLimit || p.MaxOutputTokens != base.MaxOutputTokens || !p.Enabled) {
		selected = len(presetLimits) + 1
		for i, lim := range presetLimits {
			if lim == p.MaxTokenLimit {
				selected = i + 1
				break
			}
		}
	}
	return &policyDraft{
		policyTarget:        t,
		basePolicy:          base,
		preset:              ui.NewSignal(selected),
		limit:               ui.NewSignal(decimal(p.MaxTokenLimit)),
		limitUnit:           ui.NewSignal(0),
		passthroughHintBase: p.TokenThreshold,
	}
}

func (d *policyDraft) selectPreset() {
	index := d.preset.Peek()
	if index > len(presetLimits) {
		return
	}
	limit := d.basePolicy.MaxTokenLimit
	if index > 0 {
		limit = presetLimits[index-1]
	}
	d.limitUnit.Set(0)
	d.limit.Set(decimal(limit))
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

func (d *policyDraft) safeLimit() int64 {
	if d.capacity <= 0 {
		return 0
	}
	return max(0, d.capacity-d.plannerReserve())
}

func (d *policyDraft) plannerReserve() int64 {
	return cmp.Or(d.output, d.basePolicy.MaxOutputTokens)
}

func (d *policyDraft) limitValue() int64 {
	return policyValue(d.limit.Get(), d.limitUnit.Get(), cmp.Or(d.capacity, int64(256000)))
}

// derivedThreshold 自动维护底层透传的 token_threshold，满足服务端校验边界。
// 官方模型优先沿用官方默认值（如 50K），BYOK 按工作上限的 54% 派生，均钳制在安全范围内。
func (d *policyDraft) derivedThreshold(limit int64) int64 {
	if limit < 2 {
		return 1
	}
	out := min(max(d.basePolicy.MaxOutputTokens, 1), limit-1)
	maxAllowed := max(limit-out, 1)
	if d.kind == model.CompressionTargetOfficialCatalog && d.basePolicy.TokenThreshold > 0 {
		return max(min(d.basePolicy.TokenThreshold, maxAllowed), 1)
	}
	if d.preset.Get() == 0 && d.passthroughHintBase > 0 {
		return max(min(d.passthroughHintBase, maxAllowed), 1)
	}
	return max(min((limit*54)/100, maxAllowed), 1)
}

func (d *policyDraft) values() (int64, int64) {
	limit := d.limitValue()
	return limit, d.derivedThreshold(limit)
}

func (d *policyDraft) isDefault() bool {
	return d.preset.Get() == 0
}

func (d *policyDraft) validate(p *kit.Page) string {
	planner := d.plannerReserve()
	if d.capacity > 0 && d.capacity-planner < 4 {
		return p.T("policyNoWorkingWindow")
	}
	if d.isDefault() {
		return ""
	}
	limit := d.limitValue()
	switch {
	case limit > math.MaxUint32:
		return p.T("policyTokenValueTooLarge")
	case limit < 4:
		return p.T("policyLimitMustPositive")
	case d.capacity > 0 && limit > d.capacity-planner:
		return p.T("policyLimitExceedsSafeLimit", "context", tokenLabel(d.capacity), "reserve", tokenLabel(planner), "limit", tokenLabel(limit), "safeLimit", tokenLabel(d.capacity-planner))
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

func (d *policyDraft) field(p *kit.Page, label string) {
	base := func() int64 { return cmp.Or(d.capacity, int64(256000)) }
	ui.Row().Style(line, s.Gap(6), s.Radius(10), s.Height(40), s.Background(func() s.Color { return kit.Colors().Surface }),
		s.Padding(3, 6), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
		ui.TextInput(d.limit).Label(label).Placeholder(p.T("providerCustomTokenPlaceholder")).Style(fill, s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(14), s.Font("monospace"))
		if safe := d.safeLimit(); safe > 0 {
			action("", p.T("policyMaxShort", "value", tokenLabel(safe)), func() {
				d.limitUnit.Set(0)
				d.limit.Set(decimal(safe))
			}).Style(ghost, s.Height(26), s.Padding(0, 8), s.FontSize(11), s.FontWeight(s.Medium)).
				Tooltip(kit.FormatInteger(p.Lang, safe))
		}
		bar := kit.Segmented(d.limitUnit, p.T("modelsTokenUnit"), "%")
		bar.Style(s.Height(28), s.Padding(1), s.Radius(6), s.FontSize(10.5)).Label(label).OnChange(func() {
			denom := max(base(), 1)
			prev := policyValue(d.limit.Peek(), 1-d.limitUnit.Peek(), denom)
			if d.limitUnit.Peek() == 1 {
				prev = min(100, (prev*100+denom/2)/denom)
			}
			d.limit.Set(decimal(prev))
		})
		for i := range 2 {
			bar.Choice(i).Style(s.Padding(0, 9), s.MinHeight(24), s.Radius(5), kit.PrimaryCheckedStyle())
		}
	})
}

func (d *policyDraft) presetBar(p *kit.Page) {
	labels := make([]string, 0, len(presetLimits)+2)
	labels = append(labels, p.T("policyPresetDefault"))
	for _, lim := range presetLimits {
		labels = append(labels, tokenLabel(lim))
	}
	labels = append(labels, p.T("policyPresetCustom"))
	seg := kit.Segmented(d.preset, labels...).FillEqually()
	seg.OnChange(d.selectPreset)
	safe := d.safeLimit()
	for i, label := range labels {
		seg.Choice(i).Style(s.Padding(0, 2)).Tooltip(label)
	}
	for i, lim := range presetLimits {
		seg.Choice(i + 1).Disabled(safe > 0 && lim > safe)
	}
}

func (d *policyDraft) heroCard(p *kit.Page) {
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Radius(12),
		s.Padding(16, 18), s.Gap(12), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.42) })).Children(func() {
		d.heroHeader(p)
		ui.DynamicOn(func() bool { return d.preset.Get() > len(presetLimits) }, func(custom bool) {
			if custom {
				d.field(p, p.T("policyContextLimit"))
				ui.Text(func() string {
					limit := d.limitValue()
					if d.capacity > 0 {
						return kit.FormatInteger(p.Lang, limit) + " / " + kit.FormatInteger(p.Lang, d.capacity) + " (" + percent(limit, d.capacity) + "%)"
					}
					return kit.FormatInteger(p.Lang, limit)
				}).Style(fieldHint, s.Font("monospace"))
			} else {
				ui.Row().Style(line, s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Text(func() string { return kit.FormatInteger(p.Lang, d.limitValue()) }).
						Style(s.FontSize(28), s.FontWeight(s.Bold), s.Font("monospace"), s.FontFeatures("tnum"), s.LetterSpacing(-.5))
					ui.Text(func() string { return tokenLabel(d.limitValue()) }).
						Style(tonal, s.Padding(3, 8), s.FontSize(12), s.FontWeight(s.Bold), s.Radius(7), s.Font("monospace"))
					kit.Spacer()
					if safe := d.safeLimit(); safe > 0 {
						ui.Text(func() string {
							rem := safe - d.limitValue()
							if rem >= 0 {
								return p.T("policyWindowPercent", "pct", percent(d.limitValue(), d.capacity))
							}
							return p.T("policyMaxShort", "value", tokenLabel(safe))
						}).Style(fieldHint, s.Font("monospace"))
					}
				})
			}
			ui.Text(p.T("policyContextLimitHelp")).Style(fieldHint)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.38)))
		d.gauge(p)
	})
}

func (d *policyDraft) heroHeader(p *kit.Page) {
	ui.Row().Style(line, s.Gap(8)).Children(func() {
		ui.Text(p.T("policyContextLimit")).Style(fieldTitle)
		ui.Text("max_token_limit").Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		kit.Spacer()
		ui.Text(func() string {
			idx := d.preset.Get()
			switch {
			case idx == 0:
				return p.T("policyPresetDefault")
			case idx > len(presetLimits):
				return p.T("policyPresetCustom")
			default:
				return p.T("policyPresetBadge")
			}
		}).Style(activeBadge, s.Radius(6), s.Padding(2, 7), s.FontSize(10.5))
	})
}

func (d *policyDraft) gauge(p *kit.Page) {
	reserveDotColor := func() s.Color { return kit.Colors().Tertiary.Alpha(.72) }
	reserveBarColor := func() s.Color { return kit.Colors().Tertiary.Alpha(.48) }
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.Toolbar(func() {
			ui.Text(p.T("policyDistribution")).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			kit.Spacer()
			ui.Row().Style(line, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Row().Style(line, s.Gap(4)).Children(func() {
					dot(s.Palette.Accent, 6)
					ui.Text(p.T("policyLegendWorking")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
				})
				if d.capacity > 0 && d.plannerReserve() > 0 {
					ui.Row().Style(line, s.Gap(4)).Children(func() {
						ui.Box().Style(s.NoShrink(true), s.Width(6), s.Height(6), s.Radius(99), s.Background(reserveDotColor))
						ui.Text(p.T("policyLegendOutputReserve")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
					})
				}
				ui.Row().Style(line, s.Gap(4)).Children(func() {
					dot(s.Palette.Border.Alpha(.9), 6)
					ui.Text(p.T("policyLegendUnused")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
		ui.Dynamic(func() {
			limit := d.limitValue()
			reserve := d.plannerReserve()
			capacity := max(1, cmp.Or(d.capacity, limit*2), limit)
			overSafe := d.capacity > 0 && limit > d.safeLimit()
			workPct := float32(min(100, max(0, float64(limit)*100/float64(capacity))))
			reservePct := float32(0)
			if d.capacity > 0 && reserve > 0 {
				reservePct = float32(min(100, max(0, float64(reserve)*100/float64(capacity))))
				if workPct+reservePct > 100 {
					workPct = max(0, 100-reservePct)
				}
			}
			ui.Row().Style(s.Height(10), s.Width(s.Fill), s.Radius(99), s.Background(s.Palette.Border.Alpha(.55)), s.Overflow(s.Clip)).Label(p.T("policyDistribution")).Children(func() {
				if workPct > 0 {
					ui.Box().Style(s.Width(s.Percent(workPct)), s.Height(10), s.Dynamic(func() s.Attr {
						if overSafe {
							return s.Background(s.Palette.Danger)
						}
						c := kit.Colors()
						return ui.GradientFill(ui.LinearGradient{Angle: 90, From: c.Primary, To: c.Primary.Mix(c.Tertiary, .54)})
					}), ui.Animate(&ui.Transition{Match: policyGaugeID(d.id), Size: true, Colors: true, Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: easeOut}}))
				}
				kit.Spacer()
				if reservePct > 0 {
					ui.Box().Style(s.Width(s.Percent(reservePct)), s.Height(10), s.Background(reserveBarColor))
				}
			})
			ui.Row().Style(line, s.FontSize(10.5), s.Font("monospace"), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("0").Style(s.TextColor(s.Palette.TextMuted))
				limitColor := s.Palette.Accent
				if overSafe {
					limitColor = s.Palette.Danger
				}
				ui.Text(p.T("policyGaugeTriggerAt", "value", tokenLabel(limit))).Style(s.TextColor(limitColor), s.FontWeight(s.Semibold))
				if d.capacity > 0 && reserve > 0 {
					ui.Text(p.T("policyGaugeReserve", "value", tokenLabel(reserve))).Style(s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(tokenLabel(capacity)).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (v *screen) policyDialog(t *policyTarget, panel ui.Element) {
	d := newPolicyDraft(t)
	title := v.T("modelsCompressionPolicy")
	win := ui.Current().Size()
	kit.StyleDialogPanel(panel, title, 660, .90).Style(kit.DialogInset, s.Dynamic(func() s.Attr {
		b := win.Get()
		h := float32(416)
		if d.preset.Get() > len(presetLimits) {
			h += 34
		}
		if t.kind == model.CompressionTargetProviderBinding {
			h += 72
		}
		if b.Width < 560 {
			h += 56
		}
		return s.Height(h)
	}))
	subtitle := v.Mask(t.name)
	if t.capacity > 0 {
		output := d.plannerReserve()
		subtitle += " · " + v.T("policyModelContext", "context", kit.FormatInteger(v.Lang, t.capacity), "output", kit.FormatInteger(v.Lang, output), "available", kit.FormatInteger(v.Lang, max(0, t.capacity-output)))
	}
	kit.DialogHeading(kit.DialogSpec{Title: title, Subtitle: subtitle, Icon: "gauge", CloseLabel: v.T("commonClose"), OnClose: func() { v.policy.Set(nil) }, CloseDisabled: v.saving})
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0), s.Gap(12)).Children(func() {
		d.presetBar(v.Page)
		d.heroCard(v.Page)
		if t.kind == model.CompressionTargetProviderBinding {
			kit.Muted(v.T("policyCliGatewayHelp"))
		}
	})
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Dynamic(func() {
			limit := d.limitValue()
			initial := cmp.Or(t.current, &d.basePolicy)
			msg, icon, color := v.T("policyRestartHostHint"), "rotate-cw", s.Palette.TextMuted
			if limit != initial.MaxTokenLimit || (d.isDefault() && t.current != nil) {
				msg, color = v.T("policyRestartHostModifiedHint"), s.Palette.Warning
			}
			if problem := d.validate(v.Page); problem != "" {
				msg, icon, color = problem, "circle-alert", s.Palette.Danger
			}
			ui.Row().Style(line, s.Gap(6), s.Grow(1), s.MinWidth(125), s.TextColor(color)).Children(func() { kit.Icon(icon, 14); ui.Text(msg).Style(s.FontSize(12), s.MaxLines(2)).Tooltip(msg) })
		})
		kit.DialogOutlineButton(v.T("commonCancel"), "", func() { v.policy.Set(nil) }).Disabled(v.saving)
		kit.DialogPrimaryButton(v.T("policySaveStrategy"), "", func() { v.savePolicy(d) }).Disabled(func() bool { return v.saving() || d.validate(v.Page) != "" })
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
		v.Do(saveKey, func() error {
			if err := svc.SaveCompressionPolicy(kind, id, policy); err != nil {
				return err
			}
			markPolicyPendingRestart(svc, kind, id, svc.GetHosts())
			return nil
		}, func() {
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
