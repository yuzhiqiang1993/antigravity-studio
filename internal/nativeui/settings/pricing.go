package settings

import (
	"cmp"
	"maps"
	"math"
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
	aliasMode = iota
	customMode
	freeMode
)

type priceEditor struct {
	key                       string
	original                  model.ModelPricingOverride
	mode                      *ui.Signal[int]
	search, alias, validation *ui.Signal[string]
	rates                     [5]*ui.Signal[string]
	results                   *ui.Signal[[]model.PricingCatalogCandidate]
	loading, failed           *ui.Signal[bool]
	allowClose                bool
}

var priceKeys = [5]string{"usagePricingFieldInput", "usagePricingFieldOutput", "usagePricingFieldCacheRead", "usagePricingFieldCacheWrite", "usagePricingFieldReasoning"}

func priceFields(p *model.ModelPricingOverride) [5]**float64 {
	return [5]**float64{&p.Input, &p.Output, &p.CacheRead, &p.CacheWrite, &p.Reasoning}
}

func rateText(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func modelName(key string) string {
	if _, rest, ok := strings.Cut(key, "/"); ok && rest != "" {
		return rest
	}
	return key
}

func newPriceEditor(key string, value model.ModelPricingOverride) *priceEditor {
	mode := aliasMode
	switch value.Mode {
	case "custom":
		mode = customMode
	case "free":
		mode = freeMode
	}
	q := strings.TrimPrefix(model.ModelFamilyBase(modelName(key)), "byok-")
	p := &priceEditor{
		key: key, original: value, mode: ui.NewSignal(mode), search: ui.NewSignal(cmp.Or(value.AliasKey, q)),
		alias: ui.NewSignal(value.AliasKey), validation: ui.NewSignal(""),
		results: ui.NewSignalFunc([]model.PricingCatalogCandidate(nil), nil),
		loading: ui.NewSignal(false), failed: ui.NewSignal(false),
	}
	for i, field := range priceFields(&value) {
		p.rates[i] = ui.NewSignal(rateText(*field))
	}
	return p
}

func (p *priceEditor) value() (*model.ModelPricingOverride, string) {
	switch p.mode.Peek() {
	case freeMode:
		return &model.ModelPricingOverride{Mode: "free"}, ""
	case aliasMode:
		key := strings.TrimSpace(p.alias.Peek())
		if key == "" {
			return nil, "usagePricingValidationAliasRequired"
		}
		return &model.ModelPricingOverride{Mode: "alias", AliasKey: key}, ""
	}
	value := &model.ModelPricingOverride{Mode: "custom"}
	filled := false
	for i, field := range priceFields(value) {
		raw := strings.TrimSpace(p.rates[i].Peek())
		if raw == "" {
			continue
		}
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, "usagePricingValidationNegative"
		}
		*field, filled = &n, true
	}
	if !filled {
		return nil, "usagePricingValidationCustomRequired"
	}
	return value, ""
}

func copyCandidate(c model.PricingCatalogCandidate) model.ModelPricingOverride {
	result := model.ModelPricingOverride{Mode: "custom"}
	rates := [5]float64{c.Input, c.Output, c.CacheRead, c.CacheWrite, c.Reasoning}
	has := [5]bool{c.HasInput, c.HasOutput, c.HasCacheRead, c.HasCacheWrite, c.HasReasoning && !c.ReasoningFromOutput}
	for i, field := range priceFields(&result) {
		if has[i] {
			*field = &rates[i]
		}
	}
	return result
}

func (e *editor) priceSummary(rule model.ModelPricingOverride) string {
	switch rule.Mode {
	case "":
		return e.T("usagePricingResetDefault")
	case "free":
		return e.T("usagePricingRuleFreeSummary")
	case "alias":
		return e.T("usagePricingRuleAliasSummary", "key", e.Mask(rule.AliasKey))
	}
	var parts []string
	for i, item := range priceFields(&rule) {
		if *item != nil {
			parts = append(parts, e.T(priceKeys[i])+" $"+rateText(*item))
		}
	}
	return cmp.Or(strings.Join(parts, " · "), e.T("usagePricingBadgeCustom"))
}

