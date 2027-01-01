package backup

import (
	"cmp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (w *workspace) preview(confirm bool) {
	status := w.status()
	if !status.Configured {
		w.target.Set(cmp.Or(status.Config.Backend, model.SyncBackendLocal))
		return
	}
	scope := status.Config.Scope
	if !scope.HasAnySelection() {
		w.Toast(w.T("backupNoScopeSelectedError"))
		return
	}
	w.invalidate()
	w.checking.Set(true)
	svc, revision := w.Svc, w.revision
	var plan service.DesktopSyncPreview
	w.Load("backup.preview", func() error {
		var err error
		plan, err = service.PreviewDesktopSync(svc, scope)
		return err
	}, func(err error) {
		w.checking.Set(false)
		if w.revision != revision {
			w.planError.Set(w.T("backupPreviewFailed", "error", w.T("commonRetry")))
			return
		}
		if err != nil {
			w.planError.Set(w.failure("backupPreviewFailed", err, status.Config.Username))
			return
		}
		w.plan.Set(&plan.SyncPreviewResult)
		if !scope.Accounts {
			w.tab.Set(1)
		} else if !scope.BYOK {
			w.tab.Set(0)
		}
		if confirm {
			w.review.Set(&plan)
		}
	})
}

func actionKey(action string) string {
	switch action {
	case model.SyncActionAddLocal:
		return "backupActionAddLocal"
	case model.SyncActionUpdateLocal:
		return "backupActionUpdateLocal"
	case model.SyncActionDeleteLocal:
		return "backupActionDeleteLocal"
	case model.SyncActionPushRemote:
		return "backupActionPushRemote"
	case model.SyncActionDeleteRemote:
		return "backupActionDeleteRemote"
	case model.SyncActionConflict:
		return "backupActionConflict"
	case model.SyncActionSkipped:
		return "backupActionSkipped"
	case model.SyncActionUpToDate:
		return "backupActionUpToDate"
	default:
		return "backupActionLocalReady"
	}
}

func statusBadge(text string, color s.Color) {
	ink, fill := statusColors(color)
	ui.Row().Style(s.MaxWidth(s.Fill), s.Gap(6), s.Padding(2, 8), s.Radius(99), s.BorderWidth(1), s.BorderColor(color.Alpha(.3)), s.Background(fill), s.TextColor(ink),
		s.FontWeight(s.Semibold), s.FontSize(11), s.LineHeight(1.5), feedback, s.Dynamic(func() s.Attr {
			if color != s.Palette.Selection {
				return s.Attr{}
			}
			c := kit.Colors()
			bg, edge := c.Lowest.Mix(c.Container, .76), c.Primary.Alpha(.3)
			if ui.Current().Theme().Dark {
				bg, edge = c.Card.Mix(c.Container, .55), kit.TitleColor().Alpha(.38)
			}
			return s.Of(s.Background(bg), s.BorderColor(edge), s.TextColor(c.OnContainer))
		})).Children(func() {
		if color == s.Palette.Selection {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(kit.TitleColor))
		} else {
			dot(8, color)
		}
		ui.Text(text).Style(s.MinWidth(0)).Tooltip(text)
	})
}

func (w *workspace) ready() {
	ui.Row().Style(s.Gap(6), secondary, s.MaxWidth(s.Fill)).Children(func() {
		dot(6, success)
		ui.Text(w.T("backupRowStateReady")).Style(s.MinWidth(0))
	})
}

func (w *workspace) actionLabel(action string) {
	color := s.Palette.Accent
	switch action {
	case "":
		w.ready()
		return
	case model.SyncActionUpToDate:
		kit.Muted(w.T(actionKey(action)))
		return
	case model.SyncActionPushRemote:
		color = s.Palette.Selection
	case model.SyncActionSkipped:
		color = s.Palette.TextMuted
	case model.SyncActionConflict:
		color = s.Palette.Danger
	case model.SyncActionDeleteLocal, model.SyncActionDeleteRemote:
		color = warningColor
	case model.SyncActionAddLocal:
		color = success
	}
	statusBadge(w.T(actionKey(action)), color)
}

func (w *workspace) browserLine(action string, review bool) {
	key := actionKey(action)
	switch action {
	case model.SyncActionDeleteLocal:
		key = "backupBrowserUnbindLocal"
	case model.SyncActionDeleteRemote:
		key = "backupBrowserUnbindRemote"
	}
	msg := w.T("backupBrowserToggle") + " · " + w.T(key)
	if review {
		msg += " · " + w.T("backupBrowserReview")
	}
	ui.Text(msg).Style(hintStyle, s.TextColor(variant), s.When(review || action == model.SyncActionConflict, s.TextColor(warningColor)))
}

