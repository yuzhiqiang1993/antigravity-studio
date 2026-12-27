package accounts

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func vaultMatch(data *snapshot, email string) string {
	if data != nil && norm(email) != "" {
		for _, a := range data.accounts {
			if norm(a.Profile.Email) == norm(email) {
				return a.ID
			}
		}
	}
	return ""
}

func (b *vaultView) edit(e service.PasswordEntry) {
	b.touch()
	title := "vaultEdit"
	if e.ID == "" {
		title = "vaultAdd"
	}
	b.openDialog(sheetOptions{title: b.T(title), subtitle: b.email(e.Email), icon: "key-round", width: 580}, func(d *sheet) {
		b.editor(e, d)
		ui.Show(func() bool { return b.issue.Get() != "" }, func() { ui.Text(b.issue.Get).Style(kit.DialogBannerStyle(bad)) })
	})
}

func (b *vaultView) editor(e service.PasswordEntry, d *sheet) {
	fixed := e.AccountID != "" && vaultMatch(b.data.Peek(), e.Email) == e.AccountID
	phone, recovery, note := ui.NewSignal(e.Phone), ui.NewSignal(e.RecoveryEmail), ui.NewSignal(e.Note)
	email, pwd, seed := ui.NewSignal(e.Email), ui.NewSignal(""), ui.NewSignal("")
	remove := ui.NewSignal(false)
	link := ui.NewSignal(fixed)
	ui.OnCleanup(func() { pwd.Set(""); seed.Set("") })
	prompt, seedHint := "", b.T("vaultSeedHint")
	if e.HasPassword {
		prompt = b.T("vaultKeep")
	}
	if e.HasTOTP {
		seedHint = b.T("vaultKeep")
	}
	ui.Column().Style(kit.DialogCardStyle, s.Background(func() s.Color { return kit.Colors().Lowest })).Children(func() {
		if !fixed {
			b.field("vaultEmail", email, b.mask.Peek(), "", nil)
		}
		ui.Text(b.T("vaultCredentialsHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		b.field("vaultPassword", pwd, true, prompt, nil)
		ui.Show(func() bool { return !remove.Get() }, func() { b.field("vaultSeed", seed, true, seedHint, nil) })
		if e.HasTOTP {
			b.seedActions(e, remove, seed)
		}
	})
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Box().Style(stretch).Children(func() { b.field("vaultPhone", phone, b.mask.Peek(), "", nil) })
			ui.Box().Style(stretch).Children(func() { b.field("vaultRecovery", recovery, b.mask.Peek(), "", nil) })
		})
		hint := ""
		if fixed && !b.mask.Peek() {
			for _, account := range b.data.Peek().accounts {
				if account.ID == e.AccountID {
					hint = oneLine(value(account.CustomNote))
					break
				}
			}
		}
		b.field("vaultNote", note, b.mask.Peek(), hint, nil)
	})
	matching := ui.NewMemo(func() string { return vaultMatch(b.data.Get(), email.Get()) })
	ui.Watch(matching.Get, func(_, previous string) {
		if previous != "" {
			link.Set(false)
		}
	})
	var profile func() (model.BrowserLaunchTarget, bool)
	ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
		if !fixed {
			ui.Checkbox(link, b.T("vaultLink")).Disabled(func() bool { return b.busy.Get() || matching.Get() == "" }).OnChange(b.touch)
		}
		ui.Show(func() bool {
			return !link.Get() && e.AccountID != "" && matching.Get() != e.AccountID
		}, func() {
			ui.Text(b.T("vaultStale")).Style(s.FontSize(12), s.TextColor(warn))
		})
		profile = b.profilePicker(e, link, email, matching)
	})
	save := func() {
		if fixed && matching.Peek() != e.AccountID {
			b.issue.Set(b.T("vaultStale"))
			return
		}
		draft := e
		draft.Phone, draft.RecoveryEmail, draft.Note = phone.Peek(), recovery.Peek(), note.Peek()
		draft.Email = strings.TrimSpace(email.Peek())
		draft.AccountID = ""
		if link.Peek() {
			draft.AccountID = matching.Peek()
			if draft.AccountID == "" {
				b.issue.Set(b.T("vaultStale"))
				return
			}
		}
		var ok bool
		draft.Profile, ok = profile()
		if !ok {
			b.issue.Set(b.T("vaultProfileError"))
			return
		}
		b.saveEntry(d, draft, pwd.Peek(), seed.Peek(), remove.Peek())
	}
	b.editorActions(e, d, save)
}

func (b *vaultView) seedActions(e service.PasswordEntry, remove *ui.Signal[bool], seed *ui.Signal[string]) {
	confirm := b.Child()
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		ui.Checkbox(remove, b.T("vaultRemoveSeed")).Disabled(b.busy).OnChange(func() { b.touch(); seed.Set("") })
		kit.Spacer()
		token := e.ID + "/setup"
		ui.ButtonBase().Style(s.Height(26), s.Gap(5), s.FontSize(12), s.TextColor(kit.TitleColor), s.Hover(s.Underline(true))).
			Label(b.T("vaultCopySeed")).Disabled(func() bool { return remove.Get() || seed.Get() != "" || b.busy.Get() }).OnClick(func() {
			confirm.Confirm(b.T("vaultCopySeed"), b.T("vaultCopySeedHint"), func() {
				key, err := b.book.SetupKey(e.ID)
				if err != nil {
					b.issue.Set(b.T(vaultErrorKey(err)))
					return
				}
				b.copySecret(key, token)
			})
		}).Children(func() { ui.Text(b.T("vaultCopySeed")); b.copyFeedback(token) })
	})
}