func (e *editor) pricingList(rules map[string]model.ModelPricingOverride) {
	settingRow("tag", e.T("usagePricingOverridesTitle"), e.T("usagePricingOverridesDesc"), func() {
		count := e.T("usagePricingOverridesEmpty")
		if len(rules) > 0 {
			count = e.T("usagePricingOverridesCount", "count", strconv.Itoa(len(rules)))
		}
		ui.Text(count).Style(caption, s.Padding(4, 10), s.Radius(16), s.FontWeight(s.Semibold), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.70) }))
		kit.IconButton("chart-column", e.T("navUsage"), e.navigate("usage")).Disabled(e.locked)
	})
	if len(rules) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Gap(1)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border}).Children(func() {
		for _, key := range slices.Sorted(maps.Keys(rules)) {
			value := rules[key]
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Font("monospace")).Children(func() {
					ui.Text(e.Mask(modelName(key))).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(e.Mask(key))
					ui.Text(e.priceSummary(value)).Style(caption, s.FontSize(11), s.SingleLine(true)).Tooltip(e.priceSummary(value))
				})
				kit.IconButton("pencil", e.T("usagePricingConfigureBtn"), func() {
					p := newPriceEditor(key, value)
					if e.Private {
						p.search.Set(e.Mask(p.search.Peek()))
					}
					e.pricing.Set(p)
				}).Style(s.Size(26), s.TextColor(variantText)).Tooltip(e.T("usagePricingEditTooltip")).Disabled(e.locked)
				kit.IconButton("trash-2", e.T("usagePricingResetDefault"), func() { e.resetPrice(key, value) }).Style(destructiveIcon, s.Size(26)).Disabled(e.locked)
			})
		}
	})
}

// 单键接口不接收期望版本。沿用 SaveConfig 的版本检查和费率重载，保留并发修改的其他计费键。
func priceChange(key string, old model.ModelPricingOverride, next *model.ModelPricingOverride) change {
	return replace(&old, next, func(c *model.AppConfig) *model.ModelPricingOverride {
		v, ok := c.PricingOverrides[key]
		if !ok {
			return nil
		}
		return &v
	}, func(c *model.AppConfig, v *model.ModelPricingOverride) {
		m := maps.Clone(c.PricingOverrides)
		if v == nil {
			delete(m, key)
		} else {
			if m == nil {
				m = make(map[string]model.ModelPricingOverride)
			}
			m[key] = *v
		}
		c.PricingOverrides = m
	})
}

func (e *editor) resetPrice(key string, old model.ModelPricingOverride) {
	e.Confirm(e.T("usagePricingResetDefault"), e.Mask(modelName(key))+"\n"+e.priceSummary(old), func() {
		e.applyPrice(key, old, nil)
	})
}

func (e *editor) applyPrice(key string, old model.ModelPricingOverride, next *model.ModelPricingOverride) {
	d := priceChange(key, old, next)
	d.done = func() {
		if next == nil {
			e.Toast(e.T("usagePricingResetSuccess"))
		} else {
			e.Toast(e.T("usagePricingSaveSuccess"))
		}
	}
	e.submit(d)
}

// 点击弹窗外部和 Esc 也会尝试关闭。保存尚未完成时保持编辑器，丢弃修改前确认。
func (e *editor) watchPriceDialog() {
	ui.Watch(e.pricing.Get, func(current, previous *priceEditor) {
		if current != nil || previous == nil || previous.allowClose {
			return
		}
		if e.pending.Peek() != nil {
			e.pricing.Set(previous)
			return
		}
		value, warning := previous.value()
		if warning == "" && reflect.DeepEqual(value, &previous.original) {
			return
		}
		e.pricing.Set(previous)
		e.Confirm(e.T("providerDiscardConfirmTitle"), e.Mask(modelName(previous.key)), func() {
			previous.allowClose = true
			e.pricing.Set(nil)
		})
	})
	ui.DialogFor(e.pricing, e.priceDialog)
}

