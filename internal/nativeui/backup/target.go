package backup

import (
	"cmp"
	"net/url"
	"reflect"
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
	notice, problem, invalid                                *ui.Signal[string]
	inputs                                                  map[string]ui.Element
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
		invalid: ui.NewSignal(""), inputs: make(map[string]ui.Element), changePass: ui.NewSignal(false), notice: ui.NewSignal(""), problem: ui.NewSignal(""),
	}
}

func (f *targetForm) clearNotice() { f.notice.Set(""); f.problem.Set(""); f.invalid.Set("") }

func (f *targetForm) track(key string, input ui.Element) {
	invalid := func() bool { return f.invalid.Get() == key }
	f.inputs[key] = input.Invalid(invalid).Style(s.When(invalid, s.BorderColor(s.Palette.Danger)))
	ui.OnCleanup(func() { delete(f.inputs, key) })
}

func (f *targetForm) request(status model.SyncTargetStatus, label string) model.SyncTargetSaveRequest {
	trim := func(field *ui.Signal[string]) string { return strings.TrimSpace(field.Get()) }
	cfg := model.SyncTargetConfig{Backend: f.preset.backend, Preset: f.preset.id, DisplayName: cmp.Or(f.displayName, label), Scope: status.Config.Scope,
		NetworkMode: model.SyncNetworkFollowStudio, EncryptionMode: model.SyncEncryptionNone}
	if f.direct.Get() {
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
		cfg.PathStyle = f.pathStyle.Get()
	case model.SyncBackendWebDAV:
		cfg.Endpoint, cfg.Username = trim(f.endpoint), trim(f.username)
		compatible := f.compatibility.Get()
		cfg.WebDAVCompatibility = &compatible
	}
	req := model.SyncTargetSaveRequest{Config: cfg, TestConnection: true}
	if cfg.Backend != model.SyncBackendLocal {
		req.Secret = trim(f.secret)
		req.KeepExistingSecret = req.Secret == "" && status.HasSecret && status.Config.CanReuseSecret(cfg)
	}
	if f.encrypted.Get() {
		req.Config.EncryptionMode = model.SyncEncryptionEncrypted
		req.ChangePassphrase = status.HasPassphrase && f.changePass.Get()
		req.Passphrase = trim(f.pass)
		req.KeepExistingPassphrase = status.HasPassphrase && !req.ChangePassphrase && req.Passphrase == ""
	}
	return req
}

func (w *workspace) targetStale(status model.SyncTargetStatus) bool {
	d := w.data.Get()
	return d == nil || d.status.Configured != status.Configured || d.status.HasPassphrase != status.HasPassphrase ||
		d.status.HasSecret != status.HasSecret || !reflect.DeepEqual(d.status.Config, status.Config)
}

