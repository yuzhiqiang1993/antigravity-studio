package usage

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"reflect"
	"regexp"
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

var rateLabels = [...]string{"usagePricingFieldInput", "usagePricingFieldOutput", "usagePricingFieldCacheRead", "usagePricingFieldCacheWrite", "usagePricingFieldReasoning"}

type priceEditor struct {
	title, matched string
	drafts         []*priceDraft
	scope          *ui.Signal[int]
}

type priceDraft struct {
	key                    string
	before                 model.ModelPricingOverride
	exists                 bool
	mode                   *ui.Signal[int]
	search, alias, problem *ui.Signal[string]
	rates                  [5]*ui.Signal[string]
}

func lookupPrice(prices map[string]model.ModelPricingOverride, key string) (model.ModelPricingOverride, bool) {
	v, ok := prices[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		v, ok = prices[key]
	}
	return v, ok
}

func (d *dashboard) priceDescription(r model.ModelPricingOverride) string {
	switch r.Mode {
	case "free":
		return d.T("usagePricingBadgeFree")
	case "alias":
		return d.T("usagePricingRuleAliasSummary", "key", d.Mask(r.AliasKey))
	}
	return d.T("usagePricingBadgeCustom")
}

var hintSuffix = regexp.MustCompile(`(?i)(-[0-9a-f]{8}(-(high|medium|low|xhigh|max|minimal|off))?|-(tiered|disabled|default)|\s*\([^)]*\))$`)

func searchHint(id string) string {
	leaf := strings.TrimSpace(id[strings.LastIndex(id, "/")+1:])
	clean := strings.TrimPrefix(strings.TrimPrefix(leaf, "byok-"), "sn-")
	return cmp.Or(strings.TrimSpace(model.StripReasoningSuffixFromModelID(hintSuffix.ReplaceAllString(clean, ""))), leaf)
}

func (d *dashboard) openEditor(v *snapshot, b model.UsageModelBucket) {
	key := cmp.Or(b.PricingTargetKey, b.ID)
	keys := []string{key}
	if b.PricingResponseKey != "" && !strings.EqualFold(key, b.PricingResponseKey) {
		keys = append(keys, b.PricingResponseKey)
	}
	selected := 0
	editor := &priceEditor{title: d.modelName(b.DisplayName, b.ID), matched: d.Mask(b.PricingMatchedKey)}
	hint := cmp.Or(b.PricingMatchedKey, searchHint(cmp.Or(b.ID, b.DisplayName)))
	for i, k := range keys {
		if strings.EqualFold(k, b.PricingOverrideKey) {
			selected = i
		}
		f := d.draft(v, k, hint)
		if !f.exists && b.PricingOverrideKey == "" {
			f.alias.Set(b.PricingMatchedKey)
		}
		editor.drafts = append(editor.drafts, f)
	}
	editor.scope = ui.NewSignal(selected)
	d.edit.Set(editor)
}

func (d *dashboard) draft(v *snapshot, key, hint string) *priceDraft {
	prior, exists := lookupPrice(v.prices, key)
	mode := aliasMode
	switch prior.Mode {
	case "custom":
		mode = customMode
	case "free":
		mode = freeMode
	}
	f := &priceDraft{key: key, before: prior, exists: exists, mode: ui.NewSignal(mode),
		search: ui.NewSignal(d.Mask(cmp.Or(prior.AliasKey, hint))), alias: ui.NewSignal(prior.AliasKey), problem: ui.NewSignal("")}
	for j, value := range []*float64{prior.Input, prior.Output, prior.CacheRead, prior.CacheWrite, prior.Reasoning} {
		raw := ""
		if value != nil {
			raw = strconv.FormatFloat(*value, 'f', -1, 64)
		}
		f.rates[j] = ui.NewSignal(raw)
	}
	return f
}

