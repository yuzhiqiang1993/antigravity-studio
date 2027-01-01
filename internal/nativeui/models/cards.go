package models

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type card struct {
	name, vendor, id, availability    string
	subtitle, brandID, api            string
	ids, levels, roles                []string
	vision, tools, reasoning, enabled bool
	binding                           *model.ProviderModelBinding
	target                            policyTarget
	working                           int64
}

var effort = regexp.MustCompile(`(?i)^(.+?)\s*\(\s*(x-?high|extra(?:\s+high|\s+low)?|high|medium|mid|low|minimal|thinking|max|tiered|standard|direct|adaptive|auto|default|off|disabled)\s*\)$`)
var shortID = regexp.MustCompile(`^m\d+$`)

func family(m model.OfficialCatalogModel) string {
	vendor := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(m.ProviderVendor)), "model_provider_")
	for _, raw := range []string{m.CanonicalModelID, m.ProviderModelID, m.CatalogModelID, m.RuntimeModelID} {
		id, _, _ := strings.Cut(model.NormalizeModelID(strings.ToLower(raw)), "[")
		if id == "" || shortID.MatchString(id) || strings.HasPrefix(id, "model_placeholder_") {
			continue
		}
		if _, tail, ok := strings.Cut(id, "/models/"); ok {
			id = tail
		}
		parts := strings.FieldsFunc(id, func(r rune) bool { return strings.ContainsRune("-_/. ", r) })
		if len(parts) > 0 {
			return vendor + "|" + parts[0]
		}
	}
	return vendor
}

func levelOrder(label string) int {
	switch strings.ToLower(label) {
	case "x-high", "xhigh", "extra", "extra high":
		return 0
	case "high":
		return 1
	case "mid", "medium":
		return 2
	case "low":
		return 3
	case "minimal", "extra low":
		return 4
	case "thinking":
		return 5
	case "max":
		return 6
	case "off", "disabled":
		return 8
	}
	return 7
}

func congestion(quotas map[string]model.AccountQuotaSnapshot) map[string]string {
	states := make(map[string]string)
	for _, q := range quotas {
		if q.IsError || q.IsForbidden {
			continue
		}
		for id, raw := range q.ModelAvailabilities {
			key, state := strings.ToLower(strings.TrimSpace(id)), strings.ToUpper(strings.TrimSpace(raw))
			if key != "" && (states[key] == "" || state == model.ModelAvailabilityCongested || state == model.ModelAvailabilityHighTraffic && states[key] != model.ModelAvailabilityCongested) {
				states[key] = state
			}
		}
	}
	return states
}

