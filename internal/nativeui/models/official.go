package models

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

type sourceKey struct{ host, account, preference, explicit string }
type catalogSource struct {
	key         sourceKey
	hosts       map[string]model.HostDetailedStatus
	accounts    []catalogAccount
	problem     string
	followEmail string
}
type catalogAccount struct {
	id, email, tier, badge string
	blocked                bool
}

func accountBadge(a model.AccountInfo, q model.AccountQuotaSnapshot) string {
	accountErr, quotaErr := model.StringOrEmpty(a.LastErrorMessage), model.StringOrEmpty(q.ErrorMessage)
	suspended := model.IsAccountSuspendedMessage(quotaErr)
	expired := a.Status == model.AccountStatusError && !a.IsSuspended() && model.IsCredentialFailureMessage(accountErr)
	if expired || a.Status == model.AccountStatusExpired || !suspended && model.IsCredentialFailureMessage(quotaErr) {
		return "accountsBadgeExpired"
	}
	if suspended {
		return "accountsBadgeSuspendedAccount"
	}
	reason := strings.ToUpper(q.IneligibleReason + " " + quotaErr)
	if q.IsForbidden || q.IneligibleReason != "" {
		for _, code := range []string{"UNSUPPORTED_LOCATION", "LOCATION_NOT_SUPPORTED", "LOCATION IS NOT SUPPORTED", "AVAILABLE IN YOUR LOCATION"} {
			if strings.Contains(reason, code) {
				return "accountsBadgeRegionUnsupported"
			}
		}
		for _, code := range []string{"SUBSCRIPTION_REQUIRED", "AGE_VERIFICATION_REQUIRED", "UNDER_AGE",
			"WORKSPACE_ADMIN_DISABLED", "ENTERPRISE_NOT_SUPPORTED", "INELIGIBLE_ACCOUNT",
			"ACCOUNT_NOT_ELIGIBLE", "CONSUMER_TERMS_NOT_ACCEPTED", "DOES NOT HAVE A VALID LICENSE"} {
			if strings.Contains(reason, code) {
				return "accountsBadgeNoLicense"
			}
		}
	}
	switch {
	case q.ValidationURL != "" || strings.Contains(reason, "VALIDATION_REQUIRED"):
		return "accountsBadgeRestricted"
	case (q.IsForbidden || q.IsError || a.Status == model.AccountStatusError) && a.IsSuspended():
		return "accountsBadgeSuspendedAccount"
	case !a.HasUsableCredential:
		return "accountsBadgeExpired"
	case q.IsForbidden && !strings.Contains(reason, "TIMEOUT") && !strings.Contains(reason, "CONNECTION REFUSED"):
		return "accountsBadgeRestricted"
	case q.IsError || q.IsForbidden || a.Status == model.AccountStatusError:
		return "accountsBadgeError"
	}
	return ""
}

func resolveSource(cfg model.AppConfig, hosts []model.HostDetailedStatus, emails map[string]string,
	accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) catalogSource {
	host := model.ResolveEffectiveOfficialCatalogHost(cfg.OfficialCatalogHost, hosts)
	preference := model.NormalizeOfficialCatalogHostPreference(cfg.OfficialCatalogHost)
	if len(hosts) == 0 && preference != model.OfficialCatalogHostAuto {
		host = preference
	}
	src := catalogSource{key: sourceKey{host: host, preference: preference, explicit: cfg.OfficialCatalogAccountID},
		hosts: make(map[string]model.HostDetailedStatus)}
	email, present := emails[model.HostEmailKey(host)]
	for _, h := range hosts {
		typ := model.NormalizeOfficialCatalogHostType(h.Type)
		if h.IsInstalled {
			src.hosts[typ] = h
		}
		if !present && typ == host && h.IsRunning {
			email = model.StringOrEmpty(h.ActiveEmail)
			present = true
		}
	}
	email = strings.TrimSpace(email)
	src.followEmail = email
	src.problem = "modelsOfficialAccountMissing"
	if src.key.explicit == "" {
		src.problem = "modelsOfficialAccountNotImported"
		if email == "" {
			src.problem = "modelsOfficialAccountNotLoggedIn"
		}
	}
	for _, a := range accounts {
		q, exists := quotas[a.ID]
		var snap *model.AccountQuotaSnapshot
		if exists {
			snap = &q
		}
		item := catalogAccount{id: a.ID, email: strings.TrimSpace(a.Profile.Email), tier: kit.ResolveAccountTierKey(a, snap)}
		item.badge = accountBadge(a, q)
		item.blocked = item.badge != "" && item.badge != "accountsBadgeError"
		if a.ID == src.key.explicit || (src.key.explicit == "" && email != "" && strings.EqualFold(item.email, email)) {
			src.key.account = a.ID
			src.problem = ""
			if item.blocked {
				src.problem = item.badge
			}
		}
		src.accounts = append(src.accounts, item)
	}
	score := func(a catalogAccount) int {
		n := kit.TierRank(a.tier)
		if a.blocked {
			return n + 20
		}
		if a.badge != "" {
			return n + 10
		}
		return n
	}
	slices.SortStableFunc(src.accounts, func(a, b catalogAccount) int { return cmp.Compare(score(a), score(b)) })
	return src
}

