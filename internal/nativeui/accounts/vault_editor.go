package accounts

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type vaultNoteSource struct {
	id, email, text string
}

func vaultStudioNote(data *snapshot, email string) vaultNoteSource {
	if data != nil && norm(email) != "" {
		for _, a := range data.accounts {
			if norm(a.Profile.Email) == norm(email) {
				return vaultNoteSource{a.ID, a.Profile.Email, value(a.CustomNote)}
			}
		}
	}
	return vaultNoteSource{}
}

func vaultMatch(data *snapshot, email string) string {
	return vaultStudioNote(data, email).id
}

func (b *vaultView) noteInput(note *ui.Signal[string]) {
	if b.mask.Peek() {
		b.field("vaultNote", note, true, "", nil)
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		ui.Text(b.T("vaultNote")).Style(s.FontWeight(s.Medium), s.FontSize(12))
		ui.TextArea(note).Lines(1, 3).OnChange(b.touch).Label(b.T("vaultNote")).Disabled(b.busy).Style(s.Width(s.Fill))
	})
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
	phone, recovery := ui.NewSignal(e.Phone), ui.NewSignal(e.RecoveryEmail)
	email, pwd, seed := ui.NewSignal(e.Email), ui.NewSignal(""), ui.NewSignal("")
	source := ui.NewMemo(func() vaultNoteSource { return vaultStudioNote(b.data.Get(), email.Get()) })
	matching := ui.NewMemo(func() string { return source.Get().id })
	note := ui.NewSignal("")
	var original vaultNoteSource
	// 换账号时跟随新来源。编辑过程中收到同账号的更新时保留草稿，保存时核对旧值。
	ui.Watch(source.Get, func(next, prev vaultNoteSource) {
		if next.id != prev.id || note.Peek() == original.text {
			original = next
			if next.id == "" {
				original.text = e.Note
			}
			note.Set(original.text)
		}
	})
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
		b.noteInput(note)
	})
	ui.Watch(matching.Get, func(_, previous string) {
		if previous != "" {
			link.Set(false)
		}
	})
	var profile func() (model.BrowserLaunchTarget, bool)
	ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
		if !fixed {
			kit.Checkbox(link, b.T("vaultLink")).Disabled(func() bool { return b.busy.Get() || matching.Get() == "" }).OnChange(b.touch)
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
		draft.Phone, draft.RecoveryEmail = phone.Peek(), recovery.Peek()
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
		next := strings.TrimSpace(note.Peek())
		if original.id != "" && next != strings.TrimSpace(original.text) && original != source.Peek() {
			b.issue.Set(b.T("vaultNoteSaveFailed"))
			return
		}
		b.saveEditor(d, e, draft, pwd.Peek(), seed.Peek(), remove.Peek(), original, next)
	}
	b.editorActions(e, d, save)
}

func (b *vaultView) seedActions(e service.PasswordEntry, remove *ui.Signal[bool], seed *ui.Signal[string]) {
	confirm := b.Child()
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		kit.Checkbox(remove, b.T("vaultRemoveSeed")).Disabled(b.busy).OnChange(func() { b.touch(); seed.Set("") })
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
				confirm.ConfirmDanger(b.T("commonDelete"), b.T("vaultDelete", "email", b.email(e.Email)), b.T("commonDelete"), func() {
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
	b.mutate(d, func() error { return b.writeEntry(e, password, seed, removeSeed) })
}

func (b *vaultView) writeEntry(e service.PasswordEntry, password, seed string, removeSeed bool) error {
	if !b.book.IsOpen() {
		if err := b.book.OpenLocal(b.Ctx, true); err != nil {
			return err
		}
	}
	_, err := b.book.Save(e, password, seed, removeSeed)
	return err
}

// 只改 Studio 备注无需创建或重写密码本。两者都修改时先校验并保存登录资料。
func (b *vaultView) saveEditor(d *sheet, before, draft service.PasswordEntry, password, seed string, remove bool, old vaultNoteSource, next string) {
	if old.id == "" {
		draft.Note = next
	}
	updateBook := password != "" || seed != "" || remove || draft != before && (before.ID != "" || !draft.Empty())
	if old.id == "" || next == strings.TrimSpace(old.text) {
		if draft == before && old.id != "" && !updateBook {
			d.close()
			return
		}
		b.saveEntry(d, draft, password, seed, remove)
		return
	}
	var rows []service.PasswordEntry
	var noteErr error
	b.run(func() error {
		if updateBook {
			if err := b.writeEntry(draft, password, seed, remove); err != nil {
				return err
			}
			var err error
			if rows, err = b.book.List(); err != nil {
				return err
			}
		}
		noteErr = service.UpdateConfirmedAccountNote(b.Svc, old.id, old.email, old.text, next, nil)
		return nil
	}, func() {
		if updateBook {
			b.entries.Set(rows)
		}
		b.refreshAccounts()
		b.eraseCopy()
		if noteErr != nil {
			if !updateBook {
				b.issue.Set(b.T("vaultNoteSaveFailed"))
				return
			}
			b.issue.Set(b.T("vaultNotePartial"))
		}
		d.close()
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
			kit.DialogSelect(selected, o.keys, func(k string) string {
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