func officialCards(items []model.OfficialCatalogModel, cfg model.AppConfig, quotas map[string]model.AccountQuotaSnapshot) []*card {
	roles := slices.ContainsFunc(items, func(m model.OfficialCatalogModel) bool { return len(m.Roles) > 0 })
	order := func(m model.OfficialCatalogModel) int64 {
		if m.AgentSortOrder != nil {
			return *m.AgentSortOrder
		}
		return math.MaxInt64
	}
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b model.OfficialCatalogModel) int {
		return cmp.Or(cmp.Compare(order(a), order(b)), strings.Compare(a.CatalogModelID, b.CatalogModelID))
	})
	index := make(map[string]*card)
	var out []*card
	states := congestion(quotas)
	for _, m := range items {
		if m.IsDeprecated || m.CatalogModelID == "" || roles && (!m.IsRecommended || !slices.Contains(m.Roles, model.ModelRoleAgent)) {
			continue
		}
		name, label := cmp.Or(strings.TrimSpace(m.DisplayName), m.CatalogModelID), "Default"
		if m.SupportsReasoning {
			label = "Thinking"
		}
		if match := effort.FindStringSubmatch(name); match != nil {
			name, label = strings.TrimSpace(match[1]), match[2]
		}
		key := name + "\x00" + family(m)
		c := index[key]
		if c == nil {
			c = &card{name: name, id: m.CatalogModelID, vendor: m.ProviderVendor,
				subtitle: cmp.Or(m.CanonicalModelID, m.ProviderModelID), brandID: cmp.Or(m.CanonicalModelID, m.ProviderModelID, m.RuntimeModelID, m.CatalogModelID), api: m.CatalogAPIProvider, roles: m.Roles, vision: m.SupportsVision, tools: m.SupportsTools, enabled: true,
				target: policyTarget{kind: model.CompressionTargetOfficialCatalog, id: m.CatalogModelID, name: name,
					capacity: firstLimit(m.ContextWindow, m.InputTokenLimit, m.MaxTokens), output: firstLimit(m.OutputTokenLimit)},
			}
			if profile := m.EffectiveContextProfile; profile != nil {
				c.working = profile.WorkingLimit
			}
			index[key] = c
			out = append(out, c)
		}
		c.ids = append(c.ids, m.CatalogModelID)
		c.levels = append(c.levels, label)
		c.enabled = c.enabled && !slices.Contains(cfg.DisabledOfficialCatalogModelIDs, m.CatalogModelID)
		c.reasoning = c.reasoning || m.SupportsReasoning || label != "Default"
		if c.target.defaults == nil {
			c.target.defaults = m.CompressionPolicy
		}
		for _, id := range []string{m.CatalogModelID, m.RuntimeModelID, m.ProviderModelID, m.CanonicalModelID} {
			state := states[strings.ToLower(strings.TrimSpace(id))]
			if state == model.ModelAvailabilityCongested || state == model.ModelAvailabilityHighTraffic && c.availability != model.ModelAvailabilityCongested {
				c.availability = state
			}
		}
	}
	for _, c := range out {
		slices.SortStableFunc(c.levels, func(a, b string) int { return cmp.Compare(levelOrder(a), levelOrder(b)) })
		c.levels = slices.Compact(c.levels)
		c.target.assign(c.ids, cfg.CompressionPolicyAssignments)
	}
	return out
}

func firstLimit(values ...*int64) int64 {
	for _, v := range values {
		if v != nil && *v > 0 {
			return *v
		}
	}
	return 0
}

func bindingCard(b *model.ProviderModelBinding, policies []model.ModelCompressionPolicyAssignment) *card {
	cap, lim := b.Capabilities, b.TokenLimits
	c := &card{name: b.EffectiveDisplayName(), id: b.ProviderModelID, subtitle: b.ProviderModelID, brandID: cmp.Or(model.StringOrEmpty(b.CanonicalModelID), b.ProviderModelID), vendor: b.ProviderVendor, binding: b, roles: cap.Roles, enabled: b.Enabled,
		tools: cap.Tools, vision: slices.Contains(cap.InputModalities, "image"), reasoning: hasReasoning(cap.Reasoning),
		target: policyTarget{kind: model.CompressionTargetProviderBinding, id: b.BindingID, name: b.EffectiveDisplayName(),
			capacity: firstLimit(lim.ContextWindow, lim.InputTokenLimit), output: firstLimit(lim.OutputTokenLimit), current: b.CompressionPolicy},
	}
	c.target.assign([]string{b.BindingID}, policies)
	policy := c.target.current
	if policy == nil {
		policy = new(c.target.base())
	}
	if policy.Enabled {
		effective := policy
		if c.target.capacity > 0 {
			effective = model.ResolveEffectiveCompressionPolicy(policy, &c.target.capacity, lim.OutputTokenLimit)
		}
		if effective != nil {
			c.working = effective.MaxTokenLimit
		}
	}
	levels, _ := model.ParseReasoningMappings(cap.Reasoning.Levels)
	for _, level := range reasoningLevels {
		if _, ok := levels[level]; ok {
			c.levels = append(c.levels, level)
		}
	}
	return c
}

