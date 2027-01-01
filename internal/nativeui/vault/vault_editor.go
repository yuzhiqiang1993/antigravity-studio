package vault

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
		ui.Text(b.T("vaultNote")).Style(s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.TextArea(note).Lines(1, 3).OnChange(b.touch).Label(b.T("vaultNote")).Disabled(b.busy).Style(s.Width(s.Fill), s.Radius(9), s.FontSize(12.5))
	})
}

func (b *vaultView) edit(e service.PasswordEntry) {
	b.touch()
	title := "vaultEdit"
	if e.ID == "" && e.AccountID == "" && e.Email == "" {
		title = "vaultAdd"
	}
	var save func()
	b.openDialog(sheetOptions{
		title: b.T(title), subtitle: b.email(e.Email), icon: "key-round", width: 560, footerBetween: true,
		footer: func(d *sheet) { b.editorActions(e, d, func() { save() }) },
	}, func(d *sheet) {
		save = b.editor(e, d)
		ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
			if d.current() && !b.busy.Peek() {
				save()
			}
		})
	})
}

func (b *vaultView) secretField(key string, value *ui.Signal[string], hint string, submit func()) {
	hidden := ui.NewSignal(b.mask.Peek())
	ui.Watch(b.mask.Get, func(masked, prev bool) {
		if masked != prev {
			hidden.Set(masked)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		label := b.T(key)
		ui.Text(label).Style(s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Box().Style(s.Width(s.Fill), s.Height(34)).Children(func() {
			input := ui.TextInput(value).Password(hidden.Get).InputMethod(false).Placeholder(hint).OnChange(b.touch)
			if submit != nil {
				input.OnSubmit(submit)
			}
			input.Label(label).Disabled(b.busy).Style(s.Width(s.Fill), s.Height(34), s.Radius(9), s.Padding(0, 34, 0, 10), s.Font("monospace"), s.FontSize(12.5))
			ui.Dynamic(func() {
				icon, tip := "eye", "commonHideSecret"
				if hidden.Get() {
					icon, tip = "eye-off", "commonShowSecret"
				}
				kit.IconButton(icon, b.T(tip), func() { hidden.Set(!hidden.Peek()) }).Label(b.T(tip)+" · "+label).Disabled(b.busy).
					Style(s.Position(s.Absolute), s.Right(4), s.Top(4), s.Width(26), s.Height(26), s.Radius(6),
						s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.TextColor(s.Palette.Accent)))
			})
		})
	})
}

type vaultSavedSecrets struct {
	password, seed       string
	hasPassword, hasSeed bool
}

type vaultSecretChange struct {
	password, seed             string
	removePassword, removeSeed bool
}

func (c vaultSecretChange) changed() bool {
	return c.password != "" || c.removePassword || c.seed != "" || c.removeSeed
}

func (b *vaultView) loadSavedSecrets(e service.PasswordEntry) vaultSavedSecrets {
	var saved vaultSavedSecrets
	if e.ID == "" {
		return saved
	}
	if e.HasPassword {
		if v, err := b.book.Password(e.ID); err == nil {
			saved.password, saved.hasPassword = v, true
		}
	}
	if e.HasTOTP {
		if v, err := b.book.SetupKey(e.ID); err == nil {
			saved.seed, saved.hasSeed = v, true
		}
	}
	return saved
}

func (sv vaultSavedSecrets) diff(pwdVal, seedVal string, removeSeedFlag bool) vaultSecretChange {
	var out vaultSecretChange
	if sv.hasPassword {
		if pwdVal == "" {
			out.removePassword = true
		} else if pwdVal != sv.password {
			out.password = pwdVal
		}
	} else if pwdVal != "" {
		out.password = pwdVal
	}
	if removeSeedFlag {
		out.removeSeed = true
	} else if sv.hasSeed {
		if seedVal == "" {
			out.removeSeed = true
		} else if seedVal != sv.seed {
			out.seed = seedVal
		}
	} else if seedVal != "" {
		out.seed = seedVal
	}
	return out
}

func (b *vaultView) editorCredentials(e service.PasswordEntry, fixed bool, saved vaultSavedSecrets, email, pwd, seed *ui.Signal[string], remove *ui.Signal[bool]) {
	prompt, seedHint := "", b.T("vaultSeedHint")
	if e.HasPassword && !saved.hasPassword {
		prompt = b.T("vaultKeep")
	}
	if e.HasTOTP && !saved.hasSeed {
		seedHint = b.T("vaultKeep")
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		if !fixed {
			b.field("vaultEmail", email, b.mask.Peek(), "", nil)
		}
		ui.Text(b.T("vaultCredentialsHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45))
		b.secretField("vaultPassword", pwd, prompt, nil)
		ui.Show(func() bool { return !remove.Get() }, func() {
			b.secretField("vaultSeed", seed, seedHint, nil)
		})
		if e.HasTOTP {
			b.seedActions(e, remove, seed, saved.seed)
		}
	})
}

func (b *vaultView) editor(e service.PasswordEntry, d *sheet) func() {
	fixed := e.AccountID != "" && vaultMatch(b.data.Peek(), e.Email) == e.AccountID
	saved := b.loadSavedSecrets(e)
	phone, recovery := ui.NewSignal(e.Phone), ui.NewSignal(e.RecoveryEmail)
	email, pwd, seed := ui.NewSignal(e.Email), ui.NewSignal(saved.password), ui.NewSignal(saved.seed)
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
	b.editorCredentials(e, fixed, saved, email, pwd, seed, remove)
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.42)))
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(line, s.Gap(10)).Children(func() {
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
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(11),
		s.Background(vaultSurface(.36)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.42))).Children(func() {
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
	return func() {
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
		b.saveEditor(d, e, draft, saved.diff(pwd.Peek(), seed.Peek(), remove.Peek()), original, next)
	}
}

func (b *vaultView) seedActions(e service.PasswordEntry, remove *ui.Signal[bool], seed *ui.Signal[string], savedSeed string) {
	confirm := b.Child()
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		kit.Checkbox(remove, b.T("vaultRemoveSeed")).Style(s.When(remove, s.TextColor(bad))).Disabled(b.busy).OnChange(func() {
			b.touch()
			if remove.Peek() {
				seed.Set("")
				return
			}
			seed.Set(savedSeed)
		})
		kit.Spacer()
		token := e.ID + "/setup"
		ui.ButtonBase().Style(s.Height(26), s.Gap(5), s.FontSize(12), s.TextColor(kit.TitleColor), s.Hover(s.Underline(true))).
			Label(b.T("vaultCopySeed")).Disabled(func() bool { return remove.Get() || seed.Get() != savedSeed || b.busy.Get() }).OnClick(func() {
			confirm.ConfirmDanger(b.T("vaultCopySeed"), b.T("vaultCopySeedHint"), b.T("commonConfirm"), func() {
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
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if e.ID != "" {
			kit.DialogQuietButton(b.T("commonDelete"), "trash-2", func() {
				confirm.ConfirmDanger(b.T("commonDelete"), b.T("vaultDelete", "email", b.email(e.Email)), b.T("commonDelete"), func() {
					if d.current() {
						b.mutate(d, func() error { return b.book.Delete(e.ID) })
					}
				})
			}).Style(s.TextColor(bad), s.Hover(s.Background(bad.Alpha(.09)), s.TextColor(bad))).Disabled(b.busy)
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.End)).Children(func() {
		kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Style(s.Height(32), s.FontSize(12.5)).Disabled(b.busy)
		kit.DialogPrimaryButton(b.T("vaultSave"), "check", save).Tooltip(b.T("accountsNoteShortcutHint")).Style(s.Height(32), s.FontSize(12.5)).Disabled(b.busy)
	})
}

func (b *vaultView) saveEntry(d *sheet, e service.PasswordEntry, secrets vaultSecretChange) {
	b.mutate(d, func() error { return b.writeEntry(e, secrets) })
}

func (b *vaultView) writeEntry(e service.PasswordEntry, secrets vaultSecretChange) error {
	if !b.book.IsOpen() {
		if err := b.book.OpenLocal(b.Ctx, true); err != nil {
			return err
		}
	}
	_, err := b.book.SaveEntry(e, secrets.password, secrets.seed, secrets.removePassword, secrets.removeSeed)
	return err
}

// 只改 Studio 备注无需创建或重写密码本。两者都修改时先校验并保存登录资料。
func (b *vaultView) saveEditor(d *sheet, before, draft service.PasswordEntry, secrets vaultSecretChange, old vaultNoteSource, next string) {
	if old.id == "" {
		draft.Note = next
	}
	updateBook := secrets.changed() || draft != before && (before.ID != "" || !draft.Empty())
	if old.id == "" || next == strings.TrimSpace(old.text) {
		if draft == before && old.id != "" && !updateBook {
			d.close()
			return
		}
		b.saveEntry(d, draft, secrets)
		return
	}
	var rows []service.PasswordEntry
	var noteErr error
	b.run(func() error {
		if updateBook {
			if err := b.writeEntry(draft, secrets); err != nil {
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
	options *kit.BrowserOptions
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
		options := b.BrowserOptions(env, "", "", false, b.mask.Peek())
		keys := []string{""}
		for _, k := range options.Keys {
			mode := options.Targets[k].Mode
			if mode == model.BrowserTargetManagedProfile || mode == model.BrowserTargetSystemProfile {
				keys = append(keys, k)
			}
		}
		options.Keys = keys
		done(&vaultProfiles{env, options})
	})
}

func (p *vaultProfiles) key(target model.BrowserLaunchTarget) string {
	for _, k := range p.options.Keys {
		if p.options.Targets[k] == target {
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
				p.options.Keys = append(p.options.Keys, k)
				p.options.Labels[k] = b.T("vaultStale")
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
	ui.Row().Style(line, s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MaxWidth(s.Percent(38))).Children(func() {
			kit.Icon("globe", 13).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(b.T("vaultProfile")).Style(s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
		})
		ui.Show(func() bool { return profiles.Get() != nil }, func() {
			o := profiles.Peek().options
			kit.DialogSelect(selected, o.Keys, func(k string) string {
				if k == "" {
					return label()
				}
				return o.Labels[k]
			}).Label(b.T("vaultProfile")).OnChange(b.touch).Disabled(b.busy).Style(stretch)
		}, func() {
			ui.Text(func() string {
				if selected.Get() == "missing" {
					return b.T("commonLoading")
				}
				return label()
			}).Style(stretch, s.FontSize(12.5), s.TextColor(s.Palette.Text), s.SingleLine(true)).TooltipTruncated()
			kit.DialogOutlineButton(b.T("vaultChoose"), "globe", func() { b.touch(); load() }).Style(s.Height(28), s.Padding(0, 10), s.FontSize(12)).Disabled(b.busy)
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
		draft := service.PasswordEntry{Profile: p.options.Targets[k], Email: strings.TrimSpace(email.Peek())}
		if link.Peek() {
			draft.AccountID = matching.Peek()
		}
		return service.PasswordProfile(p.env, draft)
	}
}