func (w *workspace) actionCount(action string, n int) string {
	return w.T("backupActionCount", "action", w.T(actionKey(action)), "count", strconv.Itoa(n))
}

func (w *workspace) accountSummary(plan *model.SyncPreviewResult) string {
	if !plan.Scope.Accounts {
		return w.T("backupActionSkipped")
	}
	var parts []string
	for _, change := range []struct {
		action string
		count  int
	}{
		{model.SyncActionAddLocal, plan.AccountsAddedLocal},
		{model.SyncActionUpdateLocal, plan.AccountsUpdatedLocal},
		{model.SyncActionDeleteLocal, plan.AccountsDeletedLocal},
		{model.SyncActionPushRemote, plan.AccountsPushedRemote},
		{model.SyncActionDeleteRemote, plan.AccountsDeletedRemote},
	} {
		if change.count > 0 {
			parts = append(parts, w.actionCount(change.action, change.count))
		}
	}
	if plan.AccountMetaChanged {
		parts = append(parts, w.T("backupConfirmAccountMeta"))
	}
	return cmp.Or(strings.Join(parts, " · "), w.T("backupActionUpToDate"))
}

func (w *workspace) browserSummary(plan *model.SyncPreviewResult) string {
	return w.T("backupBrowserSummary", "pull", strconv.Itoa(plan.BrowsersPulled), "push", strconv.Itoa(plan.BrowsersPushed), "conflicts", strconv.Itoa(plan.BrowserConflicts))
}

func (w *workspace) summaryLine(label, value string) {
	ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
		ui.Text(w.T(label)).Style(secondary, s.MaxWidth(s.Percent(42)))
		ui.Text(value).Style(cell(1), fieldTitle, s.TextAlign(s.End))
	})
}

func (w *workspace) summary(plan *model.SyncPreviewResult) {
	key := "backupConfirmTargetEncrypted"
	if !plan.Encrypted {
		key = "backupConfirmTargetPlain"
	}
	browser := plan.Scope.Accounts && plan.Scope.IncludeAccountBrowser
	ui.Column().Style(formCard, s.Gap(8)).Children(func() {
		w.summaryLine("backupConfirmTarget", w.T(key, "name", w.targetName(plan.Backend, plan.TargetLabel)))
		if !w.Private && plan.RemoteMachineName != "" {
			source := w.T("backupSourceMachineSub", "machine", plan.RemoteMachineName)
			if plan.RemoteUpdatedAt > 0 {
				source += " · " + w.timestamp(plan.RemoteUpdatedAt)
			}
			ui.Text(source).Style(hintStyle, s.TextAlign(s.End))
		}
		accounts := w.accountSummary(plan)
		if plan.Scope.Accounts && plan.Scope.IncludesAccountCredentials() {
			accounts += " · " + w.T("backupSyncCredsToggle")
		}
		if plan.Scope.Accounts && plan.Scope.IncludeAccountProxy {
			accounts += " · " + w.T("backupSyncProxyToggle")
		}
		w.summaryLine("backupConfirmAccountsRow", accounts)
		if browser {
			w.summaryLine("backupBrowserToggle", w.browserSummary(plan))
		}
		if plan.Scope.PasswordBook {
			book := w.Mask(cmp.Or(plan.PasswordBook.Summary, w.T(actionKey(cmp.Or(plan.PasswordBook.Action, model.SyncActionUpToDate)))))
			if plan.Scope.IncludesPasswordSecrets() {
				book += " · " + w.T("backupPasswordSecretsToggle")
			}
			w.summaryLine("backupConfirmPasswordBookRow", book)
		}
		if plan.Scope.BrowserProfiles {
			w.summaryLine("backupConfirmBrowserProfilesRow", w.Mask(cmp.Or(plan.BrowserBundle.Summary, w.T(actionKey(cmp.Or(plan.BrowserBundle.Action, model.SyncActionUpToDate))))))
		}
		byok := w.T("backupActionSkipped")
		if plan.Scope.BYOK {
			byok = w.Mask(cmp.Or(plan.BYOK.Summary, w.T(actionKey(cmp.Or(plan.BYOK.Action, model.SyncActionUpToDate)))))
			if plan.BYOK.Conflict {
				byok = w.T("backupActionConflict")
			}
		}
		w.summaryLine("backupConfirmByokRow", byok)
		if plan.HasChanges {
			ui.Text(w.T("backupFooterEstimate", "size", bytesLabel(plan.EstimatedPayloadBytes))).Style(hintStyle, s.TextAlign(s.End))
		}
	})
	if !plan.Encrypted {
		warning(w.T("backupPlaintextWarning"))
	}
	if !plan.HasChanges && !plan.BYOK.Conflict && plan.BrowserConflicts == 0 {
		alert(w.T("backupConfirmNoChanges"), s.Palette.Accent)
	}
	if browser {
		hint := "backupBrowserHint"
		if plan.BrowsersPulled > 0 || plan.BrowserConflicts > 0 {
			hint = "backupBrowserRestoreHint"
		}
		alert(w.T(hint), s.Palette.Accent)
	}
}