func (e *editor) priceDialog(p *priceEditor, panel ui.Element) {
	panel.Label(e.T("usagePricingDialogTitle")).Style(s.Width(560), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(94)), s.Gap(12), s.FontSize(13))
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		iconBox("dollar-sign", 36, 18)
		textPair(e.T("usagePricingDialogTitle"), e.T("usagePricingDialogSubtitle"))
	})
	ui.Text(e.Mask(modelName(p.key))).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true), s.Padding(10, 14), s.Radius(12), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }))
	modes := kit.Segmented(p.mode, e.T("usagePricingModeAlias"), e.T("usagePricingModeCustom"), e.T("usagePricingModeFree")).FillEqually()
	modes.Label(e.T("usagePricingDialogTitle")).OnChange(func() { p.validation.Set("") })
	modes.Style(s.Padding(4), s.Gap(0))
	for i, icon := range []string{"link-2", "dollar-sign", "sparkles"} {
		modes.Choice(i).Disabled(e.locked).Style(s.MinHeight(22), s.Height(22), s.Padding(0, 10), s.FontSize(12), s.Gap(6)).Children(func() { kit.Icon(icon, 13).Style(s.Order(-1)) })
	}
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(52), s.MaxHeight(320), s.Gap(12)).Children(func() {
		ui.DynamicOn(p.mode.Get, func(mode int) {
			switch mode {
			case aliasMode:
				e.priceSearch(p)
			case freeMode:
				ui.Text(e.T("usagePricingFreeDesc")).Style(caption, s.Padding(12, 14), s.Radius(12), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }))
			case customMode:
				e.customRates(p)
			}
		})
	})
	ui.Show(func() bool { return p.validation.Get() != "" }, func() {
		ui.Text(p.validation).Style(s.TextColor(s.Palette.Danger))
	})
	e.saveFeedback()
	kit.Toolbar(func() {
		button("rotate-ccw", e.T("usagePricingResetDefault"), outline, func() { e.resetPrice(p.key, p.original) }).Disabled(e.locked)
		kit.Spacer()
		button("", e.T("commonCancel"), outline, func() { e.pricing.Set(nil) }).Disabled(e.locked)
		ui.PrimaryButton(e.T("usagePricingSaveApply")).Style(filled).Disabled(e.locked).OnClick(func() {
			value, warning := p.value()
			if warning != "" {
				p.validation.Set(e.T(warning))
				return
			}
			e.applyPrice(p.key, p.original, value)
		})
	})
}

func (e *editor) customRates(p *priceEditor) {
	ui.Text(e.T("usagePricingUnitHint")).Style(caption, s.FontSize(11))
	ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10)).Children(func() {
		for i, key := range priceKeys {
			ui.Column().Style(s.Gap(4), s.When(i == 4, s.ColumnSpan(-1))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
					ui.Text(e.T(key)).Style(caption, s.FontWeight(s.Semibold))
					if i == 4 {
						ui.Text(e.T("usagePricingReasoningHint")).Style(caption, s.FontSize(10), s.MarginLeft(s.AutoMargin))
					}
				})
				ui.TextInput(p.rates[i]).Keyboard(ui.KeyboardDecimal).OnChange(func() { p.validation.Set("") }).Placeholder(func() string {
					if i == 4 {
						return cmp.Or(p.rates[1].Get(), "0.6")
					}
					return []string{"0.15", "0.6", "0.003", "0"}[i]
				}).Label(e.T(key)).Style(fieldStyle, s.Font("monospace"), s.Width(s.Fill)).Disabled(e.locked)
			})
		}
	})
}

