package vault

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const vaultFilterCooling = "__cooling__"

// 列表共享秒钟。只在跨过 30 秒窗口时更新可见的动态码，复制时另取点击时刻的值。
func (b *vaultView) startCodeClock() {
	b.seconds = ui.NewSignal(b.window.Now().Unix())
	ui.Effect(func() {
		if b.window.WindowHidden().Get() || !slices.ContainsFunc(b.rows.Get(), func(row bookRow) bool { return row.CoolingDays > 0 || (row.HasTOTP && !b.mask.Get()) }) {
			return
		}
		var cancel, tick func()
		tick = func() {
			now := b.window.Now()
			b.seconds.Set(now.Unix())
			cancel = b.window.After(time.Second-time.Duration(now.Nanosecond()), tick)
		}
		cancel = b.window.After(0, tick)
		ui.OnCleanup(func() { cancel() })
	})
}

type bookRow struct {
	service.PasswordEntry
	note     string
	disabled bool
}

// 账号列表决定主表顺序。独立保存或已从 Studio 移除的条目仍能在末尾访问。
func bookRows(data *snapshot, entries []service.PasswordEntry, query, filter, target string) []bookRow {
	saved := make(map[string]service.PasswordEntry, len(entries))
	for _, e := range entries {
		saved[norm(e.Email)] = e
	}
	var rows []bookRow
	query = norm(query)
	add := func(row bookRow) {
		if filter == vaultFilterCooling && row.CoolingDays <= 0 {
			return
		}
		if status, ok := strings.CutPrefix(filter, "status:"); ok && norm(row.Status) != status {
			return
		}
		if query != "" && !strings.Contains(norm(row.Email+" "+row.Phone+" "+row.RecoveryEmail+" "+row.note+" "+row.Status), query) {
			return
		}
		if target != "" && row.AccountID == target {
			rows = append([]bookRow{row}, rows...)
			return
		}
		rows = append(rows, row)
	}
	if data != nil {
		for _, a := range data.accounts {
			email := norm(a.Profile.Email)
			e := saved[email]
			delete(saved, email)
			e.Email = a.Profile.Email
			e.AccountID = a.ID
			// 同邮箱账号共用 Studio 备注，清空后也保持为空。
			add(bookRow{PasswordEntry: e, note: value(a.CustomNote), disabled: a.Disabled})
		}
	}
	for _, e := range entries {
		if _, ok := saved[norm(e.Email)]; ok {
			add(bookRow{PasswordEntry: e, note: e.Note})
		}
	}
	return rows
}

func vaultTableCols(narrow bool) s.Attr {
	if narrow {
		return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1.45), s.Fr(1.15), s.Fr(.88), s.Fr(.95), s.Fixed(64))), s.GapX(12), s.Align(s.Center), s.Padding(0, 14))
	}
	return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1.42), s.Fr(1.12), s.Fr(.86), s.Fr(.82), s.Fr(.94), s.Fixed(64))), s.GapX(14), s.Align(s.Center), s.Padding(0, 16))
}

func vaultSurface(mix float32) func() s.Color {
	return func() s.Color {
		c := kit.Colors()
		if mix == 0 {
			return c.Surface
		}
		return c.Surface.Mix(c.Variant, mix)
	}
}

