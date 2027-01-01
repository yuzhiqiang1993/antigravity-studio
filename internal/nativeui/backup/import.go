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

type restoreForm struct {
	path, issue, bookPass *ui.Signal[string]
	password              archivePassword
	inspecting, needsPass *ui.Signal[bool]
	preview               *ui.Signal[*service.DesktopBackupPreview]
	scope                 scopeFields
	deletions             *ui.Signal[bool]
}

func newRestoreForm(saved bool) *restoreForm {
	return &restoreForm{
		path: ui.NewSignal(""), issue: ui.NewSignal(""), bookPass: ui.NewSignal(""),
		password: newArchivePassword(saved), inspecting: ui.NewSignal(false), needsPass: ui.NewSignal(false),
		preview: ui.NewSignal[*service.DesktopBackupPreview](nil), scope: newScope(model.SyncScopeConfig{}), deletions: ui.NewSignal(false),
	}
}

func (f *restoreForm) reset() {
	f.preview.Set(nil)
	f.issue.Set("")
	f.deletions.Set(false)
	f.scope.creds.Set(true)
	f.scope.proxy.Set(false)
	f.scope.browser.Set(false)
	f.scope.passwordBook.Set(false)
	f.scope.passwordSecrets.Set(true)
	f.scope.browserProfiles.Set(false)
}

func (w *workspace) importDialog(f *restoreForm, panel ui.Element) {
	saved := w.status().HasPassphrase
	busy := func() bool { return w.busy() || f.inspecting.Get() || w.Busy("backup.pick") }
	closeDialog := func() { w.importing.Set(nil) }
	w.dialog(panel, "backupImportTitle", "backupImportSubtitle", 600, func() { kit.Icon("file-key", 18) }, closeDialog, busy)
	formBody(busy, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(f.path).Password(w.Private).Placeholder(w.T("backupImportFilePlaceholder")).OnChange(f.changeFile).OnSubmit(func() {
				if !busy() && f.preview.Peek() == nil && !f.needsPass.Peek() && strings.TrimSpace(f.path.Peek()) != "" {
					w.inspect(f)
				}
			}).Label(w.T("backupImportFilePlaceholder")).Style(inputStyle, cell(1))
			button(w.T("backupImportPickFile"), false, folderIcon, func() { w.pickFile(f) }).Style(s.MaxWidth(s.Percent(60)))
		})
		w.pathHint(f.path)
		ui.DynamicOn(f.preview.Get, func(result *service.DesktopBackupPreview) {
			if result != nil {
				w.restoreOptions(f, &result.EncryptedBackupInspectResult)
				return
			}
			ui.Show(f.needsPass, func() {
				ui.Show(func() bool { return f.issue.Get() == "" }, func() { alert(w.T("backupImportNeedPassPrompt"), s.Palette.Accent) })
				w.passwordFields(f.password, saved, "backupImportUseVaultPass", "backupImportPassLabel", "backupImportPassPlaceholder")
			})
		})
	})
	formIssue(f.issue)
	label := func() string {
		switch {
		case w.Busy(importKey):
			return w.T("backupImporting")
		case f.inspecting.Get():
			return w.T("backupImportInspecting")
		case f.preview.Get() != nil:
			return w.T("backupImportSubmit")
		case f.needsPass.Get():
			return w.T("backupImportDecryptBtn")
		default:
			return w.T("backupImportInspectBtn")
		}
	}
	blocked := func() bool {
		if busy() || strings.TrimSpace(f.path.Get()) == "" {
			return true
		}
		if result := f.preview.Get(); result != nil {
			return !f.scope.hasAny() ||
				f.scope.passwordBook.Get() && (result.LocalPasswordBookLocked || w.status().LocalPasswordBookLocked) && strings.TrimSpace(f.bookPass.Get()) == ""
		}
		return f.needsPass.Get() && !f.password.vault.Get() && strings.TrimSpace(f.password.pass.Get()) == ""
	}
	w.actions(closeDialog, func() {
		if result := f.preview.Peek(); result != nil {
			w.confirmRestore(f, result)
		} else {
			w.inspect(f)
		}
	}, label, blocked, busy, nil)
}

func (f *restoreForm) changeFile() {
	f.reset()
	f.needsPass.Set(false)
	f.password.pass.Set("")
	f.bookPass.Set("")
}

