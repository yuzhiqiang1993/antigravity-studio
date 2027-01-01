package backup

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type archivePassword struct {
	vault *ui.Signal[bool]
	pass  *ui.Signal[string]
}

func newArchivePassword(saved bool) archivePassword {
	return archivePassword{ui.NewSignal(saved), ui.NewSignal("")}
}

func (a archivePassword) value(encrypted bool) (string, bool) {
	if !encrypted {
		return "", false
	}
	if a.vault.Peek() {
		return "", true
	}
	return strings.TrimSpace(a.pass.Peek()), false
}

func (w *workspace) passwordFields(a archivePassword, saved bool, vault, label, hint string) {
	if saved {
		checkbox(a.vault, w.T(vault))
	}
	ui.Show(func() bool { return !a.vault.Get() }, func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(w.T(label)).Style(fieldTitle)
			w.passwordInput(a.pass, label, func() string { return w.T(hint) }, nil)
		})
	})
}

func (w *workspace) exportScopeFields(scope scopeFields, status model.SyncTargetStatus, bookPass *ui.Signal[string]) {
	ui.Column().Style(formCard).Children(func() {
		checkbox(scope.accounts, w.T("backupScopeAccountsTitle"))
		ui.Show(scope.accounts, func() {
			ui.Column().Style(scopeDetails).Children(func() {
				checkbox(scope.creds, w.T("backupSyncCredsToggle")).Tooltip(w.T("backupSyncCredsTooltip"))
				checkbox(scope.proxy, w.T("backupSyncProxyToggle")).Tooltip(w.T("backupSyncProxyTooltip"))
				checkbox(scope.browser, w.T("backupBrowserToggle")).Tooltip(w.T("backupBrowserHint"))
				ui.Show(scope.browser, func() { ui.Text(w.T("backupBrowserHint")).Style(hintStyle) })
			})
		})
		checkbox(scope.passwordBook, w.T("backupScopePasswordBookTitle"))
		ui.Show(scope.passwordBook, func() {
			ui.Column().Style(scopeDetails).Children(func() {
				checkbox(scope.passwordSecrets, w.T("backupPasswordSecretsToggle")).Tooltip(w.T("backupPasswordSecretsTooltip"))
				if status.LocalPasswordBookLocked {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(w.T("backupBookMasterLabel")).Style(fieldTitle)
						w.passwordInput(bookPass, "backupBookMasterLabel", func() string { return w.T("backupBookMasterPlaceholder") }, nil)
					})
				}
			})
		})
		checkbox(scope.browserProfiles, w.T("backupScopeBrowserProfilesTitle")).Tooltip(w.T("backupBrowserProfilesHint"))
		ui.Show(scope.browserProfiles, func() { ui.Text(w.T("backupBrowserProfilesHint")).Style(hintStyle) })
		checkbox(scope.byok, w.T("backupScopeByokTitle"))
		w.scopeWarning(scope)
		if skipped := len(status.LocalCredentialsFileProviders); skipped > 0 {
			ui.Show(scope.byok, func() { warning(w.T("backupByokRowVertexSkippedBadge", "count", strconv.Itoa(skipped))) })
		}
	})
}

func (w *workspace) exportDialog(panel ui.Element) {
	status := w.status()
	scope := newScope(status.Config.Scope)
	encrypted := ui.NewSignal(status.Config.EncryptionMode != model.SyncEncryptionNone)
	password := newArchivePassword(status.HasPassphrase)
	bookPass := ui.NewSignal("")
	issue := ui.NewSignal("")
	closeDialog := func() { w.exporting.Set(false) }
	w.dialog(panel, "backupExportTitle", "backupExportSubtitle", 500, func() { kit.Icon("download", 18) }, closeDialog, w.busy)
	formBody(w.busy, func() {
		w.exportScopeFields(scope, status, bookPass)
		checkbox(encrypted, w.T("backupExportEnableEncryption"))
		ui.Show(encrypted, func() {
			w.passwordFields(password, status.HasPassphrase, "backupExportUseVaultPass", "backupExportPassLabel", "backupExportPassPlaceholder")
		}, func() { warning(w.T("backupExportPlainWarning")) })
	})
	formIssue(issue)
	submit := func() {
		encrypt := encrypted.Peek()
		pass, useVault := password.value(encrypt)
		req := model.EncryptedBackupExportRequest{
			Scope: scope.value(), Encrypted: &encrypt, Passphrase: pass, UseVaultPassphrase: useVault,
			PasswordBookMaster: strings.TrimSpace(bookPass.Peek()), Title: w.T("backupExportTitle"),
		}
		if !encrypt {
			w.ConfirmDanger(req.Title, w.T("backupExportPlainWarning"), w.T("commonConfirm"), func() { w.exportFile(req, issue) })
			return
		}
		w.exportFile(req, issue)
	}
	blocked := func() bool {
		return w.busy() || !scope.hasAny() ||
			encrypted.Get() && !password.vault.Get() && strings.TrimSpace(password.pass.Get()) == "" ||
			scope.passwordBook.Get() && status.LocalPasswordBookLocked && strings.TrimSpace(bookPass.Get()) == ""
	}
	w.actions(closeDialog, submit, w.label(exportKey, "backupExportSubmit", "backupExporting"), blocked, w.busy, nil)
}

func (w *workspace) exportFile(req model.EncryptedBackupExportRequest, issue *ui.Signal[string]) {
	svc := w.Svc
	var result model.EncryptedBackupExportResult
	w.write(exportKey, "backupExportFailed", issue, func() error {
		var err error
		result, err = svc.ExportEncryptedBackup(req)
		return err
	}, func() {
		if result.FilePath == "" {
			return
		}
		w.exporting.Set(false)
		summary := w.T("backupExportSuccessNotice", "size", bytesLabel(result.SizeBytes), "accounts", strconv.Itoa(result.AccountCount))
		if result.PasswordBookCount > 0 {
			summary += " · " + w.T("backupPasswordBookCount", "count", strconv.Itoa(result.PasswordBookCount))
		}
		if result.BrowserProfileCount > 0 {
			summary += " · " + w.T("backupBrowserProfilesCount", "count", strconv.Itoa(result.BrowserProfileCount))
		} else if result.BrowserCount > 0 {
			summary += " · " + w.T("backupBrowserCount", "count", strconv.Itoa(result.BrowserCount))
		}
		if count := len(result.SkippedCredentialsFiles); count > 0 {
			summary += " · " + w.T("backupByokRowVertexSkippedBadge", "count", strconv.Itoa(count))
		}
		w.Toast(summary)
	}, req.Passphrase, req.PasswordBookMaster)
}

// 文件读写失败时，错误跟随操作区，长表单无需滚回底部查找。
func formIssue(issue *ui.Signal[string]) {
	ui.Dynamic(func() {
		if msg := issue.Get(); msg != "" {
			ui.Column().Style(s.Padding(0, 24, 10), s.NoShrink(true)).Children(func() { problem(msg) })
		}
	})
}
