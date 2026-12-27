package overview

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type catalogState struct {
	health                  model.UpstreamHealthStatus
	official, custom        []catalogEntry
	tiers                   map[string]string
	active                  int
	pinned, manual, missing bool
}
type catalogEntry struct {
	name, provider      string
	variants            []string
	limit               int64
	disabled, preferred bool
}

func (d *dashboard) loadCatalog() {
	svc := d.Svc
	value := &catalogState{tiers: make(map[string]string)}
	d.Load("catalog", func() error {
		cfg := svc.GetConfig()
		value.health = svc.GetUpstreamHealth()
		value.pinned = cfg.OfficialCatalogAccountID != ""
		value.manual = model.NormalizeCoreHostType(cfg.OfficialCatalogHost) != ""
		value.missing = value.pinned
		quotas := svc.GetQuotas()
		for _, acc := range svc.GetAccounts() {
			if acc.ID == cfg.OfficialCatalogAccountID {
				value.missing = false
			}
			if addr := strings.ToLower(strings.TrimSpace(acc.Profile.Email)); addr != "" {
				var snap *model.AccountQuotaSnapshot
				if q, ok := quotas[acc.ID]; ok {
					snap = &q
				}
				value.tiers[addr] = accountBadge(acc, snap)
			}
		}
		value.official = officialModels(svc.GetOfficialCatalog(), cfg.DisabledOfficialCatalogModelIDs)
		for _, item := range value.official {
			if !item.disabled {
				value.active++
			}
		}
		value.custom = enabledCustom(cfg)
		return nil
	}, func(err error) {
		if err != nil {
			d.Error(safeError(err))
			return
		}
		d.catalog.Set(value)
	})
}

func officialModels(snapshot model.OfficialCatalogSnapshot, disabled []string) []catalogEntry {
	groups := map[string]int{}
	var out []catalogEntry
	models := slices.Clone(snapshot.Models)
	hasRoles := slices.ContainsFunc(models, func(m model.OfficialCatalogModel) bool { return len(m.Roles) > 0 })
	slices.SortStableFunc(models, func(a, b model.OfficialCatalogModel) int {
		if a.AgentSortOrder != nil && b.AgentSortOrder == nil {
			return -1
		}
		if b.AgentSortOrder != nil && a.AgentSortOrder == nil {
			return 1
		}
		return cmp.Or(cmp.Compare(millis(a.AgentSortOrder), millis(b.AgentSortOrder)), strings.Compare(a.CatalogModelID, b.CatalogModelID))
	})
	for _, m := range models {
		if m.IsDeprecated || hasRoles && (!m.IsRecommended || !slices.Contains(m.Roles, model.ModelRoleAgent)) {
			continue
		}
		name := cmp.Or(strings.TrimSpace(m.DisplayName), m.CatalogModelID)
		base, variant := model.SplitModelName(name)
		if model.StripDisplayLevelSuffix(name) == name && !model.ContainsTrimmedFold([]string{variant}, "mid", "extra", "extra low", "tiered", "standard", "direct", "disabled") {
			base, variant = name, ""
		}
		key := base + "\x00" + officialFamily(m)
		i, ok := groups[key]
		if !ok {
			i = len(out)
			groups[key] = i
			limit := cmp.Or(millis(m.ContextWindow), millis(m.InputTokenLimit))
			if m.EffectiveContextProfile != nil && m.EffectiveContextProfile.WorkingLimit > 0 {
				limit = m.EffectiveContextProfile.WorkingLimit
			}
			out = append(out, catalogEntry{name: base, limit: limit})
		}
		item := &out[i]
		item.disabled = item.disabled || slices.Contains(disabled, m.CatalogModelID)
		if variant != "" && !slices.Contains(item.variants, variant) {
			item.variants = append(item.variants, variant)
		}
		if id := snapshot.DefaultAgentModelID; id != "" && (strings.EqualFold(id, m.CatalogModelID) || strings.EqualFold(id, m.RuntimeModelID)) {
			item.preferred = true
		}
	}
	return out
}

