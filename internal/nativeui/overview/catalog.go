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
	tiers                   kit.AccountTiers
	poolLabels              map[string]string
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
	value := &catalogState{}
	d.Load("catalog", func() error {
		cfg := svc.GetConfig()
		value.health = svc.GetUpstreamHealth()
		value.pinned = cfg.OfficialCatalogAccountID != ""
		value.manual = model.NormalizeCoreHostType(cfg.OfficialCatalogHost) != ""
		value.missing = value.pinned
		accounts := svc.GetAccounts()
		value.tiers = kit.IndexAccountTiers(accounts, svc.GetQuotas())
		value.poolLabels = make(map[string]string)
		for _, acc := range accounts {
			if acc.ID == cfg.OfficialCatalogAccountID {
				value.missing = false
			}
			email := strings.ToLower(strings.TrimSpace(acc.Profile.Email))
			if acc.Disabled {
				value.poolLabels[email] = "accountsDisabled"
			} else if slices.Contains(cfg.AccountPoolRelayConfig.ExcludedAccountIDs, acc.ID) {
				value.poolLabels[email] = "relayDialogStandbyExcluded"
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

func (d *dashboard) currentAccountLabel(addr string) string {
	label := d.account(addr)
	if c := d.catalog.Peek(); c != nil {
		if key := c.poolLabels[strings.ToLower(strings.TrimSpace(addr))]; key != "" {
			label += " · " + d.T(key)
		}
	}
	return label
}

func (d *dashboard) accountTiers() kit.AccountTiers {
	if catalog := d.catalog.Get(); catalog != nil {
		return catalog.tiers
	}
	return nil
}

func (d *dashboard) tierBadge(addr string) {
	kit.LogTierBadge(d.Page, func() string { return d.accountTiers().ForLog("", addr, "") })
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
		parts = append(parts, d.currentAccountLabel(h.CatalogAccountEmail))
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
	panel.Label(title).Style(kit.PopupPanelStyle(), s.Width(480), s.MaxWidth(func() s.Length { return s.Px(max(0, size.Get().Width-24)) }),
		s.MaxHeight(func() s.Length { return s.Px(max(180, size.Get().Height-82)) }), s.Padding(0), s.Gap(0), s.Radius(16), s.Overflow(s.Clip))
	query := ui.NewSignal("")
	filter := ui.NewSignal(0)
	closeDialog := func() { d.showCatalog.Set(false) }
	ui.Row().Style(s.Padding(12, 16), s.Gap(8), s.BorderWidth(0, 0, 1), s.BorderColor(s.Palette.Border), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.12))).Children(func() { kit.Icon("layers", 13).Style(s.TextColor(kit.TitleColor)) })
		ui.Text(title).Style(strong, s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold)).TooltipTruncated()
		ui.Dynamic(func() {
			if c := d.catalog.Get(); c != nil {
				ui.Text(d.catalogCount(c)).Hidden(func() bool { return size.Get().Width < 440 }).Style(badge(s.Palette.Accent), s.FontSize(10), s.Radius(10), s.SingleLine(true))
			}
		})
		busy := func() bool { return d.Busy("syncCatalog") }
		ui.ButtonBase().Style(button, s.Size(30), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.NoShrink(true)).Label(d.T("commonRefresh")).Tooltip(d.T("catalogHeaderRefreshTooltip")).Disabled(busy).OnClick(d.retryCatalog).Children(func() {
			ui.Show(busy, func() { kit.SpinIcon("refresh-cw", 15).Label(d.T("upstreamHealthRetrying")) }, func() { kit.Icon("refresh-cw", 15) })
		})
		kit.IconButton("x", d.T("commonClose"), closeDialog).Style(s.Size(30), s.NoShrink(true))
	})
	ui.Column().Style(s.Gap(8), s.Padding(10, 16, 6), s.NoShrink(true)).Children(func() {
		kit.Segmented(filter, d.T("catalogHeaderFilterAll"), d.T("catalogHeaderFilterOfficial"), d.T("catalogHeaderFilterCustom")).FillEqually().Label(d.T("activityFilterModel"))
		label := d.T("activityFilterModelSearch")
		ui.SearchField(query).Label(label).Placeholder(label).Style(s.Height(32), s.FontSize(12))
	})
	list := ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(386), s.Gap(8), s.Padding(4, 16, 12), s.MinHeight(0), kit.ChangeFade(filter.Get)).Children(func() {
		ui.Dynamic(func() {
			c := d.catalog.Get()
			if c == nil {
				kit.Muted(d.T("commonLoading"))
				return
			}
			d.catalogResults(c, filter.Get(), strings.ToLower(strings.TrimSpace(query.Get())))
		})
	})
	ui.Watch(filter.Get, func(int, int) { list.ScrollTo(0, 0) })
	ui.Watch(query.Get, func(string, string) { list.ScrollTo(0, 0) })
	ui.Row().Style(s.Gap(8), s.Padding(10, 16), s.Wrap(true), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border), s.NoShrink(true)).Children(func() {
		for _, item := range []struct{ key, route string }{{"upstreamHealthOpenNetwork", "network"}, {"navAccounts", "accounts"}, {"catalogHeaderManageModels", "models"}} {
			if item.route == "models" {
				kit.Spacer()
			}
			ui.ButtonBase().Label(d.T(item.key)).Style(button, s.Height(30), s.Padding(0, 6), s.Background(s.Transparent), s.BorderWidth(0), s.When(item.route == "models", activeButton)).OnClick(func() { closeDialog(); d.Navigate(item.route) }).Children(func() {
				ui.Text(d.T(item.key)).Style(s.SingleLine(true))
				if item.route == "models" {
					kit.Icon("arrow-right", 13)
				}
			})
		}
	})
}