func (w *workspace) pickFile(f *restoreForm) {
	svc, title := w.Svc, w.T("backupImportPickFile")
	var file string
	w.Do("backup.pick", func() error {
		var err error
		file, err = svc.PickEncryptedBackupFile(title)
		return err
	}, func() {
		if file == "" || w.importing.Peek() != f {
			return
		}
		f.changeFile()
		f.path.Set(file)
		w.inspect(f)
	})
}

func (w *workspace) inspect(f *restoreForm) {
	f.reset()
	f.inspecting.Set(true)
	pass, vault := f.password.value(true)
	req := model.EncryptedBackupInspectRequest{FilePath: strings.TrimSpace(f.path.Peek()), UseVaultPassphrase: vault, Passphrase: pass}
	svc, revision := w.Svc, w.revision
	var result service.DesktopBackupPreview
	w.Load("backup.inspect", func() error {
		var err error
		result, err = service.InspectDesktopBackup(svc, req)
		return err
	}, func(err error) {
		if w.importing.Peek() != f {
			return
		}
		f.inspecting.Set(false)
		if w.revision != revision {
			f.issue.Set(w.T("backupPreviewFailed", "error", w.T("commonRetry")))
			return
		}
		if err != nil {
			// 首次读到加密包再询问口令，文件读取或格式错误仍展示原有错误。
			if pass == "" && err.Error() == "请输入备份加密口令" {
				f.needsPass.Set(true)
				f.password.vault.Set(false)
				return
			}
			if vault && (strings.Contains(err.Error(), "口令") || strings.Contains(err.Error(), "密码")) {
				f.needsPass.Set(true)
				f.password.vault.Set(false)
			}
			f.issue.Set(w.failure("backupInspectFailed", err, pass))
			return
		}
		f.needsPass.Set(result.Encrypted)
		f.scope.accounts.Set(result.HasAccounts)
		f.scope.creds.Set(result.HasAccountCredentials)
		f.scope.passwordBook.Set(result.HasPasswordBook)
		f.scope.passwordSecrets.Set(result.HasPasswordSecrets)
		f.scope.browserProfiles.Set(result.HasBrowserBundle)
		f.scope.byok.Set(result.HasBYOK)
		f.preview.Set(&result)
	})
}

func (w *workspace) restoreOptions(f *restoreForm, result *model.EncryptedBackupInspectResult) {
	machine := cmp.Or(result.SourceMachine, "Studio")
	if w.Private {
		machine = "•••"
	}
	ui.Column().Style(formCard, s.Padding(12), s.Gap(8)).Children(func() {
		ui.Text(w.T("backupImportMeta", "machine", machine, "time", w.timestamp(result.CreatedAt), "size", bytesLabel(result.SizeBytes), "mode", w.encryptionLabel(result.Encrypted))).Style(hintStyle)
		w.restoreAccountOption(f, result)
		w.restoreExtraOptions(f, result)
		w.scopeWarning(f.scope)
	})
	w.warnings(result.Warnings, result.BYOK.SkippedCredentialsFiles...)
	if len(result.Accounts) > 0 {
		ui.Show(f.scope.accounts, func() { w.restoreDiffs(f, result.Accounts) })
	}
}

func (w *workspace) restoreAccountOption(f *restoreForm, result *model.EncryptedBackupInspectResult) {
	if !result.HasAccounts {
		return
	}
	checkbox(f.scope.accounts, w.restoreAccountsLabel(result)).OnChange(func() {
		if !f.scope.accounts.Peek() {
			f.deletions.Set(false)
			f.scope.proxy.Set(false)
			f.scope.browser.Set(false)
		}
	})
	ui.Show(f.scope.accounts, func() {
		ui.Column().Style(scopeDetails).Children(func() {
			if result.HasAccountCredentials {
				checkbox(f.scope.creds, w.T("backupImportIncludeCreds"))
			}
			if result.AccountsTombstoned > 0 {
				checkbox(f.deletions, w.T("backupImportApplyTombstones")+" · "+strconv.Itoa(result.AccountsTombstoned)).Style(s.TextColor(warningColor))
			}
			checkbox(f.scope.proxy, w.T("backupImportIncludeProxy"))
			if result.BrowserCount > 0 {
				checkbox(f.scope.browser, w.T("backupBrowserRestore", "count", strconv.Itoa(result.BrowserCount)))
				ui.Show(f.scope.browser, func() { ui.Text(w.T("backupBrowserRestoreHint")).Style(hintStyle) })
			}
		})
	})
}