func officialFamily(m model.OfficialCatalogModel) string {
	vendor := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(m.ProviderVendor)), "model_provider_")
	for _, raw := range []string{m.CanonicalModelID, m.ProviderModelID, m.CatalogModelID, m.RuntimeModelID} {
		id := strings.ToLower(model.NormalizeModelID(raw))
		id, _, _ = strings.Cut(id, "[")
		if id == "" || model.IsShortPlaceholderModelID(id) || strings.HasPrefix(id, "model_placeholder_") {
			continue
		}
		if _, tail, found := strings.Cut(id, "/models/"); found {
			id = tail
		}
		parts := strings.FieldsFunc(id, func(r rune) bool { return strings.ContainsRune("-_/. ", r) })
		if len(parts) > 0 {
			return vendor + "/" + parts[0]
		}
	}
	return vendor
}

func enabledCustom(cfg model.AppConfig) []catalogEntry {
	providers := make(map[string]string)
	for _, p := range cfg.Providers {
		if p.Enabled && p.ID != "" {
			providers[p.ID] = cmp.Or(p.Name, p.ID)
		}
	}
	bindings := make(map[string]bool)
	for _, v := range cfg.ModelRouteVariants {
		if v.Enabled && v.Kind != model.ModelVariantTiered && v.BindingID != nil {
			bindings[*v.BindingID] = true
		}
	}
	var out []catalogEntry
	for _, b := range cfg.ProviderModelBindings {
		provider, ok := providers[b.ProviderConfigID]
		if !ok || !b.Enabled || b.Source == "official" || len(cfg.ModelRouteVariants) > 0 && !bindings[b.BindingID] {
			continue
		}
		out = append(out, catalogEntry{name: b.EffectiveDisplayName(), provider: provider, limit: cmp.Or(millis(b.TokenLimits.ContextWindow), millis(b.TokenLimits.InputTokenLimit))})
	}
	return out
}

func (d *dashboard) tierBadge(addr string) {
	ui.Dynamic(func() {
		if catalog := d.catalog.Get(); catalog != nil {
			if tier := catalog.tiers[strings.ToLower(strings.TrimSpace(addr))]; tier != "" {
				d.drawTier(tier)
			}
		}
	})
}

func (d *dashboard) catalogLabel() string {
	if d.Busy("syncCatalog") {
		return d.T("upstreamHealthRetrying")
	}
	c := d.catalog.Get()
	if c == nil {
		return d.T("commonLoading")
	}
	h := c.health
	if h.Status == "" {
		return d.T("sidebarNetworkStatusUnknown")
	}
	if h.Status != model.UpstreamStatusHealthy {
		if h.Kind == model.UpstreamHealthCatalogIncomplete {
			return d.T("upstreamHealthPillCatalogIssue")
		}
		return d.T("upstreamHealthPillNodeIssue")
	}
	if c.missing {
		return d.T("catalogHeaderPillAccountMissing")
	}
	var parts []string
	if name := d.catalogHost(c); name != "" {
		parts = append(parts, name)
	}
	if h.CatalogAccountEmail != "" {
		parts = append(parts, d.account(h.CatalogAccountEmail))
	}
	return strings.Join(append(parts, d.catalogCount(c)), "  ·  ")
}

func (d *dashboard) catalogHost(c *catalogState) string {
	return d.hostShortName(model.NormalizeCoreHostType(c.health.CatalogHost))
}

func (d *dashboard) hostShortName(k string) string {
	if k == "" {
		return ""
	}
	return d.T(map[string]string{"app": "modelsOfficialHostAppShort", "extension": "modelsOfficialHostExtensionShort", "ide": "modelsOfficialHostIdeShort", "cli": "modelsOfficialHostCliShort"}[k])
}

func (d *dashboard) catalogCount(c *catalogState) string {
	h := c.health
	label := d.T("catalogHeaderPillCount", "count", count(c.active))
	if c.active == 0 && len(c.custom) == 0 {
		return d.T("catalogHeaderPillNoModels")
	}
	if len(c.custom) > 0 {
		label = d.T("catalogHeaderPillCountWithCustom", "official", count(c.active), "custom", count(len(c.custom)))
	}
	if h.FromDiskCache {
		return d.T("catalogHeaderPillCachedPrefix", "count", label)
	}
	return label
}