func (v *screen) syncCatalog(key sourceKey, force, test bool) {
	svc := v.Svc
	v.syncError.Set("")
	v.latency.Set("")
	v.testing.Set(test)
	v.syncing.Set(true)
	var elapsed time.Duration
	v.Load("models.catalog", func() error {
		if !force {
			return svc.EnsureOfficialCatalog()
		}
		start := time.Now()
		err := svc.SyncOfficialModels()
		elapsed = time.Since(start)
		return err
	}, func(err error) {
		if v.data.Peek().source.key != key {
			return
		}
		v.syncing.Set(false)
		v.testing.Set(false)
		if err != nil {
			msg := v.T("modelsOfficialTestUnknown")
			if !v.Private {
				msg = redact(err.Error())
			}
			v.syncError.Set(v.T("modelsOfficialSyncFailed", "error", msg))
			return
		}
		if test {
			v.latency.Set(v.T("modelsTestSuccess", "latency", duration(elapsed.Milliseconds())))
		} else if force {
			v.Toast(v.T("modelsOfficialSynced"))
		}
		v.reload()
	})
}

func (v *screen) changing() bool { return v.Busy("models.source") || v.syncing.Get() }

var sourceTrigger = s.Of(button, outline, s.Padding(0, 10), s.Gap(6), s.FontWeight(s.Medium), s.NoShrink(false))

func (v *screen) sourcePickers(src catalogSource) {
	v.hostPicker(src)
	v.accountPicker(src)
}

func (v *screen) hostPicker(src catalogSource) {
	k := src.key
	// 长短名都显式引用，避免文案检查把运行时拼出的完整名称当作死键。
	hostNames := map[string]struct{ full, short string }{
		model.HostTypeApp:       {"modelsOfficialHostApp", "modelsOfficialHostAppShort"},
		model.HostTypeCLI:       {"modelsOfficialHostCli", "modelsOfficialHostCliShort"},
		model.HostTypeExtension: {"modelsOfficialHostExtension", "modelsOfficialHostExtensionShort"},
		model.HostTypeIDE:       {"modelsOfficialHostIde", "modelsOfficialHostIdeShort"},
	}
	name := hostNames[k.host]
	hostName := v.T(cmp.Or(name.full, "modelsOfficialHostApp"))
	if k.preference == model.OfficialCatalogHostAuto && len(src.hosts) > 1 && name.short != "" {
		hostName = v.T("modelsOfficialHostAutoShort") + " · " + v.T(name.short)
	}
	host := v.T("modelsLabelValue", "label", v.T("modelsOfficialHostLabel"), "value", hostName)
	tip := v.T("modelsOfficialHostTooltip")
	trigger := ui.ButtonBase().Style(sourceTrigger, s.MaxWidth(240))
	if len(src.hosts) <= 1 && src.hosts[k.host].Version != "" {
		tip = v.T("modelsOfficialHostWithVersion", "hint", tip, "version", src.hosts[k.host].Version)
	}
	trigger.Label(v.T("modelsOfficialHostLabel")).Tooltip(tip).Children(func() {
		color := s.Palette.TextMuted.Alpha(.5)
		if src.hosts[k.host].IsRunning {
			color = successDot
		}
		dot(color, 8)
		ui.Text(host).Style(s.SingleLine(true)).TooltipTruncated()
		if len(src.hosts) > 1 {
			kit.Icon("chevron-down", 13)
		}
	})
	trigger.Disabled(v.changing).PopoverMenuButton(func(m *ui.Menu) {
		menuStyle(m)
		svc := v.Svc
		choose := func(h string) {
			if h != k.preference {
				v.Do("models.source", func() error { return svc.SetOfficialCatalogHost(h) }, v.reload)
			}
		}
		m.Item(v.T("modelsOfficialHostAuto")).Checked(k.preference == "auto").OnClick(func() { choose("auto") })
		for _, typ := range model.OfficialCatalogHostPriority() {
			h, found := src.hosts[typ]
			if !found {
				continue
			}
			state := v.T("modelsOfficialHostStopped")
			if h.IsRunning {
				state = v.T("modelsOfficialHostRunning")
			}
			label := v.T(hostNames[typ].full)
			if h.Version != "" {
				state = h.Version + " · " + state
			}
			m.Item(label).Subtitle(state).Checked(typ == k.preference).OnClick(func() { choose(typ) })
		}
	}, menuOptions(240, true))
}