func (v *screen) grid(cards []*card, set *probeSet) {
	filtered := func() []*card {
		q := strings.ToLower(strings.TrimSpace(v.query.Get()))
		if q == "" {
			return cards
		}
		var result []*card
		for _, c := range cards {
			if strings.Contains(strings.ToLower(c.name+" "+c.subtitle+" "+c.id+" "+c.vendor+" "+strings.Join(c.ids, " ")), q) {
				result = append(result, c)
			}
		}
		return result
	}
	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(36, 16)).Children(func() {
			kit.Icon("layers", 36).Style(dim)
			kit.Heading(v.T("providerNoModelsEmpty"))
			ui.Text(func() string { return v.T("providerNoModelsFound", "query", v.Mask(v.query.Get())) }).Style(kit.MutedStyle, s.MaxLines(2)).TooltipTruncated()
			ui.Show(func() bool { return v.query.Get() != "" }, func() { kit.DialogOutlineButton(v.T("commonClearInput"), "x", func() { v.query.Set("") }) })
		})
	})
	grid := ui.GridView(filtered, func(c *card) string { return c.key() }, func(c *card, row ui.ListRow) {
		row.Element().Style(s.Padding(0), s.Overflow(s.Visible))
		v.cardView(c, set)
	}).
		CellSize(286, 205).ItemLabel(func(c *card) string { return c.name }).Label(v.T("modelsTitle")).Style(fill, s.MinHeight(0), s.Gap(12), s.Padding(2, 0, 8, 0))
	grid.Scrollbars(false)
	ui.Watch(v.query.Get, func(string, string) { grid.ScrollTo(0, s.Start) })
}

func (c *card) key() string {
	if c.binding != nil {
		return c.binding.BindingID
	}
	return c.id
}

var openAIModel = regexp.MustCompile(`\bo[13]\b`)

func (c *card) brand() (func(), string, s.Color) {
	name := strings.ToLower(c.name + " " + c.brandID)
	vendor := strings.ToLower(c.vendor + " " + c.api)
	switch {
	case strings.Contains(name, "gemini"):
		vendor = "gemini"
	case strings.Contains(name, "claude"), strings.Contains(name, "sonnet"), strings.Contains(name, "opus"), strings.Contains(name, "haiku"):
		vendor = "claude"
	case strings.Contains(name, "gpt"), openAIModel.MatchString(name):
		vendor = "openai"
	case strings.Contains(name, "deepseek"):
		vendor = "deepseek"
	case strings.Contains(name, "qwen"):
		vendor = "qwen"
	}
	switch {
	case strings.Contains(vendor, "google"), strings.Contains(vendor, "gemini"), strings.Contains(vendor, "vertex"):
		return func() { kit.Icon("sparkles", 19) }, "Google DeepMind", s.LightDark(s.Hex("#4338CA"), s.Hex("#818CF8"))
	case strings.Contains(vendor, "anthropic"), strings.Contains(vendor, "claude"):
		return func() { kit.Icon("brain", 19) }, "Anthropic", s.LightDark(s.Hex("#C2410C"), s.Hex("#FB923C"))
	case strings.Contains(vendor, "openai") && !strings.Contains(vendor, "compatible"):
		return func() { kit.Icon("boxes", 19) }, "OpenAI", s.LightDark(s.Hex("#1A764C"), s.Hex("#5CC693"))
	case strings.Contains(vendor, "deepseek"):
		return func() { kit.Icon("terminal", 19) }, "DeepSeek", s.LightDark(s.Hex("#0369A1"), s.Hex("#38BDF8"))
	case strings.Contains(vendor, "qwen"), strings.Contains(vendor, "alibaba"):
		return func() { kit.Icon("cloud", 19) }, "Alibaba Cloud", s.LightDark(s.Hex("#7C3AED"), s.Hex("#C084FC"))
	}
	return func() { kit.Icon("server", 19) }, "", s.LightDark(s.Hex("#2563EB"), s.Hex("#60A5FA"))
}