func (d *dashboard) healthIssue(kind model.UpstreamHealthKind, observed, expected int) {
	title, desc := "upstreamHealthTitleUnreachable", "upstreamHealthDescUnreachable"
	switch kind {
	case model.UpstreamHealthLocationUnsupported:
		title, desc = "upstreamHealthTitleLocation", "upstreamHealthDescLocation"
	case model.UpstreamHealthProxyIntercepted:
		title, desc = "upstreamHealthTitleIntercepted", "upstreamHealthDescIntercepted"
	case model.UpstreamHealthCatalogIncomplete:
		title, desc = "upstreamHealthTitleIncomplete", "upstreamHealthDescIncomplete"
		if expected > 0 {
			desc = "upstreamHealthDescIncompleteCount"
		}
	}
	ui.Text(d.T(title)).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
	kit.Muted(d.T(desc, "observed", count(observed), "expected", count(expected)))
}

func (d *dashboard) catalogDialog(panel ui.Element) {
	title := d.T("catalogHeaderPopoverTitle")
	size := ui.Current().Size()
	panel.Label(title).Style(kit.PopoverMotion(), s.Width(func() s.Length { return s.Px(min(468, max(280, size.Get().Width-32))) }), s.MaxHeight(func() s.Length { return s.Px(max(220, size.Get().Height-96)) }), s.Padding(0), s.Gap(0), s.Radius(16), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(func() s.Color { return kit.Colors().High }), s.Shadow(s.BoxShadow{Y: 20, Blur: 50, Spread: -14, Color: s.RGBA(15, 23, 42, .22)}, s.BoxShadow{Y: 4, Blur: 16, Spread: -4, Color: s.RGBA(15, 23, 42, .08)}))
	filter := ui.NewSignal(0)
	closeDialog := func() { d.showCatalog.Set(false) }
	ui.Row().Style(s.Padding(12, 16), s.Gap(8), s.BorderWidth(0, 0, 1), s.BorderColor(s.Palette.Border), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.12))).Children(func() { kit.Icon("layers", 13).Style(s.TextColor(kit.TitleColor)) })
		ui.Text(title).Style(strong, s.Grow(1), s.FontWeight(s.Bold))
		ui.Dynamic(func() {
			if c := d.catalog.Get(); c != nil {
				ui.Text(d.catalogCount(c)).Style(badge(s.Palette.Accent), s.FontSize(10), s.Radius(10), s.SingleLine(true))
			}
		})
		ui.ButtonBase().Style(button, s.FontSize(11), s.Height(28), s.Gap(4), s.Padding(0, 8), s.Background(s.Transparent), s.BorderWidth(0)).Tooltip(d.T("catalogHeaderRefreshTooltip")).Disabled(func() bool { return d.Busy("syncCatalog") }).OnClick(d.retryCatalog).Children(func() {
			ui.Show(func() bool { return d.Busy("syncCatalog") }, func() { kit.Spinner().Style(s.Width(12), s.Height(12)); ui.Text(d.T("upstreamHealthRetrying")) }, func() { kit.Icon("refresh-cw", 12); ui.Text(d.T("commonRefresh")) })
		})
		kit.IconButton("x", d.T("commonClose"), closeDialog).Style(s.Width(24), s.Height(24))
	})
	ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(func() s.Length { return s.Px(min(438, max(120, size.Get().Height-230))) }), s.Gap(10), s.Padding(12, 16), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			c := d.catalog.Get()
			if c == nil {
				kit.Muted(d.T("commonLoading"))
				return
			}
			ui.Column().Style(node, s.Padding(8, 12), s.Gap(8)).Children(func() { d.catalogSource(c) })
		})
		kit.Segmented(filter, d.T("catalogHeaderFilterAll"), d.T("catalogHeaderFilterOfficial"), d.T("catalogHeaderFilterCustom")).FillEqually().Label(d.T("activityFilterModel"))
		ui.Column().Style(s.Gap(10), kit.ChangeFade(filter.Get)).Children(func() {
			ui.Dynamic(func() {
				c := d.catalog.Get()
				if c == nil {
					return
				}
				if filter.Get() != 2 {
					key := "catalogHeaderOfficialCount"
					if c.active != len(c.official) {
						key = "catalogHeaderOfficialCountWithDisabled"
					}
					d.modelList("catalogHeaderOfficialSection", d.T(key, "active", count(c.active), "disabled", count(len(c.official)-c.active)), c.official)
					if len(c.official) == 0 {
						kit.Muted(d.T("catalogHeaderEmptyModels"))
					}
				}
				if filter.Get() != 1 {
					d.modelList("catalogHeaderCustomSection", d.T("catalogHeaderCustomCount", "count", count(len(c.custom))), c.custom)
				}
			})
		})
	})
	ui.Row().Style(s.Gap(8), s.Padding(10, 16), s.Wrap(true), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border), s.NoShrink(true)).Children(func() {
		for _, item := range []struct{ key, route string }{{"upstreamHealthOpenNetwork", "network"}, {"navAccounts", "accounts"}, {"catalogHeaderManageModels", "models"}} {
			if item.route == "models" {
				kit.Spacer()
			}
			ui.ButtonBase().Style(button, s.Height(26), s.Padding(0, 4), s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(kit.TitleColor)).OnClick(func() { closeDialog(); d.Navigate(item.route) }).Children(func() {
				ui.Text(d.T(item.key)).Style(s.SingleLine(true))
				if item.route == "models" {
					kit.Icon("arrow-right", 13)
				}
			})
		}
	})
}

