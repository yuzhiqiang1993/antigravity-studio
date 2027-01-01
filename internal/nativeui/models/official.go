package models

import (
	"cmp"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
		ui.Row().Style(line, s.MinWidth(136), s.Basis(160), s.Grow(1)).Children(func() {
			mark := dot(color, 8)
			if loading {
				mark.Style(kit.PulseOpacity(.45, 1100*time.Millisecond, ui.CubicBezier(.42, 0, .58, 1)))
			}
			text := ui.Text(msg).Style(s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.When(color == s.Palette.Danger, s.TextColor(color))).Tooltip(msg)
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

func (v *screen) officialView() {
	// 模型、用量快照变化时，保留来源菜单的焦点、筛选词和滚动位置。
	source := ui.NewMemoFunc(func() catalogSource { return v.data.Get().source }, func(a, b catalogSource) bool { return reflect.DeepEqual(a, b) })
	refresh := func() {
		src := v.data.Peek().source
		if src.problem != "" {
			v.reload()
			return
		}
		v.syncCatalog(src.key, true, false)
	}
	bar := ui.Row().Style(subbar)
	size := v.BodySize(bar)
	labels := v.T("modelsTestConnection") + v.T("commonRefresh") + v.T("modelsOfficialHostLabel")
	fullWidth := 875 + 8*utf8.RuneCountInString(labels)
	compact := func() bool { return size.Get().Width < float32(fullWidth) }
	bar.Children(func() {
		ui.Dynamic(func() { v.officialStatus(v.data.Get()) })
		ui.Dynamic(func() {
			src := source.Get()
			ui.Row().Style(line, s.Gap(8), s.MinWidth(0), s.MaxWidth(s.Fill), s.When(compact, s.Grow(1), s.Basis(450))).Children(func() {
				v.hostPicker(src, compact)
				v.accountPicker(src, compact)
				ui.Dynamic(func() {
					testIcon, refreshIcon := "activity", "refresh-cw"
					if v.syncing.Get() {
						if v.testing.Get() {
							testIcon = "loader-circle"
						} else {
							refreshIcon = "loader-circle"
						}
					}
					test := func() { v.syncCatalog(src.key, true, true) }
					blocked := func() bool { return src.problem != "" || len(src.accounts) == 0 || v.changing() }
					if compact() {
						kit.IconButton(testIcon, v.T("modelsTestConnection"), test).Style(outline, s.Size(34)).Disabled(blocked)
						kit.IconButton(refreshIcon, v.T("modelsRefreshOfficial"), refresh).Style(tonal, s.Size(34)).Disabled(v.changing)
						return
					}
					action(testIcon, v.T("modelsTestConnection"), test).Style(outline, s.Height(34)).Disabled(blocked)
					action(refreshIcon, v.T("commonRefresh"), refresh).Style(tonal, s.Height(34)).Tooltip(v.T("modelsRefreshOfficial")).Disabled(v.changing)
				})
			})
		})
		ui.Dynamic(func() {
			d := v.data.Get()
			if d.developer && !v.Private {
				v.debugMenu(d)
			}
		})
	})
	ui.Dynamic(func() { v.officialGrid(v.data.Get(), refresh) })
}

func (v *screen) officialGrid(d *snapshot, refresh func()) {
	src := d.source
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
