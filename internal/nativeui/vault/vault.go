package vault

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
		ui.Text(label).Style(s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		input := ui.TextInput(value).Password(secret).Placeholder(hint).OnChange(b.touch)
		if secret {
			input.InputMethod(false)
		}
		if submit != nil {
			input.OnSubmit(submit)
		}
		input.Label(label).Disabled(b.busy).Style(s.Width(s.Fill), s.Height(34), s.Radius(9), s.FontSize(12.5))
		if key == "vaultMaster" || key == "vaultStatusName" || key == "vaultEmail" {
			input.AutoFocus()
		}
	})
}

type vaultView struct {
	*kit.Page
	book                         *service.PasswordBook
	window                       *ui.Context
	data                         *ui.Signal[*snapshot]
	dialog                       *ui.Signal[*sheet]
	copier                       secretCopier
	entries                      *ui.Signal[[]service.PasswordEntry]
	rows                         *ui.Memo[[]bookRow]
	browserConfig                *ui.Signal[*model.ExternalBrowserConfig]
	browserStates                *ui.Signal[*vaultBrowserSnapshot]
	proxyLabels                  *ui.Signal[map[string]service.PasswordProxyLabel]
	query, filter, issue         *ui.Signal[string]
	ready, busy, protected, mask *ui.Signal[bool]
	seconds                      *ui.Signal[int64]
	totalRows                    *ui.Memo[int]
	cancelBrowserRefresh         func()
	generation                   int
}

// View 渲染独立的密码本全页视图。
func View(p *kit.Page) {
	b := newVault(p, mygo.Clipboard)
	p.On("desktop_refresh account_list_updated config_updated external_control_action", func() {
		if b.ready.Peek() {
			b.refreshAccounts()
			b.loadVaultBrowsers()
		}
	})
	b.mount()
}

func newVault(p *kit.Page, clipboard Clipboard) *vaultView {
	win := ui.Current()
	return &vaultView{
		Page:          p,
		book:          service.DesktopPasswordBook(p.Svc),
		window:        win,
		data:          ui.NewSignal[*snapshot](nil),
		dialog:        ui.NewSignal[*sheet](nil),
		copier:        newSecretCopier(p, win, clipboard),
		entries:       ui.NewSignalFunc([]service.PasswordEntry(nil), nil),
		browserConfig: ui.NewSignal[*model.ExternalBrowserConfig](nil),
		browserStates: ui.NewSignal[*vaultBrowserSnapshot](nil),
		proxyLabels:   ui.NewSignalFunc(map[string]service.PasswordProxyLabel(nil), maps.Equal),
		query:         ui.NewSignal(""), filter: ui.NewSignal(""), issue: ui.NewSignal(""),
		busy: ui.NewSignal(false), ready: ui.NewSignal(false), protected: ui.NewSignal(false), mask: ui.NewSignal(p.Private),
	}
}

func (b *vaultView) openDialog(opts sheetOptions, build func(*sheet)) {
	if footer := opts.footer; footer != nil {
		opts.footer = func(d *sheet) {
			ui.Show(func() bool { return b.issue.Get() != "" }, b.issueBanner)
			footer(d)
		}
	}
	openSheet(b.Page, b.dialog, opts, build)
}

func (b *vaultView) dialogs() {
	mountSheetDialog(b.Page, b.dialog)
}

func (b *vaultView) countdown(seconds int64) string {
	return kit.FormatCountdown(b.Page, seconds)
}

func (b *vaultView) refreshAccounts() {
	cfg := b.Svc.GetConfig().ExternalBrowser
	b.browserConfig.Set(&cfg)
	b.data.Set(&snapshot{accounts: b.Svc.GetAccounts()})
}