func (w *workspace) conflictChoice(value *ui.Signal[string], title, detail, remote, local string) ui.Element {
	return ui.Column().Style(formCard, s.Background(warningFill), s.BorderColor(warningColor.Alpha(.30))).Children(func() {
		ui.Text(title).Style(fieldTitle, s.TextColor(warningInk))
		ui.Text(w.T(detail)).Style(hintStyle, s.TextColor(variant))
		ui.RadioGroup(func() {
			for _, choice := range []struct{ key, label string }{{model.SyncConflictUseRemote, remote}, {model.SyncConflictUseLocal, local}} {
				selected := func() bool { return value.Get() == choice.key }
				ui.RadioBase(value, choice.key).Label(w.T(choice.label)).Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(10), s.Radius(8), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border), feedback,
					s.Dynamic(func() s.Attr {
						c := kit.Colors()
						return s.Of(s.Background(c.Surface), s.Hover(s.BorderColor(c.Primary.Alpha(.6))), s.Pressed(s.Background(c.Low)), s.Checked(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer)))
					})).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted), s.When(selected, s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
						ui.Show(selected, func() { dot(8, s.Palette.Accent) })
					})
					ui.Text(w.T(choice.label)).Style(s.MinWidth(0), s.FontWeight(s.Medium), s.LineHeight(1.333))
				})
			}
		}).Label(title).Style(s.Gap(10))
	})
}

func (w *workspace) reviewDialog(preview *service.DesktopSyncPreview, panel ui.Element) {
	plan := &preview.SyncPreviewResult
	closeDialog := func() { w.review.Set(nil) }
	w.dialog(panel, "backupConfirmTitle", "backupConfirmSafetyValue", 600, func() { kit.Icon("refresh-cw", 18) }, closeDialog, w.busy)
	byok, browser, bookPass := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	needsBookPass := plan.Scope.PasswordBook && plan.PasswordBook.LocalLocked
	ui.Watch(func() bool { return w.Busy(syncKey) }, func(busy, was bool) {
		if was && !busy {
			closeDialog()
		}
	})
	var bookField, browserChoice, byokChoice ui.Element
	formBody(w.busy, func() {
		w.summary(plan)
		if needsBookPass {
			ui.Column().Style(formCard, s.Gap(6)).Children(func() {
				ui.Text(w.T("backupBookMasterLabel")).Style(fieldTitle)
				bookField = w.passwordInput(bookPass, "backupBookMasterLabel", func() string { return w.T("backupBookMasterPlaceholder") }, nil)
			})
		}
		if plan.BrowserConflicts > 0 {
			browserChoice = w.conflictChoice(browser, w.T("backupBrowserConflictTitle", "count", strconv.Itoa(plan.BrowserConflicts)), "backupBrowserConflictDesc", "backupBrowserUseRemote", "backupBrowserUseLocal")
		}
		if plan.BYOK.Conflict {
			byokChoice = w.conflictChoice(byok, w.T("backupConfirmConflictTitle"), "backupConfirmConflictDesc", "backupConfirmConflictUseRemote", "backupConfirmConflictUseLocal")
			// 两组冲突同时出现且窗口较矮时，露出下一组尚未解决的选项，保留当前键盘焦点。
			if plan.BrowserConflicts > 0 {
				ui.Watch(browser.Get, func(value, previous string) {
					if previous == "" && value != "" && byok.Peek() == "" {
						byokChoice.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
					}
				})
			}
		}
		w.reviewChanges(plan.Accounts)
		w.warnings(plan.Warnings, plan.BYOK.SkippedCredentialsFiles...)
	})
	pending := func() string {
		switch {
		case needsBookPass && strings.TrimSpace(bookPass.Get()) == "":
			return "backupBookMasterLabel"
		case plan.BrowserConflicts > 0 && browser.Get() == "":
			return "backupBrowserToggle"
		case plan.BYOK.Conflict && byok.Get() == "":
			return "backupConfirmByokRow"
		}
		return ""
	}
	disabled := func() bool { return w.busy() || pending() != "" || w.plan.Get() != plan }
	submit := func() {
		if disabled() {
			return
		}
		req := model.SyncExecuteRequest{Scope: plan.Scope, BYOKConflictResolution: byok.Peek(), BrowserConflictResolution: browser.Peek(), PasswordBookMaster: strings.TrimSpace(bookPass.Peek())}
		start := func() {
			if !disabled() && w.review.Peek() == preview {
				w.execute(req, preview)
			}
		}
		if plan.AccountsDeletedLocal+plan.AccountsDeletedRemote > 0 {
			target := w.targetName(plan.Backend, plan.TargetLabel)
			detail := w.T("backupConfirmTarget") + " · " + target + "\n" + w.accountSummary(plan) + "\n" + w.T("backupConfirmSafetyValue")
			w.ConfirmDanger(w.T("backupConfirmTitle"), detail, w.T("backupConfirmSubmit"), start)
			return
		}
		start()
	}
	footer(func() {
		ui.DynamicOn(pending, func(key string) {
			if key == "" {
				return
			}
			label := w.T(key) + " · " + w.T("backupActionConflict")
			if key == "backupBookMasterLabel" {
				label = w.T(key) + " · " + w.T("commonNotSet")
			}
			kit.DialogQuietButton(label, "circle-alert", func() {
				target := browserChoice
				switch key {
				case "backupBookMasterLabel":
					target = bookField
					bookField.Focus()
				case "backupConfirmByokRow":
					target = byokChoice
				}
				target.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true, Align: s.Center})
			}).Style(s.TextColor(kit.TitleColor), s.MarginRight(s.AutoMargin)).Disabled(w.busy)
		})
		kit.DialogOutlineButton(w.T("commonCancel"), "", closeDialog).Disabled(w.busy)
		busyButton(w.label(syncKey, "backupConfirmSubmit", "backupSyncing"), true, syncIcon, w.busy, submit).Style(kit.DialogPrimaryStyle).Disabled(disabled)
	})
}