func (d *dashboard) ruleDialog(v *snapshot, panel ui.Element) {
	title := d.T("usagePricingOverridesTitle")
	kit.StyleDialogPanel(panel, title, 640, .90).Style(kit.DialogInset, s.Height(460))
	kit.DialogHeading(kit.DialogSpec{Title: title, Subtitle: d.T("usagePricingOverridesDesc"), Icon: "sliders-horizontal", CloseLabel: d.T("commonClose"), OnClose: func() { d.rules.Set(nil) }})
	keys := slices.Sorted(maps.Keys(v.prices))
	search := ui.NewSignal("")
	label := d.T("usageModelSearchPlaceholder")
	field := ui.SearchField(search).Placeholder(label)
	field.Label(label).Style(s.Height(34), s.Radius(9)).Focus()
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
	matches := func() []string {
		term := strings.ToLower(strings.TrimSpace(search.Get()))
		if term == "" {
			return keys
		}
		var found []string
		for _, key := range keys {
			if strings.Contains(strings.ToLower(d.Mask(key)), term) {
				found = append(found, key)
			}
		}
		return found
	}
	filtered := ui.NewMemoFunc(matches, nil)
	open := func(key string) {
		// 编辑器覆盖规则列表，取消或按 Esc 时保留搜索和滚动位置。
		d.edit.Set(&priceEditor{title: d.Mask(key), scope: ui.NewSignal(0), drafts: []*priceDraft{d.draft(v, key, searchHint(key))}})
	}
	field.OnSubmit(func() {
		if keys := filtered.Peek(); len(keys) == 1 {
			open(keys[0])
		}
	})
	ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.Muted(d.T("usageFilterNoMatch"))
			kit.DialogQuietButton(d.T("commonClearInput"), "x", func() { search.Set(""); field.Focus() })
		})
	})
	list := ui.List(filtered, func(key string) string { return key }, func(key string, _ ui.ListRow) {
		name := d.Mask(key)
		ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center), s.Gap(10), s.PaddingX(8), s.Radius(8), s.Hover(s.Background(s.Palette.SurfaceHover)), s.FocusWithin(s.Background(s.Palette.SurfaceHover))).Children(func() {
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Medium), s.SingleLine(true)).Tooltip(name)
			detail := d.priceDescription(v.prices[key])
			ui.Text(detail).Style(s.MaxWidth(200), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(detail)
			kit.DialogQuietButton(d.T("usagePricingConfigureBtn"), "pencil", func() { open(key) }).Style(s.TextColor(kit.TitleColor))
		})
	}).RowHeight(42).Label(title).Style(s.Grow(1), s.MinHeight(0))
	list.Scrollbars(false)
	ui.Watch(search.Get, func(string, string) { list.ScrollTo(0, s.Start) })
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Text(func() string { return d.T("usageFilterMatchCount", "count", strconv.Itoa(len(filtered.Get()))) }).Style(muted)
		kit.Spacer()
		ui.Button(d.T("commonClose")).Style(kit.DialogOutlineStyle).OnClick(func() { d.rules.Set(nil) })
	})
}

func (f *priceDraft) payload() (*model.ModelPricingOverride, string) {
	switch f.mode.Peek() {
	case freeMode:
		return &model.ModelPricingOverride{Mode: "free"}, ""
	case aliasMode:
		key := strings.TrimSpace(f.alias.Peek())
		if key == "" {
			return nil, "usagePricingValidationAliasRequired"
		}
		return &model.ModelPricingOverride{Mode: "alias", AliasKey: key}, ""
	}
	var rates [5]string
	for i, v := range f.rates {
		rates[i] = v.Peek()
	}
	return customRates(rates)
}

// 留空与显式零价分开处理，推理费率留空才会跟随输出单价。
func customRates(rates [5]string) (*model.ModelPricingOverride, string) {
	out := &model.ModelPricingOverride{Mode: "custom"}
	fields := [...]**float64{&out.Input, &out.Output, &out.CacheRead, &out.CacheWrite, &out.Reasoning}
	has := false
	for i, raw := range rates {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return nil, "usagePricingValidationNegative"
		}
		*fields[i] = &v
		has = true
	}
	if !has {
		return nil, "usagePricingValidationCustomRequired"
	}
	return out, ""
}

// 搜索只用于定位候选，不属于修改。保留切换计价范围之前输入的值。
func (f *priceDraft) values() [7]string {
	v := [7]string{strconv.Itoa(f.mode.Peek()), f.alias.Peek()}
	for i, r := range f.rates {
		v[i+2] = r.Peek()
	}
	return v
}

