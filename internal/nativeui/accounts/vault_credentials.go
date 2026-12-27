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
		if !b.window.WindowActive().Get() || !slices.ContainsFunc(b.rows.Get(), func(row bookRow) bool { return row.CoolingDays > 0 || (row.HasTOTP && !b.mask.Get()) }) {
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
	accountNote string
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
		if query != "" && !strings.Contains(norm(row.Email+" "+row.Phone+" "+row.RecoveryEmail+" "+row.Note+" "+row.accountNote+" "+row.Status), query) {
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
			add(bookRow{PasswordEntry: e, accountNote: value(a.CustomNote)})
		}
	}
	for _, e := range entries {
		if _, ok := saved[norm(e.Email)]; ok {
			add(bookRow{PasswordEntry: e})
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
					if e.AccountID == "" || vaultMatch(b.data.Peek(), e.Email) != e.AccountID {
						ui.Text(b.T("vaultLocal")).Style(secondary, s.FontSize(11), s.NoShrink(true))
					}
					if note := cmp.Or(e.Note, row.accountNote); note != "" {
						ui.Box().Style(stretch).Children(func() { b.copyField(e, "vaultNote", note) })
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
	if b.mask.Peek() || !b.window.WindowActive().Peek() {
		return kit.MaskEmails(raw)
	}
	return raw
}

func (b *vaultView) actionLabel(key, email string) func() string {
	return func() string {
		visible := email
		if b.mask.Get() || !b.window.WindowActive().Get() {
			visible = kit.MaskEmails(email)
		}
		return b.T(key) + " · " + visible
	}
}

func (b *vaultView) copyField(e service.PasswordEntry, key, text string) {
	if text == "" {
		ui.Text("—").Style(secondary)
		return
	}
	label := b.T(key)
	isEmail := key == "vaultCopyEmail"
	token := cmp.Or(e.ID, e.AccountID) + "/" + key
	ui.ButtonBase().Style(line, s.Gap(5), s.PaddingRight(4), s.MinHeight(20), s.Hover(s.TextColor(s.Palette.Accent))).Label(b.actionLabel(key, e.Email)).Tooltip(label).OnClick(func() {
		b.copySecret(text, token)
	}).Children(func() {
		ui.Text(func() string {
			if b.mask.Get() || !b.window.WindowActive().Get() {
				if isEmail || key == "vaultRecovery" {
					return kit.MaskEmails(text)
				}
				return "••••••"
			}
			return oneLine(text)
		}).AccessHidden(true).Style(short, stretch, s.FontSize(12), s.When(isEmail, s.FontWeight(s.Semibold), s.FontSize(13)), s.When(key == "vaultNote", s.TextColor(s.Palette.TextMuted))).TooltipTruncated()
		b.copyFeedback(token)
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
	token := e.ID + "/" + label
	ui.ButtonBase().Label(b.actionLabel(label, e.Email)).Tooltip(b.T(label)).OnClick(func() {
		text, err := read()
		if err != nil {
			b.issue.Set(b.T(vaultErrorKey(err)))
			return
		}
		b.copySecret(text, token)
	}).Style(line, s.Height(28), s.Padding(0, 8), s.Radius(8), s.Gap(5),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.65) }), s.When(otp, kit.StatusTone(s.Palette.Accent)), s.Hover(s.Background(s.Palette.Accent.Alpha(.16))), feedback).Children(func() {
		if otp {
			kit.Icon("shield-check", 13)
		}
		style := s.Of(stretch, s.SingleLine(true), s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Medium), s.When(otp, s.LetterSpacing(1), s.FontWeight(s.Semibold)))
		ui.Show(func() bool { return !b.mask.Get() && b.window.WindowActive().Get() }, func() {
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
		b.copyFeedback(token)
	})
}