func (b *vaultView) credentialTable() {
	b.startCodeClock()
	panel := ui.Column().Style(
		s.Width(s.Fill), stretch, s.MinHeight(0), s.Padding(0), s.Gap(0), s.Radius(14),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)), s.Background(vaultSurface(0)), s.Overflow(s.Clip),
	)
	size := b.BodySize(panel)
	rows := b.rows
	panel.Children(func() {
		ui.DynamicOn(func() bool { w := size.Get().Width; return w > 0 && w < 960 }, func(narrow bool) {
			ui.Box().Style(
				vaultTableCols(narrow), s.Height(34), s.Background(vaultSurface(.34)),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45)),
			).Children(func() {
				heading := func(key string) {
					ui.Text(b.T(key)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
				}
				heading("vaultEmail")
				heading("vaultCredentials")
				if !narrow {
					heading("vaultBrowserProxy")
				}
				heading("vaultStatus")
				heading("vaultContact")
				ui.Box()
			})
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				list := ui.List(rows.Get, func(r bookRow) string { return norm(r.Email) }, func(r bookRow, _ ui.ListRow) {
					b.accountRow(r, narrow)
				}).EstimatedRowHeight(64).Label(b.T("vaultTitle")).Style(stretch, s.Width(s.Fill))
				if b.MainScroll != nil {
					list.TrackScroll(b.MainScroll)
				}
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(44, 20), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(b.T("accountsNoMatchingAccounts")).Style(secondary, s.FontSize(13))
					ui.Show(func() bool { return b.query.Get() != "" || b.filter.Get() != "" }, func() {
						kit.DialogQuietButton(b.T("accountsTierClearFilters"), "x", func() {
							b.query.Set("")
							b.filter.Set("")
						}).Style(s.FontSize(12))
					})
				})
			})
		})
	})
}

func (b *vaultView) accountRow(row bookRow, narrow bool) {
	e := row.PasswordEntry
	active := b.PasswordAccountID != "" && e.AccountID == b.PasswordAccountID
	running := func() bool {
		_, ok := b.runningBrowser(e)
		return ok
	}
	ui.Box().Group().Style(
		vaultTableCols(narrow), s.MinHeight(62), s.PaddingY(7),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.34)),
		s.When(running, s.Background(good.Alpha(.045))),
		s.When(active, s.Background(s.Palette.Accent.Alpha(.065))),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.038))), feedback,
	).Children(func() {
		ui.Show(running, func() {
			ui.Box().IgnoreInput(true).AccessHidden(true).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(good),
			)
		})
		ui.Column().Style(s.MinWidth(0), s.Gap(4)).Children(func() {
			b.copyField(e, "vaultCopyEmail", e.Email)
			b.accountSubtitle(row, narrow)
		})
		ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
			b.credential(e, false)
			b.credential(e, true)
		})
		if !narrow {
			ui.Box().Style(s.MinWidth(0)).Children(func() { b.proxyButton(e) })
		}
		b.tracking(e)
		b.contactCell(e)
		ui.Row().Style(s.Gap(4), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			b.rowBrowserButton(e)
			kit.IconButton("square-pen", b.T("vaultEdit"), func() { b.edit(e) }).Label(b.actionLabel("vaultEdit", e.Email)).Disabled(b.busy).
				Style(s.Width(28), s.Height(28), s.Radius(7), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(s.Palette.Accent)))
		})
	})
}

func (b *vaultView) accountSubtitle(row bookRow, narrow bool) {
	e := row.PasswordEntry
	localOnly := e.AccountID == "" || vaultMatch(b.data.Peek(), e.Email) != e.AccountID
	if row.disabled || localOnly || row.note != "" {
		ui.Row().Style(line, s.Gap(5)).Children(func() {
			if row.disabled {
				ui.Text(b.T(disabledKey)).Style(s.TextColor(warn), s.Background(warn.Alpha(.13)), s.BorderWidth(1), s.BorderColor(warn.Alpha(.38)),
					s.FontSize(10), s.FontWeight(s.Semibold), s.Padding(1, 5), s.Radius(4), s.NoShrink(true), s.SingleLine(true))
			}
			if localOnly {
				ui.Text(b.T("vaultLocal")).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted),
					s.Padding(1, 5), s.Radius(4), s.Background(s.Palette.Border.Alpha(.22)), s.NoShrink(true), s.SingleLine(true))
			}
			if row.note != "" {
				ui.Box().Style(stretch).Children(func() { b.copyField(e, "vaultNote", row.note) })
			}
		})
	}
	if narrow {
		b.proxyButtonCompact(e)
	}
}

