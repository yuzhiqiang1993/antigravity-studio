package backup

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 仅保留明细所需的投影，不将账号凭据、代理地址或完整服务商配置放入 UI 状态。
type assets struct {
	status    model.SyncTargetStatus
	accounts  []accountRow
	providers []providerRow
	strategy  string
	subagent  bool
}

type accountRow struct {
	index, rank                           int
	email, note, tags, tier               string
	action, browserAction, source         string
	active, missing, proxy, bound, review bool
}

func projectAssets(status model.SyncTargetStatus, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AppConfig) *assets {
	mode := cfg.SubagentModelPolicy.Mode
	data := &assets{status: status, providers: providerRows(cfg), strategy: cfg.AccountPoolRelayConfig.Strategy,
		subagent: mode != "" && mode != "default" && mode != model.SubagentModelModeOfficialDefault}
	data.accounts = accountRows(accounts, quotas, cfg.ExternalBrowser)
	return data
}

func accountRows(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, browser model.ExternalBrowserConfig) []accountRow {
	rows := make([]accountRow, 0, len(accounts))
	for i, acc := range accounts {
		row := accountRow{index: i, email: acc.Profile.Email, note: acc.Profile.Name, tags: strings.Join(acc.Tags, " · "),
			active: acc.IsActive, missing: !acc.HasRefreshToken, proxy: acc.ProxyConfig != nil && acc.ProxyConfig.Enabled}
		if acc.CustomNote != nil && *acc.CustomNote != "" {
			row.note = *acc.CustomNote
		}
		_, row.bound = browser.AccountBindings[acc.ID]
		var snapshot *model.AccountQuotaSnapshot
		if q, ok := quotas[acc.ID]; ok {
			snapshot = &q
		}
		row.tier, row.rank = tier(acc, snapshot)
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, compareAccount)
	return rows
}

func tier(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) (string, int) {
	switch model.ResolveBaseAccountTier(acc, snap) {
	case model.TierUltra:
		plan, _, _ := model.ResolveEffectivePlanTier(acc, snap)
		if plan == model.PlanTierUltra20x {
			return "accountsTierUltra20x", 0
		}
		return "accountsTierUltra5x", 1
	case model.TierEnterprise:
		return "accountsTierEnterprise", 2
	case model.TierPro:
		if snap.EffectiveAdvancedModelsCohort() {
			return "accountsTierPro", 3
		}
		if snap != nil && snap.ProChannelTier == model.ProChannelPromoGemini {
			return "accountsTierPro", 5
		}
		return "accountsTierPro", 4
	default:
		return "accountsTierFree", 6
	}
}

func compareAccount(a, b accountRow) int {
	if a.rank != b.rank {
		return cmp.Compare(a.rank, b.rank)
	}
	return strings.Compare(strings.ToLower(a.email), strings.ToLower(b.email))
}

// 仅解除浏览器绑定不意味着删除整个账号。
func primaryAction(account, browser string) string {
	if browser == model.SyncActionConflict {
		return browser
	}
	if account != model.SyncActionUpToDate || browser == "" {
		return account
	}
	switch browser {
	case model.SyncActionDeleteLocal:
		return model.SyncActionUpdateLocal
	case model.SyncActionDeleteRemote:
		return model.SyncActionPushRemote
	}
	return browser
}

func actionRank(action string) int {
	switch action {
	case model.SyncActionConflict:
		return 0
	case model.SyncActionAddLocal:
		return 1
	case model.SyncActionUpdateLocal:
		return 2
	case model.SyncActionPushRemote:
		return 3
	case model.SyncActionDeleteLocal, model.SyncActionDeleteRemote:
		return 4
	case model.SyncActionSkipped:
		return 5
	default:
		return 6
	}
}