func (b *vaultView) mount() {
	b.totalRows = ui.NewMemo(func() int {
		return len(bookRows(b.data.Get(), b.entries.Get(), "", "", b.PasswordAccountID))
	})
	b.rows = ui.NewMemoFunc(func() []bookRow {
		return bookRows(b.data.Get(), b.entries.Get(), b.query.Get(), b.filter.Get(), b.PasswordAccountID)
	}, slices.Equal[[]bookRow])
	ui.OnCleanup(b.release)
	ui.OnCleanup(b.eraseCopy)
	ui.OnCleanup(b.stopBrowserRefresh)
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
	b.watchVaultBrowsers()
	b.AccountManagerHeader(func() {
		ui.Show(b.ready.Get, func() {
			ui.Dynamic(func() {
				masked := b.mask.Get()
				key, icon := "privacyModeOff", "eye"
				if masked {
					key, icon = "privacyModeOn", "eye-off"
				}
				kit.IconButton(icon, b.T(key), func() {
					if b.Private {
						b.Navigate("privacy")
						return
					}
					b.mask.Set(!b.mask.Peek())
				}).Style(s.When(masked, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12))))
			})
			kit.DialogQuietButton(b.T("vaultAccess"), "shield-check", b.accessDialog).Style(s.FontSize(12)).Disabled(b.busy)
			ui.Show(b.protected.Get, func() { kit.DialogQuietButton(b.T("vaultLock"), "lock", b.lock).Style(s.FontSize(12)) })
		})
	})
	ui.Show(b.ready.Get, func() {
		b.toolbarBook()
		b.credentialTable()
		ui.Row().Style(line, s.Gap(6), s.Padding(0, 2)).Children(func() {
			kit.Icon("shield-check", 12).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.72))
			ui.Text(b.T("vaultCopyHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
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
	// 删除或重命名了当前筛选下的最后一条记录时，退回全部状态，保留搜索词。
	ui.WatchFunc(b.entries.Get, func(entries, _ []service.PasswordEntry) {
		key := b.filter.Peek()
		if key != "" && !slices.ContainsFunc(entries, func(e service.PasswordEntry) bool {
			return key == vaultFilterCooling && e.CoolingDays > 0 || key == "status:"+norm(e.Status)
		}) {
			b.filter.Set("")
		}
	}, nil)
	bar := ui.Row().Style(line, s.Wrap(true), s.Gap(8))
	width := b.BodySize(bar)
	bar.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Height(34), s.Padding(0, 8, 0, 2), s.Radius(9), s.FocusWithin(s.BorderColor(s.Palette.Accent)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(s.Palette.Surface),
			s.Grow(1), s.MinWidth(200), s.MaxWidth(380)).Children(func() {
			input := ui.SearchField(b.query).Password(b.mask.Get).Placeholder(b.T("vaultSearch")).OnChange(b.touch)
			input.Label(b.T("vaultSearch")).Style(stretch, s.Height(30), s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(12.5))
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
			ui.Text(func() string {
				shown, total := len(b.rows.Get()), b.totalRows.Get()
				if shown != total {
					return strconv.Itoa(shown) + " / " + strconv.Itoa(total)
				}
				return strconv.Itoa(total)
			}).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(1, 6), s.Radius(6),
				s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.65) }), s.NoShrink(true))
		})
		b.vaultFilterChips()
		kit.Spacer()
		ui.DynamicOn(func() bool { w := width.Get().Width; return w > 0 && w < 1020 }, func(compact bool) {
			if compact {
				kit.IconButton("sparkles", b.T("browserAiAssistBtn"), b.copyBrowserPrompt).
					Tooltip(b.BrowserSetupPrompt().Title).Disabled(b.busy).
					Style(s.Width(34), s.Height(34), s.Radius(9), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)),
						s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted),
						s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.38)), s.TextColor(s.Palette.Accent)))
				return
			}
			kit.DialogQuietButton(b.T("browserAiAssistBtn"), "sparkles", b.copyBrowserPrompt).
				Tooltip(b.BrowserSetupPrompt().Title).Disabled(b.busy).
				Style(s.Height(34), s.Padding(0, 10), s.Radius(9), s.FontSize(12))
		})
		kit.DialogPrimaryButton(b.T("vaultAdd"), "plus", func() { b.edit(service.PasswordEntry{}) }).Style(s.Height(34), s.FontSize(12.5)).Disabled(b.busy)
	})
}