func (v *screen) accountPicker(src catalogSource) {
	k := src.key
	account, tier, badge := v.T("modelsOfficialAccountFollowHost"), "", ""
	if k.explicit != "" {
		account = v.T("modelsOfficialAccountMissing")
	}
	for _, a := range src.accounts {
		if a.id == k.account {
			account, tier, badge = v.Mask(a.email), a.tier, a.badge
			break
		}
	}
	follow := k.explicit == "" && k.account != ""
	trigger := ui.ButtonBase().Style(sourceTrigger, s.Width(func() s.Length {
		limit := float32(310)
		if follow {
			limit = 360
		}
		return s.Px(min(limit, max(170, ui.Current().Size().Get().Width*.34)))
	}), s.MaxWidth(s.Fill))
	width := trigger.Size()
	trigger.Children(func() {
		if follow {
			ui.Text(v.T("modelsOfficialAccountFollowHost")).Style(activeBadge, s.FontSize(10.5), s.Padding(1, 5), s.Radius(5), s.MaxWidth(98), s.SingleLine(true)).TooltipTruncated()
		}
		ui.Text(account).Style(fill, s.FontSize(13), s.SingleLine(true)).TooltipTruncated()
		if badge != "" {
			ui.Text(v.T(badge)).Style(chip, tone(s.Palette.Warning), s.MaxWidth(95), s.SingleLine(true)).TooltipTruncated()
		}
		if tier != "" {
			kit.DrawTierBadge(v.Page, tier, true)
		}
		kit.Icon("chevron-down", 13)
	}).PopoverMenuButton(func(m *ui.Menu) {
		menuStyle(m)
		svc := v.Svc
		choose := func(id string) {
			if id != k.explicit {
				v.Do("models.source", func() error { return svc.SetOfficialCatalogAccount(id) }, v.reload)
			}
		}
		m.Style(s.MinWidth(max(288, int(width.Get().Width))))
		followItem := m.Item(v.T("modelsOfficialAccountFollowHost")).Checked(k.explicit == "").OnClick(func() { choose("") })
		if src.followEmail != "" {
			followItem.Subtitle(v.Mask(src.followEmail))
		}
		m.Separator()
		unavailable := 0
		for _, a := range src.accounts {
			if a.badge != "" {
				unavailable++
			}
		}
		for _, a := range src.accounts {
			if unavailable > 0 && a.badge != "" {
				m.Separator()
				m.Item(v.T("modelsOfficialAccountUnavailableSection", "count", decimal(int64(unavailable)))).Disabled(true)
				unavailable = 0
			}
			label := v.Mask(a.email)
			if a.badge != "" {
				label += " · " + v.T(a.badge)
			}
			item := m.Item(label).Checked(a.id == k.explicit).Disabled(a.blocked).OnClick(func() { choose(a.id) })
			if a.tier != "" {
				item.Content(func(ui.MenuItemContent) {
					ui.Row().Style(line, s.Width(s.Fill)).Children(func() {
						ui.Text(label).Style(fill, s.SingleLine(true)).TooltipTruncated()
						kit.DrawTierBadge(v.Page, a.tier, true)
					})
				})
			}
		}
	}, menuOptions(288, true)).Label(v.T("modelsOfficialAccountLabel")).Tooltip(v.T("modelsOfficialAccountTooltip")).Disabled(v.changing)
}

func (v *screen) officialStatus(d *snapshot) {
	src := d.source
	ui.Dynamic(func() {
		loading := v.changing()
		msg, color := v.T("modelsOfficialWaitingSync"), s.Palette.TextMuted
		failure := v.syncError.Get()
		if failure == "" && d.nodeIssue != "" {
			failure = v.T("modelsTestDiagnosisNetwork")
			if !v.Private {
				failure = v.T("modelsOfficialSyncFailed", "error", d.nodeIssue)
			}
		}
		switch {
		case loading:
			msg, color = v.T("modelsOfficialSyncing"), warningDot
		case failure != "":
			msg, color = failure, s.Palette.Danger
		case len(src.accounts) == 0 && len(d.groups) == 0:
			msg, color = v.T("modelsNoAccountTitle"), warningDot
		case src.problem != "":
			msg, color = v.T(src.problem), s.Palette.Danger
		case len(d.groups) > 0:
			msg, color = cmp.Or(v.latency.Get(), v.T("modelsOfficialSynced")), successDot
		}
		ui.Row().Style(line, s.MinWidth(148), s.Grow(1)).Children(func() {
			mark := dot(color, 8)
			if loading {
				mark.Style(kit.PulseOpacity(.45, 1100*time.Millisecond, ui.CubicBezier(.42, 0, .58, 1)))
			}
			text := ui.Text(msg).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.When(color == s.Palette.Danger, s.TextColor(color))).Tooltip(msg)
			if !loading && failure != "" {
				text.Label(v.T("activityDetailErrorSection")).Focusable().Role(ui.RoleButton).OnClick(func() {
					info := &details{title: v.T("modelsOfficialGroup"), body: msg}
					if src.problem == "" && len(src.accounts) > 0 {
						info.retry = func() {
							if v.data.Peek().source.key == src.key {
								v.syncCatalog(src.key, true, true)
							}
						}
					}
					v.details.Set(info)
				})
				action("wifi-off", v.T("modelsCheckNetwork"), func() { v.Navigate("network") }).Style(chip, tone(s.Palette.Warning))
			}
		})
	})
}

