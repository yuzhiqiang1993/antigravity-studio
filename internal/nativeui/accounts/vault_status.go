package accounts

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const coolingFormat = "2006-01-02 15:04:05"

func vaultStatuses(entries []service.PasswordEntry) []string {
	var names []string
	seen := map[string]bool{}
	for _, e := range entries {
		name := norm(e.Status)
		if name != "" && !seen[name] {
			names = append(names, e.Status)
			seen[name] = true
		}
	}
	slices.Sort(names)
	return names
}

func (b *vaultView) saveTracking(d *sheet, e service.PasswordEntry) {
	// 只保存过状态或冷静期的账号清空最后一个标记时，不留下空的密码本记录。
	if e.Empty() {
		if e.ID == "" {
			d.close()
			return
		}
		b.mutate(d, func() error { return b.book.Delete(e.ID) })
		return
	}
	b.saveEntry(d, e, "", "", false)
}

func (b *vaultView) statusDialog(e service.PasswordEntry) {
	b.touch()
	b.openDialog(sheetOptions{title: b.T("vaultStatus"), subtitle: b.email(e.Email), icon: "tag", width: 440}, func(d *sheet) {
		text := ui.NewSignal(e.Status)
		names := vaultStatuses(b.entries.Peek())
		save := func() {
			next := e
			next.Status = strings.TrimSpace(text.Peek())
			for _, name := range names {
				if strings.EqualFold(name, next.Status) {
					next.Status = name
					break
				}
			}
			if next.Status == e.Status {
				d.close()
				return
			}
			b.saveTracking(d, next)
		}
		b.field("vaultStatusName", text, false, b.T("vaultStatusHint"), save)
		if len(names) > 0 {
			ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
				for _, name := range names {
					kit.DialogOutlineButton(name, "", func() { text.Set(name); b.touch() }).Style(s.MaxWidth(s.Fill), s.Height(28), s.When(func() bool { return text.Get() == name }, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08)))).Disabled(b.busy)
				}
			})
		}
		b.trackingFooter(d, save, e.Status != "", func() { text.Set(""); save() })
	})
}

func (b *vaultView) trackingFooter(d *sheet, save func(), allowClear bool, clearField func()) {
	ui.Show(func() bool { return b.issue.Get() != "" }, func() { ui.Text(b.issue.Get).Style(kit.DialogBannerStyle(bad)) })
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		if allowClear {
			kit.DialogOutlineButton(b.T("commonClear"), "x", clearField).Disabled(b.busy)
		}
		kit.Spacer()
		kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Disabled(b.busy)
		kit.DialogPrimaryButton(b.T("commonSave"), "check", save).Disabled(b.busy)
	})
}

func (b *vaultView) coolingDialog(e service.PasswordEntry) {
	b.touch()
	b.openDialog(sheetOptions{title: b.T("vaultCooling"), subtitle: b.email(e.Email), icon: "clock", width: 460}, func(d *sheet) {
		initial, days := b.window.Now(), 7
		if e.CoolingDays > 0 {
			initial = time.Unix(e.CoolingStart, 0)
			days = e.CoolingDays
		}
		start := ui.NewSignal(initial.Format(coolingFormat))
		length := ui.NewSignal(strconv.Itoa(days))
		parse := func() (service.PasswordEntry, bool) {
			next := e
			at, err := time.ParseInLocation(coolingFormat, strings.TrimSpace(start.Get()), time.Local)
			n, errN := strconv.Atoi(strings.TrimSpace(length.Get()))
			next.CoolingStart, next.CoolingDays = at.Unix(), n
			return next, err == nil && errN == nil && n > 0 && next.CoolingEnd() > 0
		}
		save := func() {
			next, ok := parse()
			if !ok {
				b.issue.Set(b.T("vaultCoolingInvalid"))
				return
			}
			b.saveTracking(d, next)
		}
		ui.Text(b.T("vaultCoolingHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		b.field("vaultCoolingStart", start, false, "YYYY-MM-DD HH:mm:ss", nil)
		ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
			for _, offset := range []int{0, 1, 3, 7} {
				label := b.T("vaultNow")
				if offset > 0 {
					label = b.T("sessionsDaysAgo", "count", strconv.Itoa(offset))
				}
				kit.DialogOutlineButton(label, "", func() { start.Set(b.window.Now().AddDate(0, 0, -offset).Format(coolingFormat)); b.touch() }).Style(s.Height(28)).Disabled(b.busy)
			}
		})
		b.field("vaultCoolingDays", length, false, "7", save)
		ui.Text(func() string {
			if draft, ok := parse(); ok {
				return b.T("vaultCoolingEnd", "time", time.Unix(draft.CoolingEnd(), 0).Format(coolingFormat))
			}
			return b.T("vaultCoolingInvalid")
		}).Style(s.FontSize(12), s.TextColor(kit.TitleColor))
		b.trackingFooter(d, save, e.CoolingDays > 0, func() {
			next := e
			next.CoolingDays, next.CoolingStart = 0, 0
			b.saveTracking(d, next)
		})
	})
}

