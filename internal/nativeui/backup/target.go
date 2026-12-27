package backup

import (
	"cmp"
	"net/url"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type targetForm struct {
	preset                                                  preset
	displayName                                             string
	path, repo, branch, prefix, endpoint, bucket, region    *ui.Signal[string]
	username, secret, pass                                  *ui.Signal[string]
	direct, pathStyle, compatibility, encrypted, changePass *ui.Signal[bool]
	notice, problem                                         *ui.Signal[string]
}

func newTargetForm(status model.SyncTargetStatus, p preset) *targetForm {
	cfg := initialConfig(status, p)
	compatible := p.id == "nas"
	if cfg.WebDAVCompatibility != nil {
		compatible = *cfg.WebDAVCompatibility
	}
	return &targetForm{
		preset: p, displayName: cfg.DisplayName, path: ui.NewSignal(cfg.LocalPath), repo: ui.NewSignal(cfg.Repo),
		branch: ui.NewSignal(cfg.Branch), prefix: ui.NewSignal(cfg.Prefix), endpoint: ui.NewSignal(cfg.Endpoint),
		bucket: ui.NewSignal(cfg.Bucket), region: ui.NewSignal(cfg.Region), username: ui.NewSignal(cfg.Username),
		secret: ui.NewSignal(""), pass: ui.NewSignal(""), direct: ui.NewSignal(cfg.NetworkMode != model.SyncNetworkFollowStudio),
		pathStyle: ui.NewSignal(cfg.PathStyle), compatibility: ui.NewSignal(compatible), encrypted: ui.NewSignal(cfg.EncryptionMode != model.SyncEncryptionNone),
		changePass: ui.NewSignal(false), notice: ui.NewSignal(""), problem: ui.NewSignal(""),
	}
}

func (f *targetForm) clearNotice() { f.notice.Set(""); f.problem.Set("") }

func (f *targetForm) request(status model.SyncTargetStatus, label string) model.SyncTargetSaveRequest {
	trim := func(field *ui.Signal[string]) string { return strings.TrimSpace(field.Peek()) }
	cfg := model.SyncTargetConfig{Backend: f.preset.backend, Preset: f.preset.id, DisplayName: cmp.Or(f.displayName, label), Scope: status.Config.Scope,
		NetworkMode: model.SyncNetworkFollowStudio, EncryptionMode: model.SyncEncryptionNone}
	if f.direct.Peek() {
		cfg.NetworkMode = model.SyncNetworkDirect
	}
	switch cfg.Backend {
	case model.SyncBackendLocal:
		cfg.LocalPath = trim(f.path)
	case model.SyncBackendGitHub, model.SyncBackendGitee:
		cfg.Repo, cfg.Branch, cfg.Prefix = trim(f.repo), trim(f.branch), trim(f.prefix)
		cfg.DisplayName = gitName(cfg.Backend, cfg.Repo)
	case model.SyncBackendS3:
		cfg.Endpoint, cfg.Username = trim(f.endpoint), trim(f.username)
		cfg.Bucket, cfg.Region, cfg.Prefix = trim(f.bucket), trim(f.region), trim(f.prefix)
		cfg.PathStyle = f.pathStyle.Peek()
	case model.SyncBackendWebDAV:
		cfg.Endpoint, cfg.Username = trim(f.endpoint), trim(f.username)
		compatible := f.compatibility.Peek()
		cfg.WebDAVCompatibility = &compatible
	}
	req := model.SyncTargetSaveRequest{Config: cfg, TestConnection: true}
	if cfg.Backend != model.SyncBackendLocal {
		req.Secret = trim(f.secret)
		req.KeepExistingSecret = req.Secret == "" && keepSecret(status, cfg.Backend, cfg.Endpoint, cfg.Username)
	}
	if f.encrypted.Peek() {
		req.Config.EncryptionMode = model.SyncEncryptionEncrypted
		req.ChangePassphrase = status.HasPassphrase && f.changePass.Peek()
		req.Passphrase = trim(f.pass)
		req.KeepExistingPassphrase = status.HasPassphrase && !req.ChangePassphrase && req.Passphrase == ""
	}
	return req
}

func (w *workspace) targetDialog(backend string, panel ui.Element) {
	status := w.status()
	i, selected := selectedPreset(backend, status.Config.Preset)
	group := ui.NewSignal(i)
	current := ui.NewSignal(newTargetForm(status, selected))
	locked := func() bool { return w.busy() || w.Busy("backup.directory") }
	closeDialog := func() { w.target.Set("") }
	w.dialog(panel, "backupConfigTitle", "backupConfigSubtitle", 580, func() {
		ui.Dynamic(func() { lockIcon(current.Get().encrypted.Get(), 18) })
	}, closeDialog, locked)
	formBody(locked, func() {
		labels := make([]string, len(storageGroups))
		for i, g := range storageGroups {
			labels[i] = w.T(g.label)
		}
		bar := kit.Segmented(group, labels...).FillEqually()
		bar.Label(w.T("backupRailTargetTitle")).Style(s.Height(36), s.FontSize(13), s.Radius(12), s.Padding(4)).OnChange(func() {
			idx := group.Peek()
			p := storageGroups[idx].options[0]
			if prior, saved := selectedPreset(status.Config.Backend, status.Config.Preset); prior == idx {
				p = saved
			}
			current.Set(newTargetForm(status, p))
		})
		for i, label := range labels {
			bar.Choice(i).Tooltip(label).Style(noMotion)
		}
		ui.Column().Style(s.Gap(14), kit.TabMotion(group.Get)).Children(func() {
			ui.DynamicOn(group.Get, func(idx int) { w.presets(storageGroups[idx].options, status, current) })
			ui.DynamicOn(current.Get, func(f *targetForm) {
				w.backendFields(f, status)
				w.targetEncryption(f, status.HasPassphrase)
			})
		})
	})
	ui.Dynamic(func() {
		f := current.Get()
		notice, issue := f.notice.Get(), f.problem.Get()
		if notice != "" || issue != "" {
			ui.Column().Style(s.Padding(0, 24), s.NoShrink(true)).Children(func() {
				if issue != "" {
					problem(issue)
				} else {
					alert(notice, success)
				}
			})
		}
	})
	footer(func() {
		busyButton(w.label(testKey, "backupTestBtn", "backupTestingBtn"), false, nil, func() bool { return w.Busy(testKey) }, func() { w.submitTarget(current.Peek(), status, false) }).Style(kit.DialogOutlineStyle).Disabled(locked)
		kit.Spacer()
		kit.DialogOutlineButton(w.T("commonCancel"), "", closeDialog).Disabled(locked)
		busyButton(w.label(saveTargetKey, "backupSaveAndTestBtn", "backupSavingBtn"), true, nil, func() bool { return w.Busy(saveTargetKey) }, func() { w.submitTarget(current.Peek(), status, true) }).Style(kit.DialogPrimaryStyle).Disabled(locked)
	})
}

func (w *workspace) presets(options []preset, status model.SyncTargetStatus, current *ui.Signal[*targetForm]) {
	value := ui.NewSignal(current.Peek().preset)
	ui.RadioGroup(func() {
		var selected ui.Element
		ui.Text(w.T("backupPresetLabel")).Style(hintStyle, s.FontWeight(s.Medium), s.MarginRight(4)).OnClick(func() { selected.Focus() })
		for _, p := range options {
			label := w.T(p.label)
			chip := ui.RadioBase(value, p).Label(label).Style(s.Radius(8), s.Padding(4, 10), s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.333), s.BorderWidth(1), s.MaxWidth(s.Fill),
				s.Dynamic(func() s.Attr {
					c := kit.Colors()
					return s.Of(s.Background(c.Low), s.BorderColor(c.Border.Alpha(.7)), s.TextColor(c.VariantText),
						s.Hover(s.BorderColor(c.Primary.Alpha(.55))), s.Pressed(s.Background(c.Highest)),
						s.Checked(s.Background(c.Container), s.BorderColor(c.Primary.Alpha(.75)), s.TextColor(c.OnContainer)))
				}), feedback).Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
			if p == value.Peek() {
				selected = chip
			}
			chip.OnChange(func() {
				selected = chip
				current.Set(newTargetForm(status, p))
			})
		}
	}).Label(w.T("backupPresetLabel")).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(6))
}