func (d *dashboard) priceDialog(e *priceEditor, panel ui.Element, requestClose func()) func() bool {
	initial := make([][7]string, len(e.drafts))
	for i, f := range e.drafts {
		initial[i] = f.values()
	}
	title := d.T("usagePricingDialogTitle")
	size := ui.Current().Size()
	kit.StyleDialogPanel(panel, title, 620, .94).Style(kit.DialogInset, s.Gap(12))
	kit.DialogHeading(kit.DialogSpec{Title: title, Subtitle: d.T("usagePricingDialogSubtitle"), Icon: "dollar-sign", CloseLabel: d.T("commonClose"), CloseDisabled: func() bool { return d.Busy("usage.price") }, OnClose: requestClose})
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Gap(12), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(10, 14), s.Gap(4), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
			row(func() {
				ui.Text(e.title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(14), s.FontWeight(s.Bold)).Tooltip(e.title)
				ui.Text(func() string { return d.Mask(e.drafts[e.scope.Get()].key) }).Style(mono, muted, s.MaxWidth(230), s.SingleLine(true)).TooltipTruncated()
			})
			if key := e.matched; key != "" {
				ui.Text(d.T("usagePricingCurrentMatch", "key", d.Mask(key))).Style(muted, mono, s.SingleLine(true)).Tooltip(d.Mask(key))
			}
		})
		if len(e.drafts) > 1 {
			d.priceScopes(e)
		}
		ui.DynamicOn(e.scope.Get, func(idx int) {
			f := e.drafts[idx]
			labels := []string{d.T("usagePricingModeAlias"), d.T("usagePricingModeCustom"), d.T("usagePricingModeFree")}
			modes := kit.Segmented(f.mode, labels...).FillEqually()
			modes.Label(title).OnChange(func() { f.problem.Set("") })
			for i, label := range labels {
				modes.Choice(i).Style(beforeIcon, s.PaddingX(6)).Tooltip(label).Children(func() {
					kit.Icon([]string{"link-2", "dollar-sign", "sparkles"}[i], 13)
				})
			}
			kit.TabContent(f.mode.Get, s.Of(s.Width(s.Fill), s.Gap(14)), func(mode int) {
				switch mode {
				case aliasMode:
					ui.Column().Style(s.Gap(10), s.Height(func() s.Length { return s.Px(min(300, max(160, size.Get().Height-355))) })).Children(func() { d.catalog(e, f) })
				case customMode:
					d.customFields(f)
				case freeMode:
					ui.Text(d.T("usagePricingFreeDesc")).Style(s.Padding(12, 14), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.TextMuted))
				}
			})
		})
	})
	ui.DynamicOn(e.scope.Get, func(idx int) { d.priceActions(e, e.drafts[idx]) })
	return func() bool {
		for i, f := range e.drafts {
			if f.values() != initial[i] {
				return true
			}
		}
		return false
	}
}

func (d *dashboard) priceScopes(e *priceEditor) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(d.T("usagePricingScopeLabel")).Style(s.FontWeight(s.Semibold))
		for i, draft := range e.drafts {
			key := draft.key
			if _, leaf, ok := strings.Cut(key, "/"); ok {
				key = leaf
			}
			label := d.T([...]string{"usagePricingScopeBinding", "usagePricingScopeResponse"}[i], "key", d.Mask(key))
			selected := func() bool { return e.scope.Get() == i }
			ui.ButtonBase().Label(label).Tooltip(label).Checked(selected).OnClick(func() { e.scope.Set(i) }).Style(s.Direction(s.Horizontal), s.Align(s.Center),
				s.Gap(8), s.Padding(8, 12), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), hover, s.Checked(s.BorderColor(s.Palette.Accent),
					s.Background(s.Palette.Accent.Alpha(.08)))).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(label).Style(mono, s.FontWeight(s.Semibold), s.SingleLine(true))
					if i == 0 {
						ui.Text(d.T("usagePricingScopeBindingHint")).Style(muted)
					}
				})
				kit.Icon("check", 14).Style(s.TextColor(s.Palette.Accent)).Hidden(func() bool { return !selected() })
			})
		}
	})
}