func (b *vaultView) tracking(e service.PasswordEntry) {
	style := s.Of(s.MaxWidth(s.Fill), s.Height(25), s.Gap(5), s.Padding(0, 7), s.Radius(6), s.FontSize(11), s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.Border.Alpha(.18)), s.Hover(s.Background(s.Palette.Accent.Alpha(.12))), feedback)
	ui.Column().Style(bookStatus, s.Gap(5), s.Align(s.Start)).Children(func() {
		ui.ButtonBase().Style(style, s.When(e.Status != "", kit.StatusTone(s.Palette.Accent))).Label(b.actionLabel("vaultStatus", e.Email)).OnClick(func() { b.statusDialog(e) }).Disabled(b.busy).Children(func() {
			if e.Status == "" {
				kit.Icon("plus", 12)
			} else {
				dot(6, s.Palette.Accent)
			}
			ui.Text(func() string {
				if e.Status == "" {
					return b.T("vaultSetStatus")
				}
				if b.mask.Get() || !b.window.WindowActive().Get() {
					return kit.MaskEmails(e.Status)
				}
				return e.Status
			}).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).TooltipTruncated()
			kit.Icon("chevron-down", 12)
		})
		end := e.CoolingEnd()
		text := func() string {
			if end == 0 {
				return b.T("vaultCooling")
			}
			now := b.seconds.Get()
			if now >= end {
				return b.T("vaultCoolingDone")
			}
			if now < e.CoolingStart {
				return b.T("vaultCoolingPending")
			}
			return b.T("vaultCoolingLeft", "time", b.countdown(end-now))
		}
		ui.ButtonBase().Style(style, s.When(func() bool { return end > 0 && b.seconds.Get() < end }, kit.StatusTone(warn)),
			s.When(func() bool { return end > 0 && b.seconds.Get() >= end }, kit.StatusTone(good))).Label(b.actionLabel("vaultCooling", e.Email)).
			Tooltip(func() string {
				if end == 0 {
					return text()
				}
				return text() + " · " + b.T("vaultCoolingEnd", "time", time.Unix(end, 0).Format(coolingFormat))
			}).
			OnClick(func() { b.coolingDialog(e) }).Disabled(b.busy).Children(func() {
			kit.Icon("clock", 12)
			ui.Text(text).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
		})
	})
}

// 仅密码本里的显式启动需要确认。不会拦截宿主、调度和额度刷新。
func (b *vaultView) openProfile(e service.PasswordEntry) {
	b.confirmLaunch(e, func() error {
		env, err := service.DesktopPasswordProfiles(b.Svc, b.Ctx)
		if err != nil {
			return service.ErrBookProfile
		}
		target, ok := service.PasswordProfile(env, e)
		if !ok || service.DesktopOpenPasswordProfile(b.Svc, b.Ctx, e, target) != nil {
			return service.ErrBookProfile
		}
		return nil
	})
}

func (b *vaultView) confirmLaunch(e service.PasswordEntry, launch func() error) {
	now := b.window.Now().Unix()
	end := e.CoolingEnd()
	if now < e.CoolingStart || now >= end {
		b.run(launch, nil)
		return
	}
	generation := b.generation
	b.Confirm(b.T("vaultCoolingActive"), b.email(e.Email)+"\n"+b.T("vaultCoolingConfirm", "time", b.countdown(end-now), "days", strconv.Itoa(e.CoolingDays)), func() {
		if generation != b.generation || !b.ready.Peek() {
			return
		}
		b.run(launch, func() {
			e.CoolingStart = b.window.Now().Unix()
			b.saveEntry(nil, e, "", "", false)
		})
	})
}
