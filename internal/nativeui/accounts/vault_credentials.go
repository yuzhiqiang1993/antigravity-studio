package accounts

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
func bookRows(data *snapshot, entries []service.PasswordEntry, query, target string) []bookRow {
	saved := make(map[string]service.PasswordEntry, len(entries))
	for _, e := range entries {
		saved[norm(e.Email)] = e
	}
	var rows []bookRow
	query = norm(query)
	add := func(row bookRow) {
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

func (b *vaultView) credentialTable() {
	b.startCodeClock()
	panel := ui.Column().Style(kit.DialogCardStyle, stretch, s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
	size := b.BodySize(panel)
	rows := b.rows
	panel.Children(func() {
		ui.DynamicOn(func() bool { return size.Get().Width < 960 }, func(narrow bool) {
			ui.Row().Style(line, s.Padding(12, 14), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.62) })).Children(func() {
				heading := func(key string, style s.Attr) {
					ui.Text(b.T(key)).Style(secondary, style, s.FontWeight(s.Semibold)).TooltipTruncated()
				}
				heading("vaultEmail", bookEmail)
				if !narrow {
					heading("vaultBrowserProxy", bookProxy)
				}
				heading("vaultStatus", bookStatus)
				heading("vaultCredentials", bookPassword)
				heading("vaultContact", stretch)
				ui.Box().Style(bookActions)
			})
			ui.Divider()
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				list := ui.List(rows.Get, func(r bookRow) string { return norm(r.Email) }, func(r bookRow, _ ui.ListRow) {
					b.accountRow(r, narrow)
				}).EstimatedRowHeight(79).Label(b.T("vaultTitle")).Style(stretch, s.Width(s.Fill))
				if b.MainScroll != nil {
					list.TrackScroll(b.MainScroll)
				}
			}, func() {
				ui.Text(b.T("accountsNoMatchingAccounts")).Style(secondary, s.Padding(20))
			})
		})
	})
}

var (
	bookEmail    = s.Of(stretch, s.Grow(1.45))
	bookPassword = s.Of(stretch, s.Grow(1.03), s.MinWidth(144))
	bookStatus   = s.Of(stretch, s.Grow(.83), s.MinWidth(106))
	bookProxy    = s.Of(stretch, s.Grow(.82))
	bookActions  = s.Of(s.Width(68), s.NoShrink(true))
)