func (v *screen) cardView(c *card, set *probeSet) {
	icon, brand, tint := c.brand()
	// 外层固定 Group 承接命中，避免卡片自身悬停上移在底边触发 hover 往复振荡。
	ui.Box().Group().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		wrap := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.Padding(14, 12), s.Radius(16), s.BorderWidth(1), ease200)
		if c.enabled {
			wrap.Style(s.Background(func() s.Color { return kit.Colors().Surface }), s.BorderColor(s.Palette.Border.Alpha(.78)),
				s.GroupHover(s.Y(-2), s.BorderColor(tint.Alpha(.42)), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Spread: -10, Color: s.RGBA(15, 23, 42, .12)})))
		} else {
			wrap.Style(s.Background(func() s.Color { return kit.Colors().Low }), s.BorderColor(s.Palette.Border.Alpha(.50)), s.TextColor(s.Palette.TextMuted))
			tint = s.Palette.TextMuted
		}
		wrap.Children(func() {
			ui.Row().Style(line, s.Height(38), s.Gap(10)).Children(func() {
				ui.Box().Style(center, s.Width(34), s.Height(34), s.Radius(10), s.Background(tint.Alpha(.12)),
					s.TextColor(tint), s.When(!c.enabled, s.Opacity(.5))).Tooltip(cmp.Or(brand, v.T("modelsCustomModel"))).Children(icon)
				ui.Column().Style(fill, s.Gap(2)).Children(func() {
					ui.Text(c.name).Style(s.FontSize(14.5), s.LineHeight(1.375), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(c.name)
					subtitle := c.subtitle
					if subtitle == c.name {
						subtitle = ""
					}
					ui.Text(subtitle).Style(s.Height(16), s.Font("monospace"), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
				})
				ui.Row().Style(line, s.Gap(6), s.AlignSelf(s.Start), s.Padding(2, 0, 0, 0)).Children(func() {
					v.toggle(c.enabled, func() { v.toggleCard(c) })
					label := v.T("accountsMoreActionsTooltip")
					ui.ButtonBase().Label(label).Tooltip(label).Style(ghost, s.Size(30)).PopoverMenuButton(func(m *ui.Menu) { v.cardMenu(m, c, set) }, kit.MenuOptions(176, 360, true)).Children(func() { kit.Icon("ellipsis-vertical", 15) })
				})
			})
			ui.Column().Style(s.Gap(10)).Children(func() { v.specRow(c); v.meter(c) })
			ui.Row().Style(line,
				s.Margin(s.AutoMargin, 0, 0, 0), s.Gap(4), s.Justify(s.SpaceBetween), s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(s.Palette.Border.Alpha(.42)), s.Padding(10, 0, 0, 0), s.MinHeight(35)).Children(func() {
				if set != nil {
					v.probeButtons(set, *c.binding)
				} else {
					v.officialFooter(c)
				}
			})
		})
	})
}

func (v *screen) specRow(c *card) {
	ui.Row().Style(line, s.Gap(4), s.Height(22), s.Overflow(s.Clip)).Children(func() {
		spec := tokenLabel(c.target.capacity)
		if c.target.capacity <= 0 {
			spec = v.T("commonNotSet")
		}
		if c.target.output > 0 {
			spec += "/" + tokenLabel(c.target.output)
		}
		micro := s.Of(ghost, s.Height(22), s.Gap(2), s.Padding(0, 2), s.FontSize(11), s.FontWeight(s.Medium))
		ui.ButtonBase().Label(v.T("modelsSpecsShort")).Tooltip(v.T("modelsLabelValue", "label", v.T("modelsSpecsShort"), "value", spec)).Style(micro).OnClick(func() { v.specs(c) }).Children(func() { ui.Text(spec).Style(s.Font("monospace"), s.SingleLine(true)) })
		item := func(icon, text, tip string, click func()) {
			ui.Text("·").Style(s.TextColor(s.Palette.Border), s.FontSize(10))
			ui.ButtonBase().Style(micro, s.NoShrink(false), s.MinWidth(0)).Label(text).Tooltip(tip).OnClick(click).Children(func() { kit.Icon(icon, 12); ui.Text(text).Style(s.SingleLine(true)) })
		}
		if c.vision {
			item("image", v.T("modelsVision"), v.T("modelsVision"), func() { v.capability(c, false) })
		}
		if c.reasoning || len(c.levels) > 0 {
			levels := cmp.Or(v.levelList(c), v.T("modelsReasoning"))
			item("brain", levels, v.T("modelsLabelValue", "label", v.T("modelsReasoning"), "value", levels), func() { v.capability(c, true) })
		}
	})
}

type meterID string