// 给空字段提供本地化提示，具体连接权限、加密模式和格式校验仍交给服务层。
func (w *workspace) targetProblem(req model.SyncTargetSaveRequest) string {
	cfg := req.Config
	missing := func(key string) string { return w.T(key) + " · " + w.T("commonNotSet") }
	secret := req.KeepExistingSecret || req.Secret != ""
	switch cfg.Backend {
	case model.SyncBackendLocal:
		if cfg.LocalPath == "" {
			return missing("backupFieldLocalPath")
		}
	case model.SyncBackendGitHub, model.SyncBackendGitee:
		if cfg.Repo == "" {
			return missing("backupFieldGitHubRepo")
		}
		if !secret {
			if cfg.Backend == model.SyncBackendGitee {
				return missing("backupFieldGiteeToken")
			}
			return missing("backupFieldGitHubToken")
		}
	case model.SyncBackendWebDAV, model.SyncBackendS3:
		endpoint, user, password := "backupFieldEndpointWebDAV", "backupFieldWebDAVUser", "backupFieldWebDAVPass"
		if cfg.Backend == model.SyncBackendS3 {
			endpoint, user, password = "backupFieldEndpointS3", "backupFieldAccessKey", "backupFieldSecretKey"
		}
		if cfg.Endpoint == "" || strings.Contains(cfg.Endpoint, "<account_id>") {
			return missing(endpoint)
		}
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
			return w.T("backupConfigFailed", "error", w.T(endpoint))
		}
		if cfg.Backend == model.SyncBackendS3 && cfg.Bucket == "" {
			return missing("backupFieldBucket")
		}
		if cfg.Username == "" {
			return missing(user)
		}
		if !secret {
			return missing(password)
		}
	}
	if req.ChangePassphrase && req.Passphrase == "" {
		return w.T("backupNewPassphrasePlaceholder")
	}
	if cfg.EncryptionMode != model.SyncEncryptionNone && !req.KeepExistingPassphrase && req.Passphrase == "" {
		return missing("backupFieldPassphrase")
	}
	return ""
}