func (e *editor) priceSearch(p *priceEditor) {
	ui.SearchField(p.search).Placeholder(e.T("usagePricingSearchPlaceholder")).Label(e.T("usagePricingSearchPlaceholder")).Disabled(e.locked)
	ui.Watch(p.search.Get, func(q, _ string) {
		p.loading.Set(true)
		ui.OnCleanup(ui.Current().After(120*time.Millisecond, func() { e.searchRates(p, q) }))
	})
	ui.ScrollView().Scrollbars(false).Style(s.Height(200), s.Gap(1), s.Width(s.Fill), s.BorderWidth(1), s.Radius(12), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Dynamic(func() {
			switch {
			case p.loading.Get():
				kit.Muted(e.T("commonLoading"))
			case p.failed.Get():
				actionRow(e.T("commonFetchFailed"), func() {
					ui.Button(e.T("commonRetry")).OnClick(func() { e.searchRates(p, p.search.Peek()) })
				})
			case len(p.results.Get()) == 0:
				kit.Muted(e.T("usagePricingSearchEmpty"))
			default:
				for _, r := range p.results.Get() {
					e.candidateRow(p, r)
				}
			}
		})
	})
	ui.Dynamic(func() {
		if key := p.alias.Get(); key != "" {
			matches := p.results.Get()
			row(e.T("usagePricingSelectedRef"), e.Mask(key), func() {
				for _, result := range matches {
					if result.Key == key {
						ui.Button(e.T("usagePricingCopyToCustom")).Disabled(e.locked).OnClick(func() {
							price := copyCandidate(result)
							for i, field := range priceFields(&price) {
								p.rates[i].Set(rateText(*field))
							}
							p.mode.Set(customMode)
						})
						break
					}
				}
			})
		}
	})
}

func (e *editor) candidateRow(p *priceEditor, r model.PricingCatalogCandidate) {
	ui.ButtonBase().Label(e.Mask(r.Key)).Style(s.Width(s.Fill), s.Font("monospace"), s.FontSize(12), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)), feedback, s.Justify(s.Start), s.Padding(8, 12), s.Dynamic(func() s.Attr {
		if p.alias.Get() == r.Key {
			return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent))
		}
		return s.Attr{}
	})).Disabled(e.locked).OnClick(func() {
		p.alias.Set(r.Key)
		p.validation.Set("")
	}).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(e.Mask(r.Key)).Style(s.SingleLine(true), s.FontWeight(s.Medium))
			summary := e.priceSummary(copyCandidate(r))
			ui.Text(summary).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(summary)
		})
		if r.HasTiers {
			kit.Muted(e.T("usagePricingHasTiersTag"))
		}
	})
}

func (e *editor) searchRates(p *priceEditor, raw string) {
	svc := e.Svc
	p.loading.Set(true)
	var candidates []model.PricingCatalogCandidate
	e.Load("settings.rates", func() error {
		query := strings.TrimSpace(raw)
		var err error
		candidates, err = svc.SearchPricingCatalog(query, 30)
		if err == nil && len(candidates) == 0 && strings.Contains(query, "-") {
			terms := strings.FieldsFunc(query, func(r rune) bool { return strings.ContainsRune("-_ /", r) })
			terms = slices.DeleteFunc(terms, func(s string) bool {
				_, err := strconv.Atoi(s)
				return len(s) < 2 || err == nil
			})
			if len(terms) > 0 {
				candidates, err = svc.SearchPricingCatalog(strings.Join(terms[:min(2, len(terms))], " "), 30)
			}
		}
		return err
	}, func(err error) {
		if e.pricing.Peek() != p || p.search.Peek() != raw || p.mode.Peek() != aliasMode {
			return
		}
		p.loading.Set(false)
		p.failed.Set(err != nil)
		p.results.Set(candidates)
		if err != nil {
			e.Error(err)
		}
	})
}