func (v *screen) meter(c *card) {
	t := c.target
	limit, label, custom := c.working, tokenLabel(c.working), false
	if c.binding == nil {
		limit = cmp.Or(c.working, t.capacity)
		label = v.T("modelsOfficialDefault")
		if t.current != nil {
			limit = t.current.MaxTokenLimit
			label = tokenLabel(limit)
			custom = true
		} else if t.defaults != nil && t.defaults.MaxTokenLimit > 0 {
			limit = t.defaults.MaxTokenLimit
			label += " · " + tokenLabel(limit)
		}
	} else if p := t.current; p != nil {
		base := t.base()
		custom = p.MaxTokenLimit != base.MaxTokenLimit || p.MaxOutputTokens != base.MaxOutputTokens || p.Enabled != base.Enabled
	}
	if label == "—" {
		label = v.T("commonNotSet")
	}
	description := label
	if c.binding == nil && !custom {
		description = v.T("modelsOfficialDefault") + " · " + tokenLabel(limit)
	}
	ui.ButtonBase().Group().Label(description).Tooltip(v.T("modelsCompressionPolicyLabel")).OnClick(func() { v.policy.Set(&c.target) }).
		Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(6), s.Height(46), s.Padding(8, 10), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Transparent),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.44) }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.30))), s.Pressed(s.Scale(.99)), feedback).Children(func() {
		ui.Row().Style(line, s.Gap(5), s.Height(18)).Children(func() {
			ui.Text(v.T("modelsContextLimitLabel")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(11.5), s.SingleLine(true)).TooltipTruncated()
			ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.SingleLine(true), s.When(custom || c.binding != nil || t.defaults != nil, s.Font("monospace"))).TooltipTruncated()
			if custom {
				ui.Text(v.T("modelsContextCustomBadge")).Style(activeBadge, s.Height(18), s.Padding(0, 6),
					s.SingleLine(true), s.When(!c.enabled, s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.Border.Alpha(.2))))
			}
			if v.isPendingRestart(c) {
				ui.Row().Style(chip, tone(s.Palette.Warning), s.Height(18), s.Padding(0, 5), s.Gap(3), s.FontSize(10), s.NoShrink(true)).
					Tooltip(v.T("modelsRestartPendingTooltip")).Children(func() {
					kit.Icon("rotate-cw", 9)
					ui.Text(v.T("modelsRestartPendingBadge")).Style(s.SingleLine(true))
				})
			}
			kit.Spacer()
			kit.Icon("pencil", 11).Style(s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Accent)), feedback)
		})
		ui.Row().Style(s.Height(4), s.Radius(99), s.Overflow(s.Clip), s.Background(func() s.Color { p := ui.Current().Theme(); return p.Accent.Alpha(.09).Over(p.Text.Alpha(.09)) })).Children(func() {
			if t.capacity <= 0 || limit <= 0 {
				return
			}
			pct := max(6, min(100, math.Round(100*float64(limit)/float64(t.capacity))))
			ui.Box().Style(s.Width(s.Percent(float32(pct))), s.Height(4), s.Radius(99), s.Dynamic(func() s.Attr {
				if !c.enabled {
					return s.Background(s.Palette.BorderStrong.Alpha(.52))
				}
				colors := kit.Colors()
				from, to := colors.Primary.Mix(colors.Secondary, .44), colors.Primary.Mix(colors.Tertiary, .44)
				if custom {
					from, to = colors.Primary, colors.Primary.Mix(colors.Tertiary, .54)
				}
				return ui.GradientFill(ui.LinearGradient{Angle: 90, From: from, To: to})
			}), ui.Animate(&ui.Transition{Match: meterID(c.key()), Size: true, Colors: true, Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: easeOut}}))
		})
	})
}