func (w *workspace) submitTarget(f *targetForm, status model.SyncTargetStatus, save bool) {
	f.clearNotice()
	req := f.request(status, w.T(f.preset.label))
	if problem := w.targetProblem(req); problem != "" {
		f.problem.Set(problem)
		return
	}
	if !save {
		w.testTarget(f, req)
		return
	}
	submit := func() {
		w.invalidate()
		svc := w.Svc
		var next model.SyncTargetStatus
		w.write(saveTargetKey, "backupConfigFailed", f.problem, func() error {
			var err error
			next, err = svc.SaveSyncTargetConfig(req)
			return err
		}, func() {
			w.acceptStatus(next)
			w.target.Set("")
			w.Toast(w.T("backupConfigSavedNotice"))
		}, req.Secret, req.Passphrase, req.Config.Username)
	}
	switch {
	case req.ChangePassphrase:
		w.Confirm(w.T("backupConfigTitle"), w.T("backupChangePassphraseToggle"), submit)
	case req.Config.EncryptionMode == model.SyncEncryptionNone:
		w.Confirm(w.T("backupPlaintextBadge"), w.T("backupPlaintextWarning"), submit)
	default:
		submit()
	}
}

func (w *workspace) testTarget(f *targetForm, req model.SyncTargetSaveRequest) {
	svc := w.Svc
	var result model.SyncConnectionTestResult
	w.write(testKey, "backupConfigFailed", f.problem, func() error {
		var err error
		result, err = svc.TestSyncTargetConfig(req)
		return err
	}, func() {
		if !result.Success {
			f.problem.Set(w.T("backupConfigFailed", "error", w.T("commonError")))
			return
		}
		f.notice.Set(w.T("backupTestSuccess", "ms", strconv.FormatInt(result.LatencyMs, 10), "message", result.Message))
	}, req.Secret, req.Passphrase, req.Config.Username)
}

func (w *workspace) targetEncryption(f *targetForm, saved bool) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.CheckTile(f.encrypted, "shield-check", w.T("backupEnableEncryptionToggle"), w.T("backupEnableEncryptionDesc")).OnChange(f.clearNotice)
		ui.Show(f.encrypted, func() {
			ui.Column().Style(s.Gap(6), s.PaddingTop(4)).Children(func() {
				ui.Text(w.T("backupFieldPassphrase")).Style(fieldTitle)
				w.passwordInput(f.pass, "backupFieldPassphrase", func() string {
					if f.changePass.Get() {
						return w.T("backupNewPassphrasePlaceholder")
					}
					if saved {
						return w.T("backupFieldPassphraseSavedPlaceholder")
					}
					return w.T("backupFieldPassphrase")
				}, f.clearNotice)
				ui.Row().Style(s.Gap(6)).Children(func() {
					kit.Icon("shield-check", 12).Style(s.TextColor(kit.TitleColor))
					ui.Text(w.T("backupFieldPassphraseHint")).Style(hintStyle, s.MinWidth(0))
				})
				if saved {
					checkbox(f.changePass, w.T("backupChangePassphraseToggle")).OnChange(f.clearNotice)
				}
			})
		}, func() { warning(w.T("backupPlaintextWarning")) })
	})
}