func (v *screen) officialView(d *snapshot) {
	src := d.source
	refresh := func() {
		if src.problem != "" {
			v.reload()
			return
		}
		v.syncCatalog(src.key, true, false)
	}
	ui.Row().Style(subbar).Children(func() {
		v.officialStatus(d)
		ui.Row().Style(line, s.Wrap(true), s.Gap(6), s.MaxWidth(s.Fill)).Children(func() {
			v.sourcePickers(src)
			ui.Dynamic(func() {
				testIcon, refreshIcon := "activity", "refresh-cw"
				if v.syncing.Get() {
					if v.testing.Get() {
						testIcon = "loader-circle"
					} else {
						refreshIcon = "loader-circle"
					}
				}
				action(testIcon, v.T("modelsTestConnection"), func() { v.syncCatalog(src.key, true, true) }).Style(tonal).Disabled(func() bool { return src.problem != "" || len(src.accounts) == 0 || v.changing() })
				action(refreshIcon, v.T("commonRefresh"), refresh).Style(tonal).Tooltip(v.T("modelsRefreshOfficial")).Disabled(v.changing)
			})
			if d.developer && !v.Private {
				v.debugMenu(d)
			}
		})
	})
	if len(d.groups) > 0 {
		v.grid(d.groups, nil)
		return
	}
	ui.DynamicOn(v.changing, func(loading bool) {
		if loading {
			v.skeleton()
			return
		}
		emptyPanel(func() {
			title, hint := "modelsNoOfficialDetected", "modelsNoOfficialHint"
			if len(src.accounts) == 0 {
				title, hint = "modelsNoAccountTitle", "modelsNoAccountHint"
				kit.Icon("circle-user-round", 44).Style(s.TextColor(s.Palette.Accent))
			} else {
				kit.Icon("layers", 44).Style(s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(v.T(title)).Style(s.FontWeight(s.Semibold), s.FontSize(16))
			kit.Muted(v.T(hint))
			ui.Row().Style(line, s.Wrap(true), s.Margin(4, 0, 0, 0)).Children(func() {
				accounts := func() { v.Navigate("accounts") }
				if len(src.accounts) == 0 {
					action("log-in", v.T("modelsGoToAccounts"), accounts).Style(primary)
					action("refresh-cw", v.T("commonRefresh"), refresh).Style(outline)
				} else {
					action("refresh-cw", v.T("modelsRefreshOfficial"), refresh).Style(primary)
					if src.problem != "" {
						action("log-in", v.T("modelsGoToAccounts"), accounts).Style(outline)
					}
				}
			})
		})
	})
}

func (v *screen) debugMenu(d *snapshot) {

	svc := v.Svc
	show := func(modified bool) {
		var text string
		title, fail := v.T("modelsRawJsonTitle"), v.T("modelsReadRawJsonFailed")
		if modified {
			title, fail = v.T("modelsModifiedJsonTitle"), v.T("modelsReadModifiedJsonFailed")
		}
		v.Load("models.json", func() error {
			if modified {
				text = svc.GetOfficialCatalogModified()
			} else {
				text = svc.GetOfficialCatalogRaw()
			}
			text = safeJSON(text, d.providers...)
			return nil
		}, func(err error) {
			if d.source.key != v.data.Peek().source.key || !v.data.Peek().developer {
				return
			}
			if err != nil || text == "" {
				v.Toast(fail)
				return
			}
			v.details.Set(&details{title: title, body: text, json: true})
		})
	}
	action("code-xml", v.T("modelsRawJson"), func() { show(false) }).Style(tonal).Disabled(v.changing)
	action("file-code-2", v.T("modelsModifiedJson"), func() { show(true) }).Style(tonal).Disabled(v.changing)
}