func (d *dashboard) priceActions(e *priceEditor, f *priceDraft) {
	busy := func() bool { return d.Busy("usage.price") }
	ui.Show(func() bool { return f.problem.Get() != "" }, func() {
		ui.Row().Role(ui.RoleAlert).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.TextColor(s.Palette.Danger)).Children(func() {
			kit.Icon("circle-alert", 15)
			ui.Text(f.problem).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Medium))
		})
	})
	ui.Row().Style(kit.DialogActions).Children(func() {
		if f.exists {
			kit.DialogQuietButton(d.T("usagePricingResetDefault"), "rotate-ccw", func() {
				d.Confirm(d.T("usagePricingResetDefault"), d.Mask(f.key)+"\n"+d.T("usagePricingDialogSubtitle"), func() { d.savePrice(e, f, nil) })
			}).Disabled(busy)
		}
		kit.Spacer()
		ui.Button(d.T("commonCancel")).Style(kit.DialogOutlineStyle).Disabled(busy).OnClick(func() { d.edit.Set(nil) })
		ui.PrimaryButton(d.T("usagePricingSaveApply")).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return busy() || f.key == "" }).OnClick(func() {
			payload, problem := f.payload()
			if problem != "" {
				f.problem.Set(d.T(problem))
				return
			}
			d.savePrice(e, f, payload)
		})
	})
}

func (d *dashboard) savePrice(editor *priceEditor, f *priceDraft, payload *model.ModelPricingOverride) {
	svc, key, before, exists := d.Svc, f.key, f.before, f.exists
	stale := d.T("accountsRelayConfigStale")
	d.Do("usage.price", func() error {
		current, ok := lookupPrice(svc.GetConfig().PricingOverrides, key)
		if ok != exists || !reflect.DeepEqual(before, current) {
			return errors.New(stale)
		}
		return svc.SetModelPricingOverride(key, payload)
	}, func() {
		if d.edit.Peek() == editor {
			d.edit.Set(nil)
			d.rules.Set(nil)
		}
		if payload == nil {
			d.Toast(d.T("usagePricingResetSuccess"))
		} else {
			d.Toast(d.T("usagePricingSaveSuccess"))
		}
		d.data.Set(nil)
		d.report.Set(nil)
		d.load(true)
		if d.tab.Peek() == 0 {
			d.loadQuota(false)
		}
	})
}

func (d *dashboard) customFields(f *priceDraft) {
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text(d.T("usagePricingUnitHint")).Style(muted)
		for i := 0; i < len(rateLabels); i += 2 {
			ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				for j := i; j < min(i+2, len(rateLabels)); j++ {
					label := d.T(rateLabels[j])
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text(label).Style(s.FontWeight(s.Semibold), s.FontSize(12))
						ui.TextInput(f.rates[j]).Placeholder(func() string {
							if j == 4 {
								return cmp.Or(f.rates[1].Get(), "0.6")
							}
							return [...]string{"0.15", "0.6", "0.003", "0"}[j]
						}).OnChange(func() { f.problem.Set("") }).Label(label).Style(mono, s.Height(32), s.Width(s.Fill))
					})
				}
			})
		}
		ui.Text(d.T("usagePricingReasoningHint")).Style(muted)
	})
}