func (b *vaultView) vaultFilterChips() {
	ui.Dynamic(func() {
		entries := b.entries.Get()
		statuses := vaultStatuses(entries)
		var cooling int
		for _, e := range entries {
			if e.CoolingDays > 0 {
				cooling++
			}
		}
		if len(statuses) == 0 && cooling == 0 {
			return
		}
		keys := []string{""}
		labels := map[string]string{"": b.T("commonAll")}
		if cooling > 0 {
			keys = append(keys, vaultFilterCooling)
			labels[vaultFilterCooling] = b.T("vaultCooling") + " (" + strconv.Itoa(cooling) + ")"
		}
		for _, name := range statuses {
			key := "status:" + norm(name)
			keys = append(keys, key)
			labels[key] = b.statusLabel(name)
		}
		if len(statuses) > 3 {
			kit.DialogSelect(b.filter, keys, func(key string) string { return labels[key] }).Label(b.T("vaultStatus")).Tooltip(b.T("vaultStatus")).
				Style(s.Width(190), s.FontSize(12), s.When(func() bool { return b.filter.Get() != "" }, s.BorderColor(s.Palette.Accent)))
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true), s.MaxWidth(s.Fill)).Children(func() {
			for _, key := range keys {
				label, tone := labels[key], s.Palette.Accent
				if key == vaultFilterCooling {
					tone = warn
				}
				active := func() bool { return b.filter.Get() == key }
				ui.ButtonBase().Label(label).Checked(active).OnClick(func() {
					if b.filter.Peek() == key {
						b.filter.Set("")
						return
					}
					b.filter.Set(key)
				}).Style(vaultQuietPill, s.Height(28), s.Padding(0, 9), s.FontSize(11.5), s.Radius(8), s.When(active, s.TextColor(tone), s.BorderColor(tone.Alpha(.35)), s.Background(tone.Alpha(.10)))).Children(func() {
					if key == vaultFilterCooling {
						kit.Icon("clock", 12)
						ui.Text(strconv.Itoa(cooling))
						return
					}
					ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(112)).TruncateMiddle().TooltipTruncated()
				}).Tooltip(label)
			}
		})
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
	b.stopBrowserRefresh()
	b.dialog.Set(nil)
	b.query.Set("")
	b.filter.Set("")
	b.entries.Set(nil)
	b.data.Set(nil)
	b.browserConfig.Set(nil)
	b.browserStates.Set(nil)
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
	master, repeat := ui.NewSignal(""), ui.NewSignal("")
	var save func()
	var removeAccess func()
	b.openDialog(sheetOptions{
		title: b.T("vaultAccess"), icon: "shield-check", width: 460, footerBetween: true,
		footer: func(d *sheet) {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if b.protected.Peek() {
					kit.DialogQuietButton(b.T("vaultRemoveAccess"), "lock-open", func() {
						if removeAccess != nil {
							removeAccess()
						}
					}).Style(s.TextColor(bad), s.Hover(s.Background(bad.Alpha(.09)), s.TextColor(bad))).Disabled(b.busy)
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Style(s.Height(32), s.FontSize(12.5)).Disabled(b.busy)
				kit.DialogPrimaryButton(b.T("commonSave"), "check", func() {
					if save != nil {
						save()
					}
				}).Style(s.Height(32), s.FontSize(12.5)).Disabled(func() bool { return b.busy.Get() || master.Get() == "" || repeat.Get() == "" })
			})
		},
	}, func(d *sheet) {
		confirm := b.Child()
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
		save = func() {
			if master.Peek() == "" {
				return
			}
			if master.Peek() != repeat.Peek() {
				b.issue.Set(b.T("vaultMismatch"))
				return
			}
			apply(master.Peek())
		}
		removeAccess = func() {
			confirm.ConfirmDanger(b.T("vaultRemoveAccess"), b.T("vaultNoAccessHint"), b.T("commonConfirm"), func() {
				if d.current() {
					apply("")
				}
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(9, 12), s.Gap(8), s.Radius(10), s.Align(s.Start),
			s.Background(vaultSurface(.42)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.40))).Children(func() {
			kit.Icon("info", 14).Style(s.TextColor(kit.TitleColor), s.MarginTop(2))
			ui.Text(b.T("vaultWarning")).Style(stretch, s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		})
		b.field("vaultMaster", master, true, "", nil)
		b.field("vaultRepeat", repeat, true, "", save)
	})
}
