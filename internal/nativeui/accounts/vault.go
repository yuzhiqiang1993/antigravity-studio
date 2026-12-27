package accounts

import (
	"maps"
	"slices"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func vaultErrorKey(err error) string {
	switch err {
	case service.ErrBookMaster:
		return "vaultMaster"
	case service.ErrBookUnlock:
		return "vaultUnlockError"
	case service.ErrBookEmail:
		return "vaultEmailError"
	case service.ErrBookRecovery:
		return "vaultRecoveryError"
	case service.ErrBookKeyring:
		return "vaultKeyringError"
	case service.ErrBookPassword:
		return "vaultPasswordError"
	case service.ErrBookSeed:
		return "vaultSeedError"
	case service.ErrBookProfile:
		return "vaultProfileError"
	case service.ErrBookCooling:
		return "vaultCoolingInvalid"
	default:
		return "vaultStorageError"
	}
}

func (b *vaultView) field(key string, value *ui.Signal[string], secret bool, hint string, submit func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		label := b.T(key)
		ui.Text(label).Style(s.FontWeight(s.Medium), s.FontSize(12))
		input := ui.TextInput(value).Password(secret).Placeholder(hint).OnChange(b.touch)
		if secret {
			input.InputMethod(false)
		}
		if submit != nil {
			input.OnSubmit(submit)
		}
		input.Label(label).Disabled(b.busy).Style(s.Width(s.Fill), s.Height(34))
	})
}

type vaultView struct {
	*page
	book                         *service.PasswordBook
	clipboard                    vaultClipboard
	window                       *ui.Context
	entries                      *ui.Signal[[]service.PasswordEntry]
	rows                         *ui.Memo[[]bookRow]
	browserConfig                *ui.Signal[*model.ExternalBrowserConfig]
	proxyLabels                  *ui.Signal[map[string]service.PasswordProxyLabel]
	query, issue                 *ui.Signal[string]
	copied                       *ui.Signal[string]
	ready, busy, protected, mask *ui.Signal[bool]
	seconds                      *ui.Signal[int64]
	clearCopy                    func()
	generation                   int
}

func Passwords(p *kit.Page) {
	b := newVault(p, mygo.Clipboard)
	p.On("desktop_refresh account_list_updated config_updated", func() {
		if b.ready.Peek() {
			b.refreshAccounts()
		}
	})
	b.mount()
}

func newVault(p *kit.Page, clipboard vaultClipboard) *vaultView {
	return &vaultView{
		page: newPage(p), book: service.DesktopPasswordBook(p.Svc), window: ui.Current(), clipboard: clipboard,
		entries:       ui.NewSignalFunc([]service.PasswordEntry(nil), nil),
		browserConfig: ui.NewSignal[*model.ExternalBrowserConfig](nil),
		proxyLabels:   ui.NewSignalFunc(map[string]service.PasswordProxyLabel(nil), maps.Equal),
		copied:        ui.NewSignal(""),
		query:         ui.NewSignal(""), issue: ui.NewSignal(""), busy: ui.NewSignal(false), ready: ui.NewSignal(false), protected: ui.NewSignal(false), mask: ui.NewSignal(p.Private),
	}
}

func (b *vaultView) refreshAccounts() {
	cfg := b.Svc.GetConfig().ExternalBrowser
	b.browserConfig.Set(&cfg)
	d := &snapshot{}
	for _, a := range b.Svc.GetAccounts() {
		d.accounts = append(d.accounts, &entry{AccountInfo: a})
	}
	b.data.Set(d)
}