func diffRows(local []accountRow, items []model.SyncAccountDiffItem) []accountRow {
	key := func(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
	lookup := make(map[string]accountRow, len(local))
	for _, row := range local {
		lookup[key(row.email)] = row
	}
	rows := make([]accountRow, 0, len(items))
	for i, item := range items {
		row := lookup[key(item.Email)]
		row.index, row.email = i, item.Email
		row.action = primaryAction(item.Action, item.BrowserAction)
		row.browserAction, row.review = item.BrowserAction, item.BrowserNeedsConfirmation
		if row.tier == "" {
			row.tier, row.rank = tier(model.AccountInfo{Profile: model.AccountProfile{Tier: item.Tier}}, nil)
		}
		if len(item.Tags) > 0 {
			row.tags = strings.Join(item.Tags, " · ")
		}
		if item.Action == model.SyncActionUpToDate && item.BrowserAction != "" {
			row.note = ""
		} else {
			row.note = cmp.Or(item.Detail, item.Name, row.note)
			if item.Detail == "" {
				row.source = item.SourceMachine
			}
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b accountRow) int {
		if order := cmp.Compare(actionRank(a.action), actionRank(b.action)); order != 0 {
			return order
		}
		return strings.Compare(strings.ToLower(a.email), strings.ToLower(b.email))
	})
	return rows
}

func (w *workspace) ledger() {
	rows := ui.NewMemoFunc(func() []accountRow {
		local := w.data.Get().accounts
		if plan := w.plan.Get(); plan != nil && plan.Scope.Accounts {
			return diffRows(local, plan.Accounts)
		}
		return local
	}, slices.Equal)
	preview := func() bool { p := w.plan.Get(); return p != nil && p.Scope.Accounts }
	ui.Row().Style(s.MinHeight(48), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Padding(0, 24), s.Wrap(true), s.GapX(10), s.When(func() bool { return ui.Current().Size().Get().Width < 870 }, s.Padding(0, 12)),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
		w.tabs()
		ui.Show(func() bool { return w.tab.Get() == 0 }, func() {
			ui.Show(preview, func() {
				ui.Dynamic(func() { w.filters(rows.Get()) })
			})
			ui.Show(func() bool { return len(rows.Get()) > 5 || w.query.Get() != "" }, w.search)
		})
	})
	ui.TabPanels(w.tab, func() {
		ui.Dynamic(func() {
			all := rows.Get()
			filtered := filterRows(all, w.query.Get(), w.filter.Get())
			if len(filtered) == 0 {
				w.emptyAccounts(len(all) == 0)
				return
			}
			scope := w.data.Get().status.Config.Scope
			diff := preview()
			w.columnLabels(diff)
			ui.List(filtered, func(row accountRow) int { return row.index }, func(row accountRow, _ ui.ListRow) {
				w.account(row, scope, diff)
			}).EstimatedRowHeight(59).RowLabel(func(row accountRow) string { return w.Mask(row.email) }).Label(w.T("backupTabAccounts")).Style(s.Grow(1), s.MinHeight(0)).Scrollbars(false)
		})
	}, w.byok)
}

func (w *workspace) tabs() {
	ui.Dynamic(func() {
		st := w.data.Get().status
		count := st.LocalAccountCount
		if p := w.plan.Get(); p != nil && p.Scope.Accounts {
			count = len(p.Accounts)
		}
		badge := strconv.Itoa(st.LocalProviderCount) + " · " + strconv.Itoa(routes(st.LocalVariantCount, st.LocalBindingCount))
		tabs := ui.TabsBase(w.tab)
		tabs.List.Label(w.T("backupRailScopeTitle")).Style(s.Gap(20), s.MaxWidth(s.Fill), s.MarginRight(s.AutoMargin)).Children(func() {
			for i, item := range []struct{ key, n string }{{"backupTabAccounts", strconv.Itoa(count)}, {"backupTabByok", badge}} {
				label := w.T(item.key)
				selected := func() bool { return w.tab.Get() == i }
				tabs.Tab().Label(label+"  "+item.n).Style(s.Gap(6), s.Height(47), s.MinWidth(0), s.Shrink(1), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.TextColor(s.Palette.Text)), s.Pressed(s.TextColor(s.Palette.Accent)), s.Checked(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)), feedback).Children(func() {
					ui.Text(label).Style(s.SingleLine(true)).Tooltip(label)
					ui.Text(item.n).Style(s.FontSize(12), s.TextColor(func() s.Color {
						if selected() {
							return kit.TitleColor()
						}
						return s.Palette.TextMuted
					}), feedback)
					ui.Show(selected, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Bottom(-1), s.Left(0), s.Right(0), s.Height(2), s.Radius(2, 2, 0, 0), s.Background(func() s.Color { return kit.Colors().Primary }))
					})
				})
			}
		})
	})
}