func candidateRates(c model.PricingCatalogCandidate) [5]string {
	var rates [5]string
	present := [...]bool{c.HasInput, c.HasOutput, c.HasCacheRead, c.HasCacheWrite, c.HasReasoning && !c.ReasoningFromOutput}
	for i, v := range [...]float64{c.Input, c.Output, c.CacheRead, c.CacheWrite, c.Reasoning} {
		if present[i] {
			rates[i] = strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return rates
}

func (d *dashboard) catalog(e *priceEditor, f *priceDraft) {
	rows := ui.NewSignalFunc([]model.PricingCatalogCandidate(nil), nil)
	loading, failed := ui.NewSignal(true), ui.NewSignal(false)
	retry := ui.NewSignal(0)
	label := d.T("usagePricingSearchPlaceholder")
	field := ui.SearchField(f.search).Placeholder(label).Label(label).Style(mono, s.Height(36), s.Radius(8))
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
	type lookup struct {
		term  string
		retry int
	}
	ui.Watch(func() lookup {
		return lookup{strings.TrimSpace(f.search.Get()), retry.Get()}
	}, func(q, _ lookup) {
		loading.Set(true)
		failed.Set(false)
		active := true
		cancel := ui.Current().After(180*time.Millisecond, func() {
			search := d.Svc.SearchPricingCatalog
			var found []model.PricingCatalogCandidate
			d.Load("usage.catalog", func() (err error) {
				found, err = search(q.term, 30)
				if err == nil && len(found) == 0 {
					if word, _, ok := strings.Cut(q.term, "-"); ok && word != "" {
						found, err = search(word, 30)
					}
				}
				return err
			}, func(err error) {
				if !active || d.edit.Peek() != e {
					return
				}
				loading.Set(false)
				failed.Set(err != nil)
				rows.Set(found)
			})
		})
		ui.OnCleanup(func() {
			active = false
			cancel()
		})
	})
	ui.Dynamic(func() {
		if loading.Get() {
			kit.Muted(d.T("commonLoading"))
			kit.Spacer()
			return
		}
		if failed.Get() {
			row(func() {
				kit.Muted(d.T("commonError"))
				ui.Button(d.T("commonRetry")).OnClick(func() { retry.Set(retry.Peek() + 1) })
			})
			kit.Spacer()
			return
		}
		if len(rows.Get()) == 0 {
			kit.Muted(d.T("usagePricingSearchEmpty"))
			kit.Spacer()
			return
		}
		d.priceList(rows.Get(), f)
	})
	row(func() {
		ui.Text(func() string {
			if f.alias.Get() == "" {
				return d.T("usagePricingUnitHint")
			}
			return d.T("usagePricingSelectedRef") + "  " + d.Mask(f.alias.Get())
		}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(kit.TitleColor)).TooltipTruncated()
		ui.Dynamic(func() {
			if loading.Get() || failed.Get() {
				return
			}
			alias := f.alias.Get()
			i := slices.IndexFunc(rows.Get(), func(c model.PricingCatalogCandidate) bool { return c.Key == alias })
			if i < 0 {
				return
			}
			item := rows.Get()[i]
			ui.Button(d.T("usagePricingCopyToCustom")).OnClick(func() {
				for j, raw := range candidateRates(item) {
					f.rates[j].Set(raw)
				}
				f.problem.Set("")
				f.mode.Set(customMode)
			})
		})
	})
}

func (d *dashboard) priceList(rows []model.PricingCatalogCandidate, f *priceDraft) {
	ui.List(rows, func(c model.PricingCatalogCandidate) string { return c.Key }, func(c model.PricingCatalogCandidate, _ ui.ListRow) {
		var summary []string
		for i, raw := range candidateRates(c) {
			if raw != "" {
				summary = append(summary, d.T(dimKeys[[...]int{0, 3, 1, 2, 4}[i]])+" $"+raw)
			}
		}
		rates := strings.Join(summary, " · ")
		ui.Column().Style(s.Padding(8, 12), s.Gap(2), mono, s.FontSize(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
			row(func() {
				ui.Text(d.Mask(c.Key)).Style(s.SingleLine(true), s.FontWeight(s.Semibold))
				if c.HasTiers {
					ui.Text(d.T("usagePricingHasTiersTag")).Style(s.FontSize(10), s.Padding(1, 6), s.Radius(4), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12)))
				}
				kit.Spacer()
				kit.Icon("check", 15).Style(s.TextColor(s.Palette.Accent)).Hidden(func() bool { return c.Key != f.alias.Get() })
			})
			ui.Text(rates).Style(s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(rates)
		})
	}).Select(f.alias).RowHeight(51).RowLabel(func(c model.PricingCatalogCandidate) string { return d.Mask(c.Key) }).
		Label(d.T("usagePricingModeAlias")).Style(s.Grow(1), s.MaxHeight(220), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.MinHeight(0)).OnChange(func() { f.problem.Set("") }).Scrollbars(false)
}