func (b *vaultView) mount() {
	b.rows = ui.NewMemoFunc(func() []bookRow {
		return bookRows(b.data.Get(), b.entries.Get(), b.query.Get(), b.PasswordAccountID)
	}, slices.Equal[[]bookRow])
	ui.OnCleanup(b.release)
	ui.OnCleanup(b.eraseCopy)
	ui.OnCleanup(service.OnDesktopWindowHideOrMinimize(b.Svc, b.lock, b.hideBook))
	ui.OnCleanup(mygo.Power.OnLockScreen(b.lock))
	ui.OnCleanup(mygo.Power.OnSuspend(b.lock))
	ui.Watch(func() *model.ExternalBrowserConfig {
		if b.ready.Get() && !b.mask.Get() {
			return b.browserConfig.Get()
		}
		return nil
	}, b.loadProxyLabels)
	ui.Watch(b.window.WindowHidden().Get, func(hidden, previous bool) {
		// 其他窗口完全遮挡也会触发 WindowHidden，只在确实锁库后恢复本机访问。
		if !hidden && previous && !b.ready.Peek() && !b.protected.Peek() {
			b.openBook("")
		}
	})
	b.AccountManagerHeader(func() {
		ui.Show(b.ready.Get, func() {
			ui.Dynamic(func() {
				key, icon := "privacyModeOff", "eye"
				if b.mask.Get() {
					key, icon = "privacyModeOn", "eye-off"
				}
				kit.IconButton(icon, b.T(key), func() { b.mask.Set(!b.mask.Peek()) })
			})
			kit.DialogOutlineButton(b.T("vaultAccess"), "shield-check", b.accessDialog).Disabled(b.busy)
			ui.Show(b.protected.Get, func() { kit.DialogOutlineButton(b.T("vaultLock"), "lock", b.lock) })
		})
	})
	ui.Show(b.ready.Get, func() {
		b.toolbarBook()
		b.credentialTable()
		ui.Text(b.T("vaultCopyHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Show(func() bool { return b.protected.Get() || !b.busy.Get() }, b.unlockBar, func() { kit.Muted(b.T("commonLoading")) })
	})
	ui.Show(func() bool { return b.issue.Get() != "" && b.dialog.Get() == nil }, b.issueBanner)
	b.dialogs()
	b.Post(func() {
		if !b.window.WindowHidden().Peek() {
			b.openBook("")
		}
	})
}

func (b *vaultView) toolbarBook() {
	ui.Row().Style(line, kit.DialogSoftCardStyle, s.Wrap(true)).Children(func() {
		kit.Icon("search", 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.Dynamic(func() {
			ui.TextInput(b.query).Search().Password(b.mask.Get()).Placeholder(b.T("vaultSearch")).Label(b.T("vaultSearch")).OnChange(b.touch).Style(stretch, s.MinWidth(130), s.Height(32))
		})
		ui.Text(func() string {
			return b.T("vaultTitle") + " · " + strconv.Itoa(len(b.rows.Get()))
		}).Style(secondary)
		kit.DialogOutlineButton(b.T("browserAiAssistBtn"), "sparkles", b.copyBrowserPrompt).Tooltip(b.BrowserSetupPrompt().Title).Disabled(b.busy)
		kit.DialogPrimaryButton(b.T("vaultAdd"), "plus", func() { b.edit(service.PasswordEntry{}) }).Disabled(b.busy)
	})
}

func (b *vaultView) release() {
	b.generation++
	b.book.Lock()
}

func (b *vaultView) lock() {
	b.eraseCopy()
	b.hideBook()
}

func (b *vaultView) hideBook() {
	b.release()
	b.dialog.Set(nil)
	b.query.Set("")
	b.entries.Set(nil)
	b.data.Set(nil)
	b.browserConfig.Set(nil)
	b.issue.Set("")
	b.busy.Set(false)
	b.ready.Set(false)
}

func (b *vaultView) issueBanner() {
	ui.Row().Role(ui.RoleAlert).Style(kit.DialogBannerStyle(bad), s.Align(s.Center), s.Padding(9, 12), s.Gap(8)).Children(func() {
		kit.Icon("circle-alert", 14).Style(s.TextColor(bad))
		ui.Text(b.issue.Get).Style(stretch, s.FontSize(12), s.LineHeight(1.5), s.TextColor(bad))
	})
}

func (b *vaultView) touch() {
	b.issue.Set("")
}

func (b *vaultView) run(work func() error, done func()) {
	if b.busy.Peek() {
		return
	}
	b.touch()
	b.busy.Set(true)
	generation := b.generation
	b.Load("vault", work, func(err error) {
		if generation != b.generation {
			return
		}
		b.busy.Set(false)
		if err != nil {
			if err == service.ErrBookMaster && !b.protected.Peek() {
				b.protected.Set(true)
				return
			}
			b.issue.Set(b.T(vaultErrorKey(err)))
			return
		}
		if done != nil {
			done()
		}
	})
}

// 未保存过资料时只展示已有账号。创建本机密钥推迟到首次保存。
func (b *vaultView) openBook(master string) {
	var rows []service.PasswordEntry
	b.run(func() error {
		exists, err := b.book.Exists()
		if err != nil || !exists {
			if master != "" {
				return service.ErrBookUnlock
			}
			return err
		}
		if master != "" {
			err = b.book.Unlock(b.Ctx, master, false)
		} else {
			err = b.book.OpenLocal(b.Ctx, false)
		}
		if err != nil {
			return err
		}
		rows, err = b.book.List()
		return err
	}, func() {
		b.refreshAccounts()
		b.entries.Set(rows)
		b.ready.Set(true)
	})
}

func (b *vaultView) unlockBar() {
	ui.Column().Style(stretch, s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(kit.DialogCardStyle, s.Width(400), s.MaxWidth(s.Fill), s.Padding(24), s.Gap(14)).Children(func() {
			master := ui.NewSignal("")
			ui.OnCleanup(func() { master.Set("") })
			unlock := func() {
				value := master.Peek()
				if b.protected.Peek() && value == "" {
					return
				}
				master.Set("")
				b.openBook(value)
			}
			ui.Row().Style(line).Children(func() {
				kit.Icon("lock", 17).Style(s.TextColor(kit.TitleColor))
				ui.Text(b.T("vaultTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(15))
			})
			ui.Show(b.protected.Get, func() {
				b.field("vaultMaster", master, true, b.T("vaultMaster"), unlock)
			})
			kit.DialogPrimaryButton(b.T("vaultUnlock"), "lock-open", unlock).Disabled(func() bool { return b.busy.Get() || b.protected.Get() && master.Get() == "" })
		})
	})
}

func (b *vaultView) accessDialog() {
	b.touch()
	b.openDialog(sheetOptions{title: b.T("vaultAccess"), icon: "shield-check", width: 470}, func(d *sheet) {
		confirm := b.Child()
		master, repeat := ui.NewSignal(""), ui.NewSignal("")
		ui.OnCleanup(func() { master.Set(""); repeat.Set("") })
		apply := func(value string) {
			b.run(func() error {
				if !b.book.IsOpen() {
					return b.book.Unlock(b.Ctx, value, true)
				}
				return b.book.ChangeProtection(b.Ctx, value)
			}, func() {
				b.protected.Set(value != "")
				d.close()
			})
		}
		save := func() {
			if master.Peek() == "" {
				return
			}
			if master.Peek() != repeat.Peek() {
				b.issue.Set(b.T("vaultMismatch"))
				return
			}
			apply(master.Peek())
		}
		ui.Text(b.T("vaultWarning")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45))
		b.field("vaultMaster", master, true, "", nil)
		b.field("vaultRepeat", repeat, true, "", save)
		ui.Show(func() bool { return b.issue.Get() != "" }, b.issueBanner)
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			if b.protected.Peek() {
				kit.DialogOutlineButton(b.T("vaultRemoveAccess"), "lock-open", func() {
					confirm.Confirm(b.T("vaultRemoveAccess"), b.T("vaultNoAccessHint"), func() {
						if d.current() {
							apply("")
						}
					})
				}).Disabled(b.busy)
			}
			kit.Spacer()
			kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Disabled(b.busy)
			kit.DialogPrimaryButton(b.T("commonSave"), "check", save).Disabled(func() bool { return b.busy.Get() || master.Get() == "" || repeat.Get() == "" })
		})
	})
}