func (w *workspace) filters(all []accountRow) {
	changed := 0
	for _, row := range all {
		if row.changed() {
			changed++
		}
	}
	labels := []string{w.T("backupAccountsFilterAll") + " " + strconv.Itoa(len(all)), w.T("backupAccountsFilterChanges") + " " + strconv.Itoa(changed), w.T("backupAccountsFilterUpToDate") + " " + strconv.Itoa(len(all)-changed)}
	bar := kit.Segmented(w.filter, labels...)
	bar.Label(w.T("backupColAction")).Style(s.MaxWidth(s.Fill), s.MarginY(8), s.Height(26), s.Padding(2), s.Gap(0), s.Radius(8), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(low))
	for i, label := range labels {
		bar.Choice(i).Tooltip(label).Style(s.Shrink(1), s.MinWidth(0), s.Height(20), s.MinHeight(20), s.Radius(6), s.Padding(2, 8), s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted),
			s.Checked(s.TextColor(s.Palette.Text), s.Background(s.Transparent)), feedback, noMotion)
	}
}

func (w *workspace) search() {
	ui.Row().Style(s.Width(208), s.MaxWidth(s.Fill), s.MarginY(8)).Children(func() {
		ui.TextInput(w.query).Password(w.Private).Placeholder(w.T("backupAccountsSearchPlaceholder")).Label(w.T("backupAccountsSearchPlaceholder")).Style(inputStyle, s.Width(s.Fill), s.Height(30), s.Padding(0, 24, 0, 28), s.FontSize(12), s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.75)))
		kit.Icon("search", 13).IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(10), s.Top(8), s.TextColor(s.Palette.TextMuted))
		ui.Show(func() bool { return w.query.Get() != "" }, func() {
			ui.ButtonBase().Label(w.T("backupAccountsClearFilter")).OnClick(func() { w.query.Set("") }).Style(s.Position(s.Absolute), s.Top(7), s.Right(6), s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))).Children(func() { kit.Icon("x", 11) })
		})
	})
}

func (w *workspace) emptyAccounts(empty bool) {
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		if !empty {
			ui.Row().Style(s.Wrap(true), s.Justify(s.Center), s.Gap(10), s.Padding(64, 24)).Children(func() {
				kit.Muted(w.T("backupAccountsNoMatch"))
				textButton(w.T("backupAccountsClearFilter"), func() { w.query.Set(""); w.filter.Set(0) })
			})
			return
		}
		ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(80, 24), s.TextAlign(s.Center)).Children(func() {
			kit.Icon("users", 24).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(w.T("backupAccountsEmptyTitle")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Text(w.T("backupAccountsEmptyDesc")).Style(secondary, s.MaxWidth(448))
			textButton(w.T("navAccounts"), func() { w.Navigate("accounts") })
		})
	})
}

func (r accountRow) changed() bool { return actionRank(r.action) < 5 }

func filterRows(rows []accountRow, query string, filter int) []accountRow {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" && filter == 0 {
		return rows
	}
	var out []accountRow
	for _, r := range rows {
		if filter == 1 && !r.changed() || filter == 2 && r.changed() {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(r.email+"\n"+r.note+"\n"+r.tags), q) {
			out = append(out, r)
		}
	}
	return out
}

func cell(flex float32) s.Attr { return s.Of(s.Basis(0), s.Grow(flex), s.MinWidth(0), s.Gap(4)) }