func (f *targetForm) focusField(key string) {
	if input, ok := f.inputs[key]; ok {
		input.Focus()
		input.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
}

func (w *workspace) targetLocked() bool { return w.busy() || w.Busy("backup.directory") }

func (w *workspace) targetDialog(backend string, panel ui.Element, requestClose func()) func() bool {
	status := w.status()
	i, selected := selectedPreset(backend, status.Config.Preset)
	group := ui.NewSignal(i)
	// 草稿仅跟随本次弹窗。按预设隔离，切换介质或返回原预设时不串用地址和认证。
	initial := make(map[preset]model.SyncTargetSaveRequest)
	create := func(p preset) *targetForm {
		f := newTargetForm(status, p)
		initial[p] = ui.Untrack(func() model.SyncTargetSaveRequest { return f.request(status, w.T(p.label)) })
		return f
	}
	current := ui.NewSignal(create(selected))
	drafts := map[preset]*targetForm{selected: current.Peek()}
	last := make([]preset, len(storageGroups))
	last[i] = selected
	pick := func(p preset) {
		last[group.Peek()] = p
		if drafts[p] == nil {
			drafts[p] = create(p)
		}
		current.Set(drafts[p])
	}
	locked := w.targetLocked
	closeDialog := func() { w.target.Set("") }
	w.dialog(panel, "backupConfigTitle", "backupConfigSubtitle", 580, func() {
		ui.Dynamic(func() { lockIcon(current.Get().encrypted.Get(), 18) })
	}, requestClose, locked)
	formBody(locked, func() {
		labels := make([]string, len(storageGroups))
		for i, g := range storageGroups {
			labels[i] = w.T(g.label)
		}
		size := ui.Current().Size()
		bar := kit.Segmented(group, labels...)
		bar.Label(w.T("backupRailTargetTitle")).Style(s.Width(s.Fill), s.Wrap(true), s.FontSize(12), s.Radius(12), s.Padding(4),
			s.When(func() bool { return size.Get().Width < 510 }, s.Columns(s.Repeat(2, s.Fr(1))))).OnChange(func() {
			idx := group.Peek()
			if p := last[idx]; p.id != "" {
				pick(p)
				return
			}
			p := storageGroups[idx].options[0]
			if prior, saved := selectedPreset(status.Config.Backend, status.Config.Preset); prior == idx {
				p = saved
			}
			pick(p)
		})
		for i, label := range labels {
			bar.Choice(i).Tooltip(label).Style(noMotion, s.Padding(4, 7), s.NoShrink(true), s.Grow(1), s.MaxWidth(s.Fill))
		}
		ui.Column().Style(s.Gap(12), kit.TabMotion(group.Get)).Children(func() {
			ui.DynamicOn(group.Get, func(idx int) { w.presets(storageGroups[idx].options, current.Peek().preset, pick) })
			ui.DynamicOn(current.Get, func(f *targetForm) {
				w.backendFields(f, status)
				w.targetEncryption(f, status.HasPassphrase)
			})
		})
	})
	w.targetActions(current, status, backend, locked, closeDialog, initial[selected])
	return func() bool {
		for p, f := range drafts {
			if !reflect.DeepEqual(initial[p], f.request(status, w.T(p.label))) || f.pass.Peek() != "" {
				return true
			}
		}
		return false
	}
}

func (w *workspace) targetActions(current *ui.Signal[*targetForm], status model.SyncTargetStatus, backend string, locked func() bool, closeDialog func(), initial model.SyncTargetSaveRequest) {
	existing := status.Configured && backend == status.Config.Backend
	stale := func() bool { return w.targetStale(status) }
	type fieldIssue struct{ key, text string }
	issue := ui.NewMemo(func() fieldIssue {
		f := current.Get()
		key, text := w.targetProblem(f.request(status, w.T(f.preset.label)))
		return fieldIssue{key, text}
	})
	ui.Dynamic(func() {
		f := current.Get()
		notice := f.notice.Get()
		problemText := cmp.Or(w.loadError.Get(), f.problem.Get())
		if stale() {
			problemText = w.T("accountsRelayConfigStale")
		}
		if problemText == "" && issue.Get().text != "" {
			msg := issue.Get()
			kit.DialogQuietButton(msg.text, "circle-alert", func() { f.focusField(msg.key) }).Style(s.AlignSelf(s.Start), s.Margin(0, 24, 4), s.MaxWidth(s.Percent(86)), s.TextColor(kit.TitleColor)).Disabled(locked)
		} else if problemText != "" || notice != "" {
			ui.Column().Style(s.Padding(0, 24, 10), s.NoShrink(true)).Children(func() {
				if problemText != "" {
					problem(problemText)
				} else {
					alert(notice, success)
				}
			})
		}
	})
	footer(func() {
		ui.Show(func() bool { return stale() || w.loadError.Get() != "" }, func() {
			kit.DialogOutlineButton(w.T("commonReload"), "refresh-cw", func() {
				if w.loadError.Peek() != "" {
					w.load()
					return
				}
				w.ConfirmDiscard(w.T("accountsRelayConfigRefreshDraft"), func() {
					closeDialog()
					w.Post(func() {
						if !w.unavailable() {
							w.target.Set(cmp.Or(w.status().Config.Backend, backend))
						}
					})
				})
			}).Disabled(locked)
		}, func() {
			busyButton(w.label(testKey, "backupTestBtn", "backupTestingBtn"), false, nil, func() bool { return w.Busy(testKey) }, func() { w.submitTarget(current.Peek(), status, false) }).Style(kit.DialogOutlineStyle, s.MarginRight(s.AutoMargin)).Disabled(locked)
		})
		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.MaxWidth(s.Fill), s.MarginLeft(s.AutoMargin)).Children(func() {
			kit.DialogQuietButton(w.T("commonCancel"), "", closeDialog).Disabled(locked)
			busyButton(w.label(saveTargetKey, "backupSaveAndTestBtn", "backupSavingBtn"), true, nil, func() bool { return w.Busy(saveTargetKey) }, func() { w.submitTarget(current.Peek(), status, true) }).Style(kit.DialogPrimaryStyle).Disabled(func() bool {
				f := current.Get()
				return locked() || w.loading.Get() || w.loadError.Get() != "" || stale() || issue.Get().text != "" ||
					existing && reflect.DeepEqual(initial, f.request(status, w.T(f.preset.label)))
			})
		})
	})
}