func (d *dashboard) catalogSource(c *catalogState) {
	h := c.health
	if h.Status == "" {
		kit.Muted(d.T("sidebarNetworkStatusUnknown"))
	} else if h.Status != model.UpstreamStatusHealthy {
		d.healthIssue(h.Kind, h.ObservedModelCount, h.ExpectedModelCount)
	}
	if key := model.NormalizeCoreHostType(h.CatalogHost); key != "" {
		ui.DynamicOn(func() string { return d.hosts.Get()[key].Version }, func(ver string) {
			name := hostName(key)
			if ver != "" {
				name += "  v" + strings.TrimPrefix(d.display(ver), "v")
			}
			if c.manual {
				name += "  ·  " + d.T("catalogHeaderSourceManual")
			}
			d.catalogField("catalogHeaderSourceHostLabel", name, "")
		})
	}
	account := d.T("catalogHeaderEmptyNotLoggedIn")
	if c.missing {
		account = d.T("catalogHeaderEmptyMissingAccount")
	} else if h.CatalogAccountEmail != "" {
		account = d.account(h.CatalogAccountEmail)
		if c.pinned {
			account += "  ·  " + d.T("catalogHeaderAccountFixed")
		} else if _, ok := c.tiers[strings.ToLower(h.CatalogAccountEmail)]; !ok {
			account += "  ·  " + d.T("modelsOfficialAccountNotImported")
		}
	}
	d.catalogField("catalogHeaderSourceAccountLabel", account, h.CatalogAccountEmail)
	switch {
	case h.FromDiskCache:
		kit.Muted(d.T("catalogHeaderFooterDiskCache"))
	case h.CatalogLastOnlineSyncAt > 0:
		kit.Muted(d.T("catalogHeaderFooterSyncedAt", "time", time.UnixMilli(h.CatalogLastOnlineSyncAt).Format("2006-01-02 15:04")))
	default:
		kit.Muted(d.T("catalogHeaderFooterWaiting"))
	}
}

func (d *dashboard) catalogField(label, value, addr string) {
	ui.Row().Style(s.Gap(7), s.FontSize(12)).Children(func() {
		if label == "catalogHeaderSourceHostLabel" {
			kit.Icon("monitor", 12)
		} else {
			kit.Icon("circle-user-round", 12)
		}
		ui.Text(d.T(label)).Style(muted, s.FontSize(11), s.Width(66)).Tooltip(d.T(label))
		ui.Text(value).Style(strong, s.FontSize(12), s.MinWidth(0)).Tooltip(value)
		if addr != "" {
			d.tierBadge(addr)
		}
	})
}