func (d *dashboard) catalogResults(c *catalogState, filter int, query string) {
	if query == "" && filter != 2 {
		ui.Column().Style(node, s.Padding(8, 12), s.Gap(8)).Children(func() { d.catalogSource(c) })
	}
	matches := func(items []catalogEntry) []catalogEntry {
		if query == "" {
			return items
		}
		var found []catalogEntry
		for _, item := range items {
			text := d.display(item.name) + " " + d.display(strings.Join(item.variants, " / "))
			if !d.Private {
				text += " " + d.display(item.provider)
			}
			if strings.Contains(strings.ToLower(text), query) {
				found = append(found, item)
			}
		}
		return found
	}
	shown := false
	if filter != 2 {
		items := matches(c.official)
		if len(items) > 0 || query == "" {
			active := c.active
			if query != "" {
				active = 0
				for _, m := range items {
					if !m.disabled {
						active++
					}
				}
			}
			key := "catalogHeaderOfficialCount"
			if active != len(items) {
				key = "catalogHeaderOfficialCountWithDisabled"
			}
			d.modelList("catalogHeaderOfficialSection", d.T(key, "active", count(active), "disabled", count(len(items)-active)), items)
			if len(items) == 0 {
				kit.Muted(d.T("catalogHeaderEmptyModels"))
			}
			shown = true
		}
	}
	if filter != 1 {
		if items := matches(c.custom); len(items) > 0 {
			d.modelList("catalogHeaderCustomSection", d.T("catalogHeaderCustomCount", "count", count(len(items))), items)
			shown = true
		}
	}
	if !shown {
		ui.Text(d.T("providerNoModelsEmpty")).Role(ui.RoleStatus).Style(kit.MutedStyle, s.Padding(16), s.TextAlign(s.Center))
	}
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
		account = d.currentAccountLabel(h.CatalogAccountEmail)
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
		ui.Text(d.T(label)).Style(muted, s.FontSize(11), s.Width(90), s.MaxWidth(s.Percent(30))).TooltipTruncated()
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
			ui.Text(name).Style(strong, s.FontSize(12), s.Grow(1), s.MinWidth(0)).TooltipTruncated()
			if item.provider != "" && !d.Private {
				ui.Text(d.display(item.provider)).Style(muted, s.MaxWidth(s.Percent(35))).TooltipTruncated()
			}
			if variants := strings.Join(item.variants, " / "); variants != "" {
				ui.Text(d.display(variants)).Style(muted, s.MaxWidth(s.Percent(38))).TooltipTruncated()
			}
			if item.preferred {
				ui.Badge(d.T("catalogHeaderDefaultBadge"))
			}
			if item.disabled {
				ui.Badge(d.T("catalogHeaderDisabledBadge"))
			}
			if item.limit > 0 {
				ui.Text(kit.FormatCompactTokens(d.Lang, item.limit)).Style(kit.MutedStyle, s.FontFeatures("tnum")).Tooltip(kit.FormatTokenWithCompact(d.Lang, item.limit))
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