func (b *vaultView) editorActions(e service.PasswordEntry, d *sheet, save func()) {
	confirm := b.Child()
	ui.Row().Style(line).Children(func() {
		if e.ID != "" {
			kit.DialogOutlineButton(b.T("commonDelete"), "trash-2", func() {
				confirm.Confirm(b.T("commonDelete"), b.T("vaultDelete", "email", b.email(e.Email)), func() {
					if d.current() {
						b.mutate(d, func() error { return b.book.Delete(e.ID) })
					}
				})
			}).Style(s.TextColor(bad)).Disabled(b.busy)
		}
		kit.Spacer()
		kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Disabled(b.busy)
		kit.DialogPrimaryButton(b.T("vaultSave"), "check", save).Disabled(b.busy)
	})
}

func (b *vaultView) saveEntry(d *sheet, e service.PasswordEntry, password, seed string, removeSeed bool) {
	b.mutate(d, func() error {
		if !b.book.IsOpen() {
			if err := b.book.OpenLocal(b.Ctx, true); err != nil {
				return err
			}
		}
		_, err := b.book.Save(e, password, seed, removeSeed)
		return err
	})
}

func (b *vaultView) mutate(d *sheet, change func() error) {
	var rows []service.PasswordEntry
	b.run(func() error {
		if err := change(); err != nil {
			return err
		}
		var err error
		rows, err = b.book.List()
		return err
	}, func() {
		b.entries.Set(rows)
		if d != nil {
			b.eraseCopy()
			d.close()
		}
	})
}

type vaultProfiles struct {
	env     model.BrowserEnvironmentSnapshot
	options *browserOptions
}

func (b *vaultView) loadProfiles(scope *kit.Page, done func(*vaultProfiles)) {
	var env model.BrowserEnvironmentSnapshot
	scope.Load("vault-profiles", func() error {
		var err error
		env, err = service.DesktopPasswordProfiles(scope.Svc, scope.Ctx)
		return err
	}, func(err error) {
		if err != nil {
			b.issue.Set(b.T("vaultProfileError"))
			return
		}
		options := b.browserOptions(env, nil, false, b.mask.Peek())
		keys := []string{""}
		for _, k := range options.keys {
			mode := options.targets[k].Mode
			if mode == model.BrowserTargetManagedProfile || mode == model.BrowserTargetSystemProfile {
				keys = append(keys, k)
			}
		}
		options.keys = keys
		done(&vaultProfiles{env, options})
	})
}

func (p *vaultProfiles) key(target model.BrowserLaunchTarget) string {
	for _, k := range p.options.keys {
		if p.options.targets[k] == target {
			return k
		}
	}
	return "missing"
}

// 无关联时按需加载。失效的目标保留为独立选项，避免编辑其他字段时静默改用账号环境。
func (b *vaultView) profilePicker(e service.PasswordEntry, link *ui.Signal[bool], email *ui.Signal[string], matching *ui.Memo[string]) func() (model.BrowserLaunchTarget, bool) {
	scope := b.Child()
	profiles := ui.NewSignal[*vaultProfiles](nil)
	initial := ""
	if e.Profile.Mode != "" {
		initial = "missing"
	}
	selected := ui.NewSignal(initial)
	load := func() {
		b.loadProfiles(scope, func(p *vaultProfiles) {
			k := p.key(e.Profile)
			if k == "missing" {
				p.options.keys = append(p.options.keys, k)
				p.options.labels[k] = b.T("vaultStale")
			}
			selected.Set(k)
			profiles.Set(p)
		})
	}
	if e.Profile.Mode != "" {
		load()
	}
	label := func() string {
		if link.Get() {
			return b.T("vaultFollow")
		}
		return b.T("vaultNone")
	}
	ui.Row().Style(line).Children(func() {
		ui.Text(b.T("vaultProfile")).Style(secondary)
		ui.Show(func() bool { return profiles.Get() != nil }, func() {
			o := profiles.Peek().options
			ui.SelectNamed(selected, o.keys, func(k string) string {
				if k == "" {
					return label()
				}
				return o.labels[k]
			}).Label(b.T("vaultProfile")).OnChange(b.touch).Disabled(b.busy).Style(stretch)
		}, func() {
			ui.Text(func() string {
				if selected.Get() == "missing" {
					return b.T("commonLoading")
				}
				return label()
			}).Style(stretch, secondary)
			kit.DialogOutlineButton(b.T("vaultChoose"), "globe", func() { b.touch(); load() }).Disabled(b.busy)
		})
	})
	return func() (model.BrowserLaunchTarget, bool) {
		k, p := selected.Peek(), profiles.Peek()
		if k == "" {
			return model.BrowserLaunchTarget{}, true
		}
		if p == nil || k == "missing" {
			return model.BrowserLaunchTarget{}, false
		}
		draft := service.PasswordEntry{Profile: p.options.targets[k], Email: strings.TrimSpace(email.Peek())}
		if link.Peek() {
			draft.AccountID = matching.Peek()
		}
		return service.PasswordProfile(p.env, draft)
	}
}
