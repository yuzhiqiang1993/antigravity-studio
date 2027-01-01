package vault

import (
	"cmp"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// PreviewHost 为账号列表等外部视图托管原地密码本预览弹窗，不耦合调用方页面状态。
type PreviewHost struct {
	dialog    *ui.Signal[*sheet]
	Book      func() *service.PasswordBook
	Clipboard Clipboard
}

// NewPreviewHost 创建独立的原地密码本预览宿主。
func NewPreviewHost() *PreviewHost {
	return &PreviewHost{dialog: ui.NewSignal[*sheet](nil)}
}

// Mount 在宿主页面中挂载原地预览弹窗容器。
func (h *PreviewHost) Mount(p *kit.Page) {
	mountSheetDialog(p, h.dialog)
}

// HasOpenDialog 返回当前是否有原地密码本弹窗处于打开状态。
func (h *PreviewHost) HasOpenDialog() bool {
	return h != nil && h.dialog.Peek() != nil
}

func (h *PreviewHost) resolveBook(p *kit.Page) *service.PasswordBook {
	if h.Book != nil {
		return h.Book()
	}
	if p.Svc == nil {
		return nil
	}
	return service.DesktopPasswordBook(p.Svc)
}

func (h *PreviewHost) resolveClipboard() Clipboard {
	if h.Clipboard != nil {
		return h.Clipboard
	}
	return mygo.Clipboard
}

func findVaultAccountEntry(entries []service.PasswordEntry, acc model.AccountInfo) (service.PasswordEntry, bool) {
	email := norm(acc.Profile.Email)
	for _, item := range entries {
		if item.ID != "" && !item.Empty() && email != "" && norm(item.Email) == email {
			return item, true
		}
	}
	for _, item := range entries {
		if item.ID != "" && !item.Empty() && acc.ID != "" && item.AccountID == acc.ID {
			return item, true
		}
	}
	return service.PasswordEntry{}, false
}

// Open 在账号已收录于密码本时原地弹窗展示，未收录时跳转到密码本页定位该账号。
func (h *PreviewHost) Open(p *kit.Page, acc model.AccountInfo, launchBrowser func(opened func())) {
	jump := func() { p.Jump("passwords", kit.Destination{PasswordAccountID: acc.ID}) }
	book := h.resolveBook(p)
	if book == nil {
		jump()
		return
	}
	var found *service.PasswordEntry
	var needMaster bool
	p.Load("vault-preview", func() error {
		exists, err := book.Exists()
		if err != nil || !exists {
			return err
		}
		if err := book.OpenLocal(p.Ctx, false); err != nil {
			if err == service.ErrBookMaster {
				needMaster = true
				return nil
			}
			return err
		}
		rows, err := book.List()
		if err != nil {
			book.Lock()
			return err
		}
		if item, ok := findVaultAccountEntry(rows, acc); ok {
			found = &item
			return nil
		}
		book.Lock()
		return nil
	}, func(err error) {
		if err != nil {
			book.Lock()
			p.Toast(p.T(vaultErrorKey(err)))
			return
		}
		if needMaster {
			h.showDialog(p, acc, book, nil, launchBrowser)
			return
		}
		if found == nil {
			jump()
			return
		}
		h.showDialog(p, acc, book, found, launchBrowser)
	})
}

type vaultPreview struct {
	page          *kit.Page
	account       model.AccountInfo
	book          *service.PasswordBook
	window        *ui.Context
	sheet         *sheet
	copier        secretCopier
	launchBrowser func(opened func())
	record        *ui.Signal[*service.PasswordEntry]
	mask          *ui.Signal[bool]
	busy          *ui.Signal[bool]
	issue         *ui.Signal[string]
	seconds       *ui.Signal[int64]
}

func (vp *vaultPreview) lockAndClose() {
	vp.copier.erase()
	vp.book.Lock()
	if vp.sheet != nil {
		vp.sheet.close()
	}
}

func (h *PreviewHost) showDialog(p *kit.Page, acc model.AccountInfo, book *service.PasswordBook, initial *service.PasswordEntry, launchBrowser func(opened func())) {
	win := ui.Current()
	vp := &vaultPreview{
		page:          p,
		account:       acc,
		book:          book,
		window:        win,
		copier:        newSecretCopier(p, win, h.resolveClipboard()),
		launchBrowser: launchBrowser,
		record:        ui.NewSignal(initial),
		mask:          ui.NewSignal(p.Private),
		busy:          ui.NewSignal(false),
		issue:         ui.NewSignal(""),
		seconds:       ui.NewSignal(win.Now().Unix()),
	}
	openSheet(p, h.dialog, sheetOptions{
		title: p.T("vaultTitle"),
		subtitleView: func() {
			ui.Text(func() string {
				if vp.mask.Get() || vp.record.Get() == nil {
					return kit.MaskEmail(acc.Profile.Email)
				}
				return acc.Profile.Email
			}).Style(secondary).TruncateMiddle().TooltipTruncated()
		},
		icon:          "key-round",
		width:         540,
		footerBetween: true,
		footer:        vp.footerView,
	}, func(d *sheet) {
		vp.sheet = d
		vp.bindLifecycle()
		vp.startClock()
		ui.DynamicOn(vp.record.Get, func(rec *service.PasswordEntry) {
			if rec == nil {
				vp.unlockView(d)
				return
			}
			vp.detailView(*rec)
		})
	})
}

func (vp *vaultPreview) bindLifecycle() {
	ui.OnCleanup(func() {
		vp.copier.erase()
		vp.book.Lock()
	})
	if vp.page.Svc != nil {
		ui.OnCleanup(service.OnDesktopWindowHideOrMinimize(vp.page.Svc, vp.lockAndClose, vp.lockAndClose))
	}
	ui.OnCleanup(mygo.Power.OnLockScreen(vp.lockAndClose))
	ui.OnCleanup(mygo.Power.OnSuspend(vp.lockAndClose))
}

func (vp *vaultPreview) startClock() {
	ui.Effect(func() {
		rec := vp.record.Get()
		if vp.window.WindowHidden().Get() || rec == nil || !(rec.CoolingDays > 0 || (rec.HasTOTP && !vp.mask.Get())) {
			return
		}
		var cancel, tick func()
		tick = func() {
			now := vp.window.Now()
			vp.seconds.Set(now.Unix())
			cancel = vp.window.After(time.Second-time.Duration(now.Nanosecond()), tick)
		}
		cancel = vp.window.After(0, tick)
		ui.OnCleanup(func() { cancel() })
	})
}

func (vp *vaultPreview) openBrowser(rec service.PasswordEntry) {
	if vp.launchBrowser == nil {
		return
	}
	launch := func(resetCooling bool) {
		vp.launchBrowser(func() {
			if !resetCooling || !vp.book.IsOpen() || vp.sheet == nil || !vp.sheet.current() {
				return
			}
			next := rec
			next.CoolingStart = vp.window.Now().Unix()
			vp.busy.Set(true)
			var saved service.PasswordEntry
			vp.page.Load("vault-preview-cooling", func() error {
				var err error
				saved, err = vp.book.Save(next, "", "", false)
				return err
			}, func(err error) {
				vp.busy.Set(false)
				if err == nil && vp.sheet != nil && vp.sheet.current() {
					vp.record.Set(&saved)
				}
			})
		})
	}
	now := vp.window.Now().Unix()
	end := rec.CoolingEnd()
	if now < rec.CoolingStart || now >= end {
		launch(false)
		return
	}
	email := cmp.Or(vp.account.Profile.Email, rec.Email)
	if vp.mask.Peek() {
		email = kit.MaskEmail(email)
	}
	body := email + "\n" + vp.page.T("vaultCoolingConfirm", "time", kit.FormatCountdown(vp.page, end-now), "days", strconv.Itoa(rec.CoolingDays))
	vp.page.Confirm(vp.page.T("vaultCoolingActive"), body, func() {
		if vp.sheet == nil || !vp.sheet.current() {
			return
		}
		launch(true)
	})
}

func (vp *vaultPreview) footerView(d *sheet) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true)).Children(func() {
		ui.Show(func() bool { return vp.record.Get() != nil }, func() {
			ui.Dynamic(func() {
				key, icon := "privacyModeOff", "eye"
				if vp.mask.Get() {
					key, icon = "privacyModeOn", "eye-off"
				}
				kit.IconButton(icon, vp.page.T(key), func() { vp.mask.Set(!vp.mask.Peek()) })
			})
			kit.DialogOutlineButton(vp.page.T("browserActionOpenBrowser"), "globe", func() {
				if rec := vp.record.Peek(); rec != nil {
					vp.openBrowser(*rec)
				}
			}).Disabled(func() bool { return vp.busy.Get() || vp.page.Busy("browser-open") })
		})
		kit.DialogQuietButton(vp.page.T("vaultTitle"), "external-link", func() {
			d.close()
			vp.page.Jump("passwords", kit.Destination{PasswordAccountID: vp.account.ID})
		})
	})
	kit.DialogOutlineButton(vp.page.T("commonClose"), "", d.close)
}

