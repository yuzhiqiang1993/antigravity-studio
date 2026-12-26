package backup

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func fieldPair(body func()) {
	size := ui.Current().Size()
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10), s.When(func() bool { return size.Get().Width < 640 }, s.Columns(s.Tracks(s.Fr(1))))).Children(body)
}

func (w *workspace) field(f *targetForm, value *ui.Signal[string], label, hint string) {
	ui.Column().Style(cell(1)).Children(func() {
		ui.Text(w.T(label)).Style(fieldTitle)
		input := ui.TextInput(value).Password(func() bool {
			if w.Private || value == f.username && f.preset.backend == model.SyncBackendS3 {
				return true
			}
			if value == f.endpoint {
				text := value.Get()
				return strings.Contains(text, "?") || strings.Contains(text, "@") && !strings.HasPrefix(text, "git@")
			}
			return false
		}).OnChange(f.clearNotice)
		if hint != "" {
			input.Placeholder(w.T(hint))
		} else if value == f.bucket {
			input.Placeholder("agy-sync-vault")
		}
		input.Label(w.T(label)).Style(inputStyle, s.Width(s.Fill))
		if value == f.endpoint && f.preset.backend == model.SyncBackendWebDAV {
			ui.Text(w.T("backupFieldWebDAVHint")).Style(hintStyle)
		}
	})
}

func (w *workspace) secretField(f *targetForm, status model.SyncTargetStatus, label, hint string) {
	w.passwordInput(f.secret, label, func() string {
		if keepSecret(status, f.preset.backend, f.endpoint.Get(), f.username.Get()) {
			return w.T("backupFieldSecretSavedPlaceholder")
		}
		if hint != "" {
			return w.T(hint)
		}
		return ""
	}, f.clearNotice)
}

func (w *workspace) backendFields(f *targetForm, status model.SyncTargetStatus) {
	if f.preset.backend == model.SyncBackendLocal {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(w.T("backupFieldLocalPath")).Style(fieldTitle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.TextInput(f.path).Password(w.Private).Placeholder("~/Sync/"+syncFolder).OnChange(f.clearNotice).Label(w.T("backupFieldLocalPath")).Style(inputStyle, cell(1))
				button(w.T("backupPickFolder"), false, folderIcon, func() {
					svc, title := w.Svc, w.T("backupFieldLocalPath")
					var path string
					w.Do("backup.directory", func() error {
						var err error
						path, err = svc.PickSyncLocalDirectory(title)
						return err
					}, func() {
						if path != "" {
							f.path.Set(chosenFolder(path))
							f.clearNotice()
						}
					})
				}).Style(s.MaxWidth(s.Percent(55)))
			})
			ui.Text(w.T("backupFieldLocalPathHint")).Style(hintStyle)
		})
		return
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		switch f.preset.backend {
		case model.SyncBackendGitHub, model.SyncBackendGitee:
			w.gitFields(f, status)
		case model.SyncBackendS3:
			w.s3Fields(f, status)
		case model.SyncBackendWebDAV:
			ui.Row().Children(func() { w.field(f, f.endpoint, "backupFieldEndpointWebDAV", "") })
			w.credentials(f, status, "backupFieldWebDAVUser", "backupFieldWebDAVPass")
		}
		toggle(f.direct, w.T("backupNetworkDirectLabel"), w.T("backupNetworkDirectDesc")).OnChange(f.clearNotice)
	})
	if f.preset.backend == model.SyncBackendWebDAV {
		toggle(f.compatibility, w.T("backupWebDAVCompatibility"), w.T("backupWebDAVCompatibilityDesc")).Role(ui.RoleCheckBox).OnChange(f.clearNotice)
	}
}

func (w *workspace) credentials(f *targetForm, status model.SyncTargetStatus, username, password string) {
	fieldPair(func() {
		w.field(f, f.username, username, "")
		ui.Column().Style(cell(1)).Children(func() {
			ui.Text(w.T(password)).Style(fieldTitle)
			w.secretField(f, status, password, "")
		})
	})
}

func (w *workspace) s3Fields(f *targetForm, status model.SyncTargetStatus) {
	fieldPair(func() {
		w.field(f, f.endpoint, "backupFieldEndpointS3", "")
		w.field(f, f.bucket, "backupFieldBucket", "")
	})
	w.credentials(f, status, "backupFieldAccessKey", "backupFieldSecretKey")
	fieldPair(func() {
		w.field(f, f.region, "backupFieldRegion", "backupFieldRegionPlaceholder")
		w.field(f, f.prefix, "backupFieldPrefix", "backupFieldPrefixPlaceholder")
	})
	toggle(f.pathStyle, w.T("backupFieldPathStyle"), "").OnChange(f.clearNotice)
}

func (w *workspace) gitFields(f *targetForm, status model.SyncTargetStatus) {
	repo, pat := "https://github.com/new", "https://github.com/settings/personal-access-tokens/new"
	branch, token, hint, info, create := "backupFieldGitHubBranchPlaceholder", "backupFieldGitHubToken", "backupFieldGitHubTokenPlaceholder", "backupFieldGitHubTokenHint", "backupFieldGitHubCreateToken"
	if f.preset.backend == model.SyncBackendGitee {
		repo, pat = "https://gitee.com/projects/new", "https://gitee.com/profile/personal_access_tokens"
		branch, token, hint, info, create = "backupFieldGiteeBranchPlaceholder", "backupFieldGiteeToken", "backupFieldGiteeTokenPlaceholder", "backupFieldGiteeTokenHint", "backupFieldGiteeCreateToken"
	}
	heading := func(label, key, href string) {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(w.T(label)).Style(fieldTitle)
			kit.Spacer()
			ui.ButtonBase().Label(w.T(key)).OnClick(func() {
				svc := w.Svc
				w.Do("backup.link", func() error { return svc.OpenExternalURL(href) }, nil)
			}).Style(s.TextColor(kit.TitleColor), s.Gap(4), s.FontSize(11), s.FontWeight(s.Medium), s.Hover(s.Underline(true)), s.MaxWidth(s.Fill)).Children(func() {
				ui.Text(w.T(key)).Style(s.SingleLine(true))
				kit.Icon("external-link", 11)
			})
		})
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		heading("backupFieldGitHubRepo", "backupFieldGitHubCreateRepo", repo)
		ui.TextInput(f.repo).Password(func() bool {
			text := f.repo.Get()
			return w.Private || strings.Contains(text, "?") || strings.Contains(text, "@") && !strings.HasPrefix(text, "git@")
		}).OnChange(f.clearNotice).Placeholder(w.T("backupFieldGitHubRepoPlaceholder")).Label(w.T("backupFieldGitHubRepo")).Style(inputStyle, s.Width(s.Fill))
	})
	fieldPair(func() {
		w.field(f, f.branch, "backupFieldGitHubBranch", branch)
		w.field(f, f.prefix, "backupFieldPrefix", "backupFieldPrefixPlaceholder")
	})
	ui.Column().Style(s.Gap(4)).Children(func() {
		heading(token, create, pat)
		w.secretField(f, status, token, hint)
		ui.Text(w.T(info)).Style(hintStyle)
	})
}