func (v *screen) officialFooter(c *card) {
	if c.enabled && (c.availability == model.ModelAvailabilityHighTraffic || c.availability == model.ModelAvailabilityCongested) {
		status, tip, color := "modelsOfficialStatusHighTraffic", "modelAvailabilityHighTrafficTooltip", s.Palette.Warning
		if c.availability == model.ModelAvailabilityCongested {
			status, tip, color = "modelsOfficialStatusCongested", "modelAvailabilityCongestedTooltip", s.Palette.Danger
		}
		ui.Row().Style(line, chip, tone(color)).Tooltip(v.T(tip)).Children(func() { kit.Icon("triangle-alert", 11); ui.Text(v.T(status)).Style(s.SingleLine(true)) })
	} else {
		status, color := "modelsOfficialStatusNormal", successDot
		if !c.enabled {
			status, color = "modelsOfficialStatusDisabled", s.Palette.BorderStrong
		}
		ui.Row().Style(line, s.Gap(6)).Children(func() {
			dot(color, 7)
			ui.Text(v.T(status)).Style(dim, s.FontSize(11.5), s.SingleLine(true)).TooltipTruncated()
		})
	}
	if c.enabled && c.tools {
		ui.ButtonBase().Style(ghost, s.NoShrink(false), s.Gap(4), s.FontSize(11.5), s.Height(24)).Tooltip(v.T("modelsTools")).OnClick(func() { v.specs(c) }).Children(func() {
			kit.Icon("wrench", 11)
			ui.Text(v.T("modelsOfficialToolsReady")).Style(s.SingleLine(true)).TooltipTruncated()
		})
	}
}

func (v *screen) cardMenu(m *ui.Menu, c *card, set *probeSet) {
	kit.StyleMenu(m)
	item := func(key, icon string) *ui.MenuItem {
		text := v.T(key)
		return m.Item(text).Content(func(ui.MenuItemContent) {
			ui.Row().Style(line).Children(func() {
				if icon == "loader-circle" {
					spinner(14)
				} else {
					kit.Icon(icon, 14)
				}
				ui.Text(text).Style(s.FontSize(12), s.SingleLine(true))
			})
		})
	}
	if set != nil {
		r := set.rows[c.binding.BindingID][ping].Get()
		pending := set.batch.Get() || r != nil && r.pending
		if pending {
			item("modelsTesting", "loader-circle").Disabled(true)
		} else {
			item("modelsTestConnection", "gauge").OnClick(func() { v.testBinding(set, *c.binding, ping, nil) })
		}
	}
	item("modelsSpecsDesc", "info").OnClick(func() { v.specs(c) })
	item("assistantCopyCheck", "copy").OnClick(func() {
		copyText(v.Page, v.T("assistantModelInspect", "model", v.modelHint(c.name)), v.T("assistantCheckCopied"))
	})
	item("modelsCompressionPolicy", "sliders-horizontal").OnClick(func() { v.policy.Set(&c.target) })
	if set == nil {
		return
	}
	b, p := *c.binding, set.provider
	item("modelsEditModel", "pencil").OnClick(func() { v.editSaved(p, b) })
	if b.ShowFast || b.CanOfferFast(p.Protocol) {
		item("modelsShowFast", "zap").Checked(b.ShowFast).Tooltip(v.T("modelsFastHint")).OnClick(func() { v.toggleFast(p, b) })
	}
	m.Separator()
	item("modelsDeleteModel", "trash-2").Danger().OnClick(func() {
		svc := v.Svc
		v.ConfirmDanger(v.T("modelsDeleteModelConfirmTitle"), v.T("modelsRemoveModelMessage", "name", c.name), v.T("modelsDeleteModel"), func() {
			v.Do(saveKey, func() error { return svc.DeleteSingleModel(b.BindingID) }, func() { v.Toast(v.T("modelsModelDeleted", "name", c.name)); v.reload() })
		})
	})
}

func (v *screen) toggleCard(c *card) {
	svc, enable, ids, b := v.Svc, !c.enabled, c.ids, c.binding
	v.Do(saveKey, func() error {
		if b != nil {
			return svc.ToggleCustomModel(b.BindingID)
		}
		return svc.ToggleOfficialModelGroup(ids, enable)
	}, func() { v.Toast(v.T(toggleMessage(enable), "name", c.name)); v.reload() })
}

func (v *screen) saveBinding(p model.Provider, before, next model.ProviderModelBinding, done func()) {
	svc := v.Svc
	v.saveModels(p, func() error {
		return service.SaveSingleProviderModelIfCurrent(svc, p.Protocol, before, next)
	}, done)
}