func (vp *vaultPreview) unlockView(d *sheet) {
	master := ui.NewSignal("")
	ui.OnCleanup(func() { master.Set("") })
	submit := func() {
		secret := master.Peek()
		if vp.busy.Peek() || secret == "" {
			return
		}
		master.Set("")
		vp.issue.Set("")
		vp.busy.Set(true)
		var matched *service.PasswordEntry
		vp.page.Load("vault-preview-unlock", func() error {
			if err := vp.book.Unlock(vp.page.Ctx, secret, false); err != nil {
				return err
			}
			rows, err := vp.book.List()
			if err != nil {
				vp.book.Lock()
				return err
			}
			if item, ok := findVaultAccountEntry(rows, vp.account); ok {
				matched = &item
				return nil
			}
			vp.book.Lock()
			return nil
		}, func(err error) {
			vp.busy.Set(false)
			if !d.current() {
				return
			}
			if err != nil {
				vp.issue.Set(vp.page.T(vaultErrorKey(err)))
				return
			}
			if matched == nil {
				d.close()
				vp.page.Jump("passwords", kit.Destination{PasswordAccountID: vp.account.ID})
				return
			}
			vp.record.Set(matched)
		})
	}
	ui.Column().Style(kit.DialogCardStyle, s.Gap(12)).Children(func() {
		ui.Text(vp.page.T("vaultMaster")).Style(s.FontWeight(s.Medium), s.FontSize(12))
		ui.TextInput(master).Password(true).InputMethod(false).Placeholder(vp.page.T("vaultMaster")).
			OnChange(func() { vp.issue.Set("") }).OnSubmit(submit).
			Label(vp.page.T("vaultMaster")).Disabled(vp.busy).Style(s.Width(s.Fill), s.Height(34)).AutoFocus()
		ui.Show(func() bool { return vp.issue.Get() != "" }, func() {
			ui.Text(vp.issue.Get).Style(kit.DialogBannerStyle(bad))
		})
		ui.Row().Style(line, s.Justify(s.End)).Children(func() {
			kit.DialogPrimaryButton(vp.page.T("vaultUnlock"), "lock-open", submit).Disabled(func() bool { return vp.busy.Get() || master.Get() == "" })
		})
	})
}