func (b *vaultView) accountRow(row bookRow, narrow bool) {
	e := row.PasswordEntry
	active := b.PasswordAccountID != "" && e.AccountID == b.PasswordAccountID
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		ui.Row().Style(line, s.Padding(6, 14), s.MinHeight(62), s.When(active, s.Background(s.Palette.Accent.Alpha(.075))), s.Hover(s.Background(s.Palette.Accent.Alpha(.05)))).Children(func() {
			ui.Column().Style(bookEmail, s.Gap(3)).Children(func() {
				b.copyField(e, "vaultCopyEmail", e.Email)
				ui.Row().Style(line, s.Gap(5)).Children(func() {
					if row.disabled {
						ui.Text(b.T(disabledKey)).Style(kit.StatusTone(warn), s.FontSize(10), s.FontWeight(s.Semibold), s.Padding(1, 4), s.Radius(4), s.NoShrink(true), s.SingleLine(true))
					}
					if e.AccountID == "" || vaultMatch(b.data.Peek(), e.Email) != e.AccountID {
						ui.Text(b.T("vaultLocal")).Style(secondary, s.FontSize(11), s.NoShrink(true))
					}
					if row.note != "" {
						ui.Box().Style(stretch).Children(func() { b.copyField(e, "vaultNote", row.note) })
					}
				})
				if narrow {
					b.proxyButton(e)
				}
			})
			if !narrow {
				ui.Box().Style(bookProxy).Children(func() { b.proxyButton(e) })
			}
			b.tracking(e)
			ui.Column().Style(bookPassword, s.Gap(3), s.Padding(3), s.Radius(9), s.Background(s.Palette.Border.Alpha(.12))).Children(func() {
				b.credential(e, false)
				b.credential(e, true)
			})
			ui.Column().Style(stretch, s.Gap(7)).Children(func() {
				b.copyField(e, "vaultPhone", e.Phone)
				b.copyField(e, "vaultRecovery", e.RecoveryEmail)
			})
			ui.Row().Style(bookActions, s.Gap(4), s.Justify(s.End)).Children(func() {
				if e.AccountID != "" || e.Profile.Mode != "" {
					kit.IconButton("globe", b.T("vaultOpen"), func() { b.openProfile(e) }).Disabled(b.busy)
				}
				kit.IconButton("square-pen", b.T("vaultEdit"), func() { b.edit(e) }).Label(b.actionLabel("vaultEdit", e.Email)).Disabled(b.busy)
			})
		})
		ui.Divider()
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
	highlight := s.Background(s.Palette.Accent.Alpha(.15))
	button := ui.ButtonBase().Group().Label(b.actionLabel(key, e.Email)).Tooltip(b.T("vaultClickToCopy")).TooltipAtPointer(s.Horizontal)
	if key == "vaultNote" || key == "vaultRecovery" || key == "vaultCopyCode" {
		button.TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6})
	}
	button.Style(line, s.Gap(5), s.Radius(6), style, s.Cursor(s.CursorPointer), s.Hover(highlight), s.FocusVisible(highlight),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(.23))), feedback).OnClick(func() {
		text, err := read()
		if err != nil {
			b.issue.Set(b.T(vaultErrorKey(err)))
			return
		}
		b.copySecret(text, token)
	}).Children(func() {
		content()
		b.copyFeedback(token, func() {
			kit.Icon("copy", 14).Style(s.TextColor(kit.TitleColor), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(button.FocusVisible, s.Opacity(1)), feedback)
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
		ui.Text("—").Style(secondary)
		return
	}
	isEmail := key == "vaultCopyEmail"
	style := s.Of(s.Padding(0, 5), s.MarginLeft(-5), s.MinHeight(22), s.When(key == "vaultNote", s.TextColor(s.Palette.TextMuted)))
	b.copyCell(e, key, style, func() (string, error) { return text, nil }, func() {
		ui.Text(func() string {
			if b.mask.Get() {
				if isEmail || key == "vaultRecovery" {
					return kit.MaskEmail(text)
				}
				if key == "vaultPhone" {
					return maskedPhone(text)
				}
				return "••••••"
			}
			return oneLine(text)
		}).AccessHidden(true).Style(short, stretch, s.FontSize(12), s.When(isEmail, s.FontWeight(s.Semibold), s.FontSize(13)))
	})
}

func (b *vaultView) credential(e service.PasswordEntry, otp bool) {
	label, mask := "vaultCopyPassword", "••••••••"
	if otp {
		label, mask = "vaultCopyCode", "••••••"
	}
	if otp && !e.HasTOTP || !otp && !e.HasPassword {
		key := "vaultPassword"
		if otp {
			key = "vaultSeed"
		}
		ui.ButtonBase().Label(b.actionLabel(key, e.Email)).Tooltip(b.T("vaultEdit")).OnClick(func() { b.edit(e) }).
			Disabled(b.busy).Style(line, s.Padding(0, 8), s.Gap(4), s.Height(28), s.Radius(7), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.TextColor(s.Palette.Accent)), feedback).Children(func() {
			kit.Icon("plus", 13)
			ui.Text(b.T(key)).Style(short, stretch, s.FontSize(11))
		})
		return
	}
	read := func() (string, error) {
		if otp {
			code, _, err := b.book.Code(e.ID, b.window.Now())
			return code, err
		}
		return b.book.Password(e.ID)
	}
	cell := s.Of(s.Height(28), s.Padding(0, 8), s.Radius(8),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.65) }), s.When(otp, kit.StatusTone(s.Palette.Accent)))
	b.copyCell(e, label, cell, read, func() {
		if otp {
			kit.Icon("shield-check", 13)
		}
		style := s.Of(stretch, s.SingleLine(true), s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Medium), s.When(otp, s.LetterSpacing(1), s.FontWeight(s.Semibold)))
		ui.Show(func() bool { return !b.mask.Get() }, func() {
			var period *ui.Memo[int64]
			if otp {
				period = ui.NewMemo(func() int64 { return b.seconds.Get() / 30 })
			}
			ui.Text(func() string {
				if otp {
					period.Get()
				}
				b.entries.Get() // 密码或密钥替换时，账号和配置标记可能未变。
				value, err := read()
				if err != nil {
					return "—"
				}
				return value
			}).AccessHidden(true).Style(style)
			if otp {
				ui.Text(func() string { return strconv.Itoa(30-int(b.seconds.Get()%30)) + " s" }).Style(s.Font("monospace"), s.FontSize(11), s.NoShrink(true))
			}
		}, func() {
			ui.Text(mask).AccessHidden(true).Style(style)
		})
	})
}