func (b *vaultView) contactCell(e service.PasswordEntry) {
	if e.Phone == "" && e.RecoveryEmail == "" {
		ui.Text("—").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Opacity(.45))
		return
	}
	ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
		if e.Phone != "" {
			b.copyField(e, "vaultPhone", e.Phone)
		}
		if e.RecoveryEmail != "" {
			b.copyField(e, "vaultRecovery", e.RecoveryEmail)
		}
	})
}

func (b *vaultView) email(raw string) string {
	if b.mask.Peek() {
		return kit.MaskEmail(raw)
	}
	return raw
}

func (b *vaultView) actionLabel(key, email string) func() string {
	return func() string {
		visible := email
		if b.mask.Get() {
			visible = kit.MaskEmail(email)
		}
		return b.T(key) + " · " + visible
	}
}

func (b *vaultView) copyCell(e service.PasswordEntry, key string, style s.Attr, read func() (string, error), content func()) {
	token := cmp.Or(e.ID, e.AccountID) + "/" + key
	highlight := s.Background(s.Palette.Accent.Alpha(.10))
	button := ui.ButtonBase().Group().Label(b.actionLabel(key, e.Email)).Tooltip(b.T("vaultClickToCopy")).TooltipAtPointer(s.Horizontal)
	if key == "vaultNote" || key == "vaultRecovery" || key == "vaultCopyCode" {
		button.TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6})
	}
	button.Style(line, s.Gap(5), s.Radius(6), s.TextColor(s.Palette.Text), style, s.Cursor(s.CursorPointer), s.Hover(highlight), s.FocusVisible(highlight),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(.18))), feedback).OnClick(func() {
		text, err := read()
		if err != nil {
			b.issue.Set(b.T(vaultErrorKey(err)))
			return
		}
		b.copySecret(text, token)
	}).Children(func() {
		content()
		b.copyFeedback(token, func() {
			kit.Icon("copy", 12).Style(s.TextColor(kit.TitleColor), s.Opacity(0), s.GroupHover(s.Opacity(.85)), s.When(button.FocusVisible, s.Opacity(.85)), feedback)
		})
	})
}

func maskedPhone(text string) string {
	var digits []byte
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			digits = append(digits, byte(r))
		case strings.ContainsRune("+ ()-.", r):
		default:
			return "••••••"
		}
	}
	if len(digits) < 7 || len(digits) > 15 {
		return "••••••"
	}
	return "•••• " + string(digits[len(digits)-4:])
}

func (b *vaultView) copyField(e service.PasswordEntry, key, text string) {
	if text == "" {
		return
	}
	isEmail, isPhone := key == "vaultCopyEmail", key == "vaultPhone"
	mutedField := key == "vaultNote" || key == "vaultRecovery"
	textColor := s.Palette.Text
	if mutedField {
		textColor = s.Palette.TextMuted
	}
	style := s.Of(s.Padding(0, 5), s.MarginLeft(-5), s.MinHeight(21), s.TextColor(textColor))
	b.copyCell(e, key, style, func() (string, error) { return text, nil }, func() {
		field := ui.Text(func() string {
			if b.mask.Get() {
				if isEmail || key == "vaultRecovery" {
					return kit.MaskEmail(text)
				}
				if isPhone {
					return maskedPhone(text)
				}
				return "••••••"
			}
			return oneLine(text)
		}).AccessHidden(true).Style(
			short, stretch, s.FontSize(11.5),
			s.When(isEmail, s.FontWeight(s.Semibold), s.FontSize(13)),
			s.When(isPhone, s.Font("monospace"), s.FontSize(11.5), s.FontWeight(s.Medium)),
		)
		if isEmail {
			field.Style(s.MaxLines(2), s.LineHeight(1.3)).TruncateMiddle().TooltipTruncated()
		}
	})
}

func (b *vaultView) credential(e service.PasswordEntry, otp bool) {
	label, mask := "vaultCopyPassword", "••••••••"
	if otp {
		label, mask = "vaultCopyCode", "••••••"
	}
	if otp && !e.HasTOTP || !otp && !e.HasPassword {
		b.missingCredential(e, otp)
		return
	}
	read := func() (string, error) {
		if otp {
			code, _, err := b.book.Code(e.ID, b.window.Now())
			return code, err
		}
		return b.book.Password(e.ID)
	}
	if !otp {
		b.passwordSlot(e, label, mask, read)
		return
	}
	b.totpSlot(e, label, mask, read)
}