func (vp *vaultPreview) detailView(rec service.PasswordEntry) {
	email := cmp.Or(vp.account.Profile.Email, rec.Email)
	note := cmp.Or(value(vp.account.CustomNote), rec.Note)
	ui.Column().Style(kit.DialogCardStyle, s.Gap(10)).Children(func() {
		vp.copyRow("vaultEmail", "vaultCopyEmail", func() string {
			if vp.mask.Get() {
				return kit.MaskEmail(email)
			}
			return email
		}, func() (string, error) { return email, nil }, false)
		if rec.HasPassword {
			vp.copyRow("vaultPassword", "vaultCopyPassword", func() string {
				if vp.mask.Get() {
					return "••••••••"
				}
				val, err := vp.book.Password(rec.ID)
				if err != nil {
					return "—"
				}
				return val
			}, func() (string, error) { return vp.book.Password(rec.ID) }, true)
		}
		if rec.HasTOTP {
			vp.totpRow(rec)
		}
	})
	hasExtra := rec.Phone != "" || rec.RecoveryEmail != "" || rec.Status != "" || rec.CoolingEnd() > 0 || note != ""
	if hasExtra {
		ui.Column().Style(kit.DialogCardStyle, s.Gap(10)).Children(func() {
			if rec.Phone != "" {
				vp.copyRow("vaultPhone", "vaultPhone", func() string {
					if vp.mask.Get() {
						return maskedPhone(rec.Phone)
					}
					return oneLine(rec.Phone)
				}, func() (string, error) { return rec.Phone, nil }, false)
			}
			if rec.RecoveryEmail != "" {
				vp.copyRow("vaultRecovery", "vaultRecovery", func() string {
					if vp.mask.Get() {
						return kit.MaskEmail(rec.RecoveryEmail)
					}
					return oneLine(rec.RecoveryEmail)
				}, func() (string, error) { return rec.RecoveryEmail, nil }, false)
			}
			if rec.Status != "" || rec.CoolingEnd() > 0 {
				vp.statusRow(rec)
			}
			if note != "" {
				vp.copyRow("vaultNote", "vaultNote", func() string {
					if vp.mask.Get() {
						return "••••••"
					}
					return oneLine(note)
				}, func() (string, error) { return note, nil }, false)
			}
		})
	}
	ui.Show(func() bool { return vp.issue.Get() != "" }, func() {
		ui.Text(vp.issue.Get).Style(kit.DialogBannerStyle(bad))
	})
	ui.Text(vp.page.T("vaultCopyHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func (vp *vaultPreview) copyRow(labelKey, token string, display func() string, read func() (string, error), monoFont bool) {
	highlight := s.Background(s.Palette.Accent.Alpha(.14))
	ui.Row().Style(line, s.Gap(10)).Children(func() {
		ui.Text(vp.page.T(labelKey)).Style(s.Width(112), s.MaxWidth(s.Percent(32)), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
		btn := ui.ButtonBase().Group().Label(vp.page.T(labelKey)).Tooltip(vp.page.T("vaultClickToCopy")).Style(
			stretch, s.Height(30), s.Padding(0, 10), s.Gap(8), s.Radius(8), s.Align(s.Center),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }),
			s.Cursor(s.CursorPointer), s.Hover(highlight), s.FocusVisible(highlight),
			s.Pressed(s.Background(s.Palette.Accent.Alpha(.22))), feedback,
		).OnClick(func() {
			text, err := read()
			if err != nil {
				vp.issue.Set(vp.page.T(vaultErrorKey(err)))
				return
			}
			vp.copier.copySecret(text, token)
		})
		btn.Children(func() {
			ui.Text(display).AccessHidden(true).Style(stretch, s.SingleLine(true), s.FontSize(12.5), s.FontWeight(s.Medium), s.When(monoFont, s.Font("monospace")))
			vp.copier.feedback(token, func() {
				kit.Icon("copy", 14).Style(s.TextColor(kit.TitleColor), s.Opacity(.55), s.GroupHover(s.Opacity(1)), feedback)
			})
		})
	})
}

func (vp *vaultPreview) totpRow(rec service.PasswordEntry) {
	read := func() (string, error) {
		code, _, err := vp.book.Code(rec.ID, vp.window.Now())
		return code, err
	}
	period := ui.NewMemo(func() int64 { return vp.seconds.Get() / 30 })
	ui.Row().Style(line, s.Gap(10)).Children(func() {
		ui.Text(vp.page.T("vaultSeed")).Style(s.Width(112), s.MaxWidth(s.Percent(32)), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
		ui.ButtonBase().Group().Label(vp.page.T("vaultCopyCode")).Tooltip(vp.page.T("vaultClickToCopy")).Style(
			stretch, s.Height(32), s.Padding(0, 10), s.Gap(8), s.Radius(8), s.Align(s.Center),
			kit.StatusTone(s.Palette.Accent), s.BorderWidth(1),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Accent.Alpha(.16))),
			s.Pressed(s.Background(s.Palette.Accent.Alpha(.24))), feedback,
		).OnClick(func() {
			text, err := read()
			if err != nil {
				vp.issue.Set(vp.page.T(vaultErrorKey(err)))
				return
			}
			vp.copier.copySecret(text, "vaultCopyCode")
		}).Children(func() {
			kit.Icon("shield-check", 14)
			ui.Text(func() string {
				if vp.mask.Get() {
					return "••••••"
				}
				period.Get()
				code, err := read()
				if err != nil {
					return "—"
				}
				return code
			}).AccessHidden(true).Style(stretch, s.SingleLine(true), s.Font("monospace"), s.FontSize(13), s.FontWeight(s.Semibold), s.LetterSpacing(1.2))
			ui.Show(func() bool { return !vp.mask.Get() }, func() {
				ui.Text(func() string { return strconv.Itoa(30-int(vp.seconds.Get()%30)) + " s" }).Style(s.Font("monospace"), s.FontSize(11), s.NoShrink(true))
			})
			vp.copier.feedback("vaultCopyCode", func() {
				kit.Icon("copy", 14).Style(s.Opacity(.7), s.GroupHover(s.Opacity(1)), feedback)
			})
		})
	})
}