// 删除、解绑和冲突在确认页列出具体账号，避免只看到汇总数量。
func (w *workspace) reviewChanges(items []model.SyncAccountDiffItem) {
	var affected []int
	for i, item := range items {
		if item.Action == model.SyncActionDeleteLocal || item.Action == model.SyncActionDeleteRemote ||
			item.BrowserAction == model.SyncActionDeleteLocal || item.BrowserAction == model.SyncActionDeleteRemote ||
			item.BrowserAction == model.SyncActionConflict {
			affected = append(affected, i)
		}
	}
	if len(affected) == 0 {
		return
	}
	ui.Text(w.T("backupColAction") + " · " + strconv.Itoa(len(affected))).Style(fieldTitle)
	ui.List(affected, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		item := items[i]
		ui.Row().Style(s.Gap(12), s.Padding(8, 4)).Children(func() {
			email := w.Mask(item.Email)
			ui.Text(email).Style(cell(1), s.SingleLine(true)).Tooltip(email)
			ui.Column().Style(cell(1)).Children(func() {
				if item.Action == model.SyncActionDeleteLocal || item.Action == model.SyncActionDeleteRemote {
					w.actionLabel(item.Action)
				}
				if item.BrowserAction != "" {
					w.browserLine(item.BrowserAction, item.BrowserNeedsConfirmation)
				}
			})
		})
	}).EstimatedRowHeight(46).RowLabel(func(i int) string { return w.Mask(items[i].Email) }).Label(w.T("backupColAction")).Style(s.Height(s.Length(min(180, 64*len(affected))))).Scrollbars(false)
}

func (w *workspace) execute(req model.SyncExecuteRequest, preview *service.DesktopSyncPreview) {
	// 确认后立刻作废可执行计划，原预览仅供展示，任务结束后再关闭。
	w.revision++
	w.plan.Set(nil)
	w.filter.Set(0)
	svc := w.Svc
	var result model.SyncExecuteResult
	w.write(syncKey, "backupSyncFailed", w.planError, func() error {
		var err error
		result, err = service.ExecuteDesktopSync(svc, req, *preview)
		return err
	}, func() {
		w.acceptStatus(result.Status)
		w.Toast(w.T("backupSyncSuccessNotice", "summary", cmp.Or(result.Status.LastSyncSummary, w.T("backupActionUpToDate"))))
	}, w.status().Config.Username, req.PasswordBookMaster)
}