func (w *workspace) restoreExtraOptions(f *restoreForm, result *model.EncryptedBackupInspectResult) {
	if result.HasPasswordBook {
		label := w.T("backupImportPasswordBookLabel", "count", strconv.Itoa(result.PasswordBookCount), "added", strconv.Itoa(result.PasswordBookAdded), "updated", strconv.Itoa(result.PasswordBookUpdated))
		checkbox(f.scope.passwordBook, label)
		ui.Show(f.scope.passwordBook, func() {
			ui.Column().Style(scopeDetails).Children(func() {
				if result.HasPasswordSecrets {
					checkbox(f.scope.passwordSecrets, w.T("backupImportIncludePasswordSecrets"))
				}
				if result.LocalPasswordBookLocked || w.status().LocalPasswordBookLocked {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(w.T("backupBookMasterLabel")).Style(fieldTitle)
						w.passwordInput(f.bookPass, "backupBookMasterLabel", func() string { return w.T("backupBookMasterPlaceholder") }, nil)
					})
				}
			})
		})
	}
	if result.HasBrowserBundle {
		label := w.T("backupImportBrowserProfilesLabel", "count", strconv.Itoa(result.BrowserProfileCount))
		checkbox(f.scope.browserProfiles, label)
		ui.Show(f.scope.browserProfiles, func() {
			ui.Text(w.T("backupBrowserProfilesHint")).Style(hintStyle)
		})
	}
	if result.HasBYOK {
		b := result.BYOK
		checkbox(f.scope.byok, w.T("backupScopeByokTitle")+" ("+strconv.Itoa(b.ProvidersRemote)+" / "+strconv.Itoa(routes(b.VariantsRemote, b.BindingsRemote))+")")
		if b.Summary != "" {
			ui.Show(f.scope.byok, func() { ui.Text(w.Mask(b.Summary)).Style(hintStyle) })
		}
	}
}

func (w *workspace) restoreDiffs(f *restoreForm, items []model.SyncAccountDiffItem) {
	ids := make([]int, len(items))
	for i := range ids {
		ids[i] = i
	}
	ui.List(ids, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		item := items[i]
		ui.Row().Style(s.Gap(12), s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.5))).Children(func() {
			ui.Column().Style(cell(1), s.Gap(0)).Children(func() {
				email := w.Mask(item.Email)
				ui.Text(email).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium)).Tooltip(email)
				if item.Detail != "" && !w.Private && (item.Action != model.SyncActionUpToDate || item.BrowserAction == "") {
					ui.Text(item.Detail).Style(hintStyle, s.SingleLine(true)).Tooltip(item.Detail)
				}
				if item.BrowserAction != "" {
					ui.Show(f.scope.browser, func() { w.browserLine(item.BrowserAction, item.BrowserNeedsConfirmation) })
				}
			})
			ui.Dynamic(func() {
				action := item.Action
				if action == model.SyncActionDeleteLocal && !f.deletions.Get() {
					action = model.SyncActionSkipped
				} else if f.scope.browser.Get() {
					action = primaryAction(action, item.BrowserAction)
				}
				w.actionLabel(action)
			})
		})
	}).EstimatedRowHeight(52).RowLabel(func(i int) string { return w.Mask(items[i].Email) }).Label(w.T("backupColAction")).Style(s.Height(s.Length(min(192, 56*len(items)))), s.Background(surface), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7))).Scrollbars(false)
}

func (w *workspace) restoreAccountsLabel(r *model.EncryptedBackupInspectResult) string {
	return w.T("backupImportAccountChanges", "name", w.T("backupScopeAccountsTitle"), "added", strconv.Itoa(r.AccountsAdded), "updated", strconv.Itoa(r.AccountsUpdated))
}

func (f *restoreForm) request(result *model.EncryptedBackupInspectResult) model.EncryptedBackupImportRequest {
	pass, vault := f.password.value(result.Encrypted)
	scope := f.scope.value()
	accounts := result.HasAccounts && scope.Accounts
	creds := accounts && (!result.HasAccountCredentials || scope.IncludesAccountCredentials())
	pb := result.HasPasswordBook && scope.PasswordBook
	pbSecrets := pb && (!result.HasPasswordSecrets || scope.IncludesPasswordSecrets())
	return model.EncryptedBackupImportRequest{
		FilePath: result.FilePath, Passphrase: pass, UseVaultPassphrase: vault,
		ImportAccounts:            accounts,
		IncludeAccountCredentials: &creds,
		ImportPasswordBook:        pb,
		IncludePasswordSecrets:    &pbSecrets,
		PasswordBookMaster:        strings.TrimSpace(f.bookPass.Peek()),
		ImportBrowserBundle:       result.HasBrowserBundle && scope.BrowserProfiles,
		ImportBYOK:                result.HasBYOK && scope.BYOK,
		IncludeAccountProxy:       accounts && scope.IncludeAccountProxy,
		IncludeAccountBrowser:     accounts && result.BrowserCount > 0 && scope.IncludeAccountBrowser,
		ApplyTombstones:           accounts && result.AccountsTombstoned > 0 && f.deletions.Peek(),
	}
}