func (d *dashboard) modelList(key, summary string, items []catalogEntry) {
	ui.Divider()
	kit.Toolbar(func() { ui.Text(d.T(key)).Style(strong, s.FontSize(12)); kit.Spacer(); kit.Muted(summary) })
	for _, item := range items {
		ui.Row().Style(s.Gap(6), s.MinHeight(24)).Children(func() {
			name := d.display(item.name)
			ui.Text(name).Style(strong, s.FontSize(12), s.Grow(1)).Tooltip(name)
			if item.provider != "" && !d.Private {
				ui.Text(d.display(item.provider)).Style(muted, s.MaxWidth(170))
			}
			if variants := strings.Join(item.variants, " / "); variants != "" {
				ui.Text(d.display(variants)).Style(muted, s.MaxWidth(208)).Tooltip(d.display(variants))
			}
			if item.preferred {
				ui.Badge(d.T("catalogHeaderDefaultBadge"))
			}
			if item.disabled {
				ui.Badge(d.T("catalogHeaderDisabledBadge"))
			}
			if item.limit > 0 {
				kit.Muted(tokens(item.limit))
			}
		})
	}
}

func (d *dashboard) retryCatalog() {
	svc := d.Svc
	var status model.UpstreamHealthStatus
	d.Do("syncCatalog", func() error { status = svc.RetryUpstreamSync(); return nil }, func() {
		d.loadCatalog()
		if status.Status != model.UpstreamStatusHealthy {
			d.Toast(d.T("upstreamHealthStillIssueNotice"))
		} else if status.CatalogLastOnlineSyncAt > 0 && !status.FromDiskCache {
			d.Toast(d.T("catalogHeaderSyncedNotice"))
		} else {
			d.Toast(d.T("catalogHeaderFooterWaiting"))
		}
	})
}

// 只读已有账号和本地额度快照，套餐判定与账号页共用 model 的规则。
func accountBadge(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) string {
	if acc.Profile.Tier == "" && snap == nil {
		return ""
	}
	switch tier := model.ResolveBaseAccountTier(acc, snap); tier {
	case model.TierUltra:
		plan, _, _ := model.ResolveEffectivePlanTier(acc, snap)
		return plan
	case model.TierPro:
		if snap != nil && snap.EffectiveAdvancedModelsCohort() {
			return "advanced"
		}
		if snap != nil && snap.ProChannelTier == model.ProChannelPromoGemini {
			return model.ProChannelPromoGemini
		}
		return tier
	default:
		return tier
	}
}

func (d *dashboard) drawTier(tier string) {
	key, fg, border, from, to := "accountsTierPro", "#3730a3", "#6366f1", "#f6f8ff", "#ced9ff"
	dark := ui.Current().Theme().Dark
	if dark {
		fg, border, from, to = "#c7d2fe", "#818cf8", "#434887", "#292565"
	}
	switch tier {
	case model.TierEnterprise:
		key, fg, border, from, to = "accountsTierEnterprise", "#075985", "#0284c7", "#f2faff", "#cbe8fa"
		if dark {
			fg, border, from, to = "#bae6fd", "#38bdf8", "#164e63", "#0c4a6e"
		}
	case model.TierUltra, model.PlanTierUltra5x:
		key, fg, border, from, to = "accountsTierUltra5x", "#fde68a", "#d9a441", "#181411", "#422f15"
	case model.PlanTierUltra20x:
		key, fg, border, from, to = "accountsTierUltra20x", "#f5d0fe", "#c084fc", "#130b24", "#6d28d9"
	case model.TierFree:
		key, fg, border, from, to = "accountsTierFree", "#526071", "#94a3b8", "#eaeef4", "#f8fafc"
		if dark {
			fg, from, to = "#94a3b8", "#090e1a", "#1e293b"
		}
	case "advanced":
		fg, border, from, to = "#714708", "#b47c1c", "#fffdf5", "#ecc978"
		if dark {
			fg, border, from, to = "#fde08d", "#f5bc4c", "#614927", "#47300e"
		}
	case model.ProChannelPromoGemini:
		fg, border, from, to = "#243b53", "#647d98", "#f8fafc", "#d5e0eb"
		if dark {
			fg, from, to = "#e2e8f0", "#475569", "#334155"
		}
	}
	ui.Text(d.T(key)).Style(line, s.FontSize(10), s.FontWeight(s.Semibold), s.Radius(4), s.Padding(1, 6), s.BorderWidth(1), s.TextColor(s.Hex(fg)), s.BorderColor(s.Hex(border).Alpha(.55)), ui.GradientFill(ui.LinearGradient{Angle: 135, From: s.Hex(from), To: s.Hex(to)}), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, .12)}))
}