func (vp *vaultPreview) statusRow(rec service.PasswordEntry) {
	end := rec.CoolingEnd()
	ui.Row().Style(line, s.Gap(10)).Children(func() {
		ui.Text(vp.page.T("vaultStatus")).Style(s.Width(112), s.MaxWidth(s.Percent(32)), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Row().Style(stretch, s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if rec.Status != "" {
				ui.Row().Style(s.Height(24), s.MaxWidth(s.Fill), s.Padding(0, 8), s.Gap(5), s.Radius(6), s.Align(s.Center), kit.StatusTone(s.Palette.Accent)).Children(func() {
					dot(6, s.Palette.Accent)
					ui.Text(func() string {
						if vp.mask.Get() {
							return kit.MaskEmails(rec.Status)
						}
						return rec.Status
					}).Style(s.MinWidth(0), s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true)).TooltipTruncated()
				})
			}
			if end > 0 {
				text := func() string {
					now := vp.seconds.Get()
					if now >= end {
						return vp.page.T("vaultCoolingDone")
					}
					if now < rec.CoolingStart {
						return vp.page.T("vaultCoolingPending")
					}
					return vp.page.T("vaultCoolingLeft", "time", kit.FormatCountdown(vp.page, end-now))
				}
				tip := vp.page.T("vaultCoolingEnd", "time", time.Unix(end, 0).Format(coolingFormat))
				ui.Row().Style(s.Height(24), s.MaxWidth(s.Fill), s.Padding(0, 8), s.Gap(5), s.Radius(6), s.Align(s.Center),
					s.When(func() bool { return vp.seconds.Get() < end }, kit.StatusTone(warn)),
					s.When(func() bool { return vp.seconds.Get() >= end }, kit.StatusTone(good))).Tooltip(tip).Children(func() {
					kit.Icon("clock", 12)
					ui.Text(text).Style(s.MinWidth(0), s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true)).TooltipTruncated()
				})
			}
		})
	})
}