func (w *workspace) presets(options []preset, current preset, pick func(preset)) {
	value := ui.NewSignal(current)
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
				pick(p)
			})
		}
	}).Label(w.T("backupPresetLabel")).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(6))
}

// 给空字段提供本地化提示，具体连接权限、加密模式和格式校验仍交给服务层。
func (w *workspace) targetProblem(req model.SyncTargetSaveRequest) (string, string) {
	cfg := req.Config
	missing := func(key string) (string, string) { return key, w.T(key) + " · " + w.T("commonNotSet") }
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
			return endpoint, w.T("backupConfigFailed", "error", w.T(endpoint))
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
		return "backupFieldPassphrase", w.T("backupNewPassphrasePlaceholder")
	}
	if cfg.EncryptionMode != model.SyncEncryptionNone && !req.KeepExistingPassphrase && req.Passphrase == "" {
		return missing("backupFieldPassphrase")
	}
	return "", ""
}

func (w *workspace) submitTarget(f *targetForm, status model.SyncTargetStatus, save bool) {
	f.clearNotice()
	req := f.request(status, w.T(f.preset.label))
	if key, problem := w.targetProblem(req); problem != "" {
		f.problem.Set(problem)
		f.invalid.Set(key)
		f.focusField(key)
		return
	}
	if !save {
		w.testTarget(f, req)
		return
	}
	submit := func() {
		if w.targetStale(status) || w.blocked() || w.loading.Get() || w.target.Peek() == "" {
			return
		}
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
		w.ConfirmDanger(w.T("backupConfigTitle"), w.T("backupChangePassphraseToggle"), w.T("backupSaveAndTestBtn"), submit)
	case req.Config.EncryptionMode == model.SyncEncryptionNone:
		w.ConfirmDanger(w.T("backupPlaintextBadge"), w.T("backupPlaintextWarning"), w.T("backupSaveAndTestBtn"), submit)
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
		message := kit.SafeMessage(result.Message)
		if w.Private {
			message = w.T("backupRowStateReady")
		}
		f.notice.Set(w.T("backupTestSuccess", "ms", strconv.FormatInt(result.LatencyMs, 10), "message", message))
	}, req.Secret, req.Passphrase, req.Config.Username)
}

func (w *workspace) targetEncryption(f *targetForm, saved bool) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.CheckTile(f.encrypted, "shield-check", w.T("backupEnableEncryptionToggle"), w.T("backupEnableEncryptionDesc")).OnChange(f.clearNotice)
		ui.Show(f.encrypted, func() {
			ui.Column().Style(s.Gap(6), s.PaddingTop(4)).Children(func() {
				ui.Text(w.T("backupFieldPassphrase")).Style(fieldTitle)
				f.track("backupFieldPassphrase", w.passwordInput(f.pass, "backupFieldPassphrase", func() string {
					if f.changePass.Get() {
						return w.T("backupNewPassphrasePlaceholder")
					}
					if saved {
						return w.T("backupFieldPassphraseSavedPlaceholder")
					}
					return w.T("backupFieldPassphrase")
				}, f.clearNotice))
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