func (w *workspace) confirmRestore(f *restoreForm, preview *service.DesktopBackupPreview) {
	r := &preview.EncryptedBackupInspectResult
	req := f.request(r)
	if !req.ImportAccounts && !req.ImportPasswordBook && !req.ImportBrowserBundle && !req.ImportBYOK {
		return
	}
	parts := []string{w.T("backupConfirmSafetyValue")}
	if !w.Private {
		parts = append(parts, kit.SafeMessage(r.FilePath))
	}
	if req.ImportAccounts {
		parts = append(parts, w.restoreAccountsLabel(r))
		if r.HasAccountCredentials && req.IncludesAccountCredentials() {
			parts = append(parts, w.T("backupImportIncludeCreds"))
		}
	}
	if req.ApplyTombstones {
		parts = append(parts, w.T("backupImportApplyTombstones")+" · "+strconv.Itoa(r.AccountsTombstoned))
	}
	if req.IncludeAccountProxy {
		parts = append(parts, w.T("backupImportIncludeProxy"))
	}
	if req.IncludeAccountBrowser {
		parts = append(parts, w.T("backupBrowserRestore", "count", strconv.Itoa(r.BrowserCount)))
	}
	if req.ImportPasswordBook {
		parts = append(parts, w.T("backupScopePasswordBookTitle")+" · "+strconv.Itoa(r.PasswordBookCount))
		if r.HasPasswordSecrets && req.IncludesPasswordSecrets() {
			parts = append(parts, w.T("backupImportIncludePasswordSecrets"))
		}
	}
	if req.ImportBrowserBundle {
		parts = append(parts, w.T("backupImportBrowserProfilesLabel", "count", strconv.Itoa(r.BrowserProfileCount)))
	}
	if req.ImportBYOK {
		parts = append(parts, w.T("backupScopeByokTitle"))
		if !w.Private && r.BYOK.Summary != "" {
			parts = append(parts, kit.SafeMessage(r.BYOK.Summary))
		}
	}
	restore := func() {
		if f.preview.Peek() != preview || w.importing.Peek() != f {
			return
		}
		w.invalidate()
		f.reset()
		w.restore(req, preview, f.issue)
	}
	if req.ApplyTombstones {
		w.ConfirmDanger(w.T("backupImportSubmit"), strings.Join(parts, "\n"), w.T("commonConfirm"), restore)
		return
	}
	w.Confirm(w.T("backupImportSubmit"), strings.Join(parts, "\n"), restore)
}

func (w *workspace) restore(req model.EncryptedBackupImportRequest, preview *service.DesktopBackupPreview, issue *ui.Signal[string]) {
	svc := w.Svc
	var result model.EncryptedBackupImportResult
	w.write(importKey, "backupImportFailed", issue, func() error {
		var err error
		result, err = service.ImportDesktopBackup(svc, req, *preview)
		return err
	}, func() {
		w.importing.Set(nil)
		msg := w.T("backupImportSuccessNotice", "added", strconv.Itoa(result.AccountsAdded), "updated", strconv.Itoa(result.AccountsUpdated), "deleted", strconv.Itoa(result.AccountsDeleted))
		if result.PasswordBookAdded+result.PasswordBookUpdated > 0 {
			msg += " · " + w.T("backupPasswordBookCount", "count", strconv.Itoa(result.PasswordBookAdded+result.PasswordBookUpdated))
		}
		if result.BrowserProfilesRestored > 0 {
			msg += " · " + w.T("backupBrowserProfilesCount", "count", strconv.Itoa(result.BrowserProfilesRestored))
		} else if result.BrowsersRestored > 0 {
			msg += " · " + w.T("backupBrowserCount", "count", strconv.Itoa(result.BrowsersRestored))
		}
		if result.BYOKRestored {
			msg += " · " + w.T("backupScopeByokTitle")
		}
		w.Toast(msg)
	}, req.Passphrase, req.PasswordBookMaster)
}