func (b *vaultView) missingCredential(e service.PasswordEntry, otp bool) {
	key := "vaultPassword"
	if otp {
		key = "vaultSeed"
	}
	btn := ui.ButtonBase().Label(b.actionLabel(key, e.Email)).Tooltip(b.T("vaultEdit")).OnClick(func() { b.edit(e) }).Disabled(b.busy)
	btn.Style(line, s.MaxWidth(196), s.Padding(0, 6), s.MarginLeft(-6), s.Gap(4), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted), s.Opacity(.72), s.GroupHover(s.Opacity(1)), s.When(btn.FocusVisible, s.Opacity(1)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.08)), s.TextColor(s.Palette.Accent)), feedback).Children(func() {
		kit.Icon("plus", 11)
		ui.Text(b.T(key)).Style(short, stretch, s.FontSize(11)).TooltipTruncated()
	})
}

func (b *vaultView) passwordSlot(e service.PasswordEntry, label, mask string, read func() (string, error)) {
	cell := s.Of(s.MaxWidth(196), s.Height(22), s.Padding(0, 6), s.MarginLeft(-6), s.Radius(6), s.TextColor(s.Palette.Text))
	b.copyCell(e, label, cell, read, func() {
		kit.Icon("key-round", 11).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.68))
		textStyle := s.Of(stretch, s.SingleLine(true), s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Medium))
		ui.Show(func() bool { return !b.mask.Get() }, func() {
			ui.Text(func() string {
				b.entries.Get()
				value, err := read()
				if err != nil {
					return "—"
				}
				return value
			}).AccessHidden(true).Style(textStyle)
		}, func() {
			ui.Text(mask).AccessHidden(true).Style(textStyle, s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (b *vaultView) totpSlot(e service.PasswordEntry, label, mask string, read func() (string, error)) {
	urgent := func() bool { return !b.mask.Get() && 30-int(b.seconds.Get()%30) <= 5 }
	cell := s.Of(s.Height(23), s.Padding(0, 6), s.MarginLeft(-6), s.Radius(6),
		s.TextColor(kit.TitleColor), s.When(urgent, s.TextColor(warn)))
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(190), s.Gap(2)).Children(func() {
		b.copyCell(e, label, cell, read, func() {
			kit.Icon("shield-check", 12)
			codeStyle := s.Of(stretch, s.SingleLine(true), s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Semibold), s.LetterSpacing(1.2))
			ui.Show(func() bool { return !b.mask.Get() }, func() {
				period := ui.NewMemo(func() int64 { return b.seconds.Get() / 30 })
				ui.Text(func() string {
					period.Get()
					b.entries.Get()
					value, err := read()
					if err != nil {
						return "—"
					}
					return value
				}).AccessHidden(true).Style(codeStyle)
				ui.Text(func() string { return strconv.Itoa(30-int(b.seconds.Get()%30)) + " s" }).Style(
					s.Font("monospace"), s.FontSize(10.5), s.NoShrink(true),
					s.TextColor(s.Palette.TextMuted), s.When(urgent, s.TextColor(warn), s.FontWeight(s.Semibold)),
				)
			}, func() {
				ui.Text(mask).AccessHidden(true).Style(codeStyle, s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Show(func() bool { return !b.mask.Get() }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Radius(1), s.Background(s.Palette.Border.Alpha(.28)), s.Overflow(s.Clip)).Children(func() {
				ui.Box().Style(s.Height(2), s.Radius(1), s.Width(func() s.Length {
					rem := float32(30 - int(b.seconds.Get()%30))
					return s.Percent(rem / 30 * 100)
				}), s.Background(s.Palette.Accent.Alpha(.55)), s.When(urgent, s.Background(warn)))
			})
		})
	})
}