func accountCell(width, compact, left, right float32) s.Attr {
	size := ui.Current().Size()
	return s.Of(s.Width(s.Percent(width)), s.MinWidth(0), s.Padding(10, right, 10, left),
		s.When(func() bool { return size.Get().Width < 870 }, s.Padding(10, right/2, 10, left/2), s.Width(s.Percent(compact))))
}

func (w *workspace) columnLabels(preview bool) {
	ui.Row().Style(sectionTitle, s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.65))).Children(func() {
		ui.Text(w.T("backupColAccount")).Style(accountCell(48, 45, 24, 12))
		ui.Text(w.T("backupColTierTags")).Style(accountCell(31, 28, 12, 12))
		key := "backupColState"
		if preview {
			key = "backupColAction"
		}
		ui.Text(w.T(key)).Style(accountCell(21, 27, 12, 24), s.TextAlign(s.End))
	})
}

func (w *workspace) account(r accountRow, scope model.SyncScopeConfig, preview bool) {
	ui.Row().Style(s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.48)), rowFeedback,
		s.Dynamic(func() s.Attr { return s.Hover(s.Background(low().Alpha(.75))) })).Children(func() {
		ui.Column().Style(accountCell(48, 45, 24, 12), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				email := w.Mask(r.email)
				ui.Text(email).Style(s.FontSize(13.5), s.LineHeight(1.5), s.SingleLine(true), s.FontWeight(s.Semibold)).Tooltip(email)
				if r.active {
					ui.Text(w.T("backupRowActiveBadge")).Style(s.Radius(4), s.FontSize(10.5), s.LineHeight(1), s.FontWeight(s.Semibold), s.Padding(2, 6), s.SingleLine(true), s.NoShrink(true), s.MaxWidth(s.Percent(48)),
						s.Background(func() s.Color { return kit.Colors().Container }), s.TextColor(func() s.Color { return kit.Colors().OnContainer })).Tooltip(w.T("backupRowActiveTooltip")).TooltipPlacement(ui.Placement{Side: ui.SideBottom})
				}
			})
			if r.browserAction != "" {
				w.browserLine(r.browserAction, r.review)
			} else if !preview && scope.Accounts && scope.IncludeAccountBrowser && !r.missing && r.bound {
				ui.Text(w.T("backupBrowserIncluded")).Style(s.FontSize(11), s.TextColor(kit.TitleColor))
			}
			note := r.note
			if r.source != "" {
				note = w.T("backupSourceMachineSub", "machine", r.source)
			}
			if note != "" {
				if w.Private {
					note = w.T("backupRowPrivacyNoteHidden")
				}
				ui.Text(note).Style(secondary, s.SingleLine(true)).Tooltip(note)
			}
		})
		ui.Row().Style(accountCell(31, 28, 12, 12), s.Gap(8)).Children(func() {
			if r.tier != "" {
				w.tierBadge(r)
			}
			if !w.Private && r.tags != "" {
				tags := strings.Split(r.tags, " · ")
				label := r.tags
				if len(tags) > 2 {
					label = strings.Join(tags[:2], " · ") + " +" + strconv.Itoa(len(tags)-2)
				}
				ui.Text(label).Style(secondary, s.SingleLine(true)).Tooltip(r.tags)
			}
		})
		ui.Row().Style(accountCell(21, 27, 12, 24), secondary, s.Justify(s.End), s.TextAlign(s.End)).Children(func() {
			switch {
			case preview:
				w.actionLabel(r.action)
			case r.missing:
				ui.Text(w.T("backupRowStateSkip")).Style(s.TextColor(warningInk), s.FontWeight(s.Medium), s.MinWidth(0))
			case !scope.Accounts:
				kit.Muted(w.T("backupActionSkipped"))
			case r.proxy && scope.IncludeAccountProxy:
				ui.Text(w.T("backupRowProxyWillSync")).Style(s.TextColor(kit.TitleColor), s.MinWidth(0))
			case r.proxy:
				ui.Text(w.T("backupRowProxyLocalOnly")).Style(s.MinWidth(0))
			default:
				w.ready()
			}
		})
	})
}
