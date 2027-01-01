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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	b.saveEntry(d, e, vaultSecretChange{})
}

func (b *vaultView) statusLabel(name string) string {
	if b.mask.Get() {
		return kit.MaskEmails(name)
	}
	return name
}

func (b *vaultView) statusDialog(e service.PasswordEntry) {
	b.touch()
	var save, clearStatus func()
	b.openDialog(sheetOptions{
		title: b.T("vaultStatus"), subtitle: b.email(e.Email), icon: "tag", width: 440, footerBetween: true,
		footer: func(d *sheet) {
			b.trackingFooter(d, func() { save() }, e.Status != "", func() { clearStatus() })
		},
	}, func(d *sheet) {
		text := ui.NewSignal(e.Status)
		names := vaultStatuses(b.entries.Peek())
		save = func() {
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
		clearStatus = func() { text.Set(""); save() }
		b.field("vaultStatusName", text, b.mask.Peek(), b.T("vaultStatusHint"), save)
		if len(names) > 8 {
			choice := ui.NewSignal("")
			kit.DialogSelect(choice, names, func(name string) string {
				if name == "" {
					return b.T("vaultStatusHint")
				}
				return b.statusLabel(name)
			}).Label(b.T("vaultStatus")).Style(s.Width(s.Fill)).Disabled(b.busy).OnChange(func() {
				text.Set(choice.Peek())
				choice.Set("")
				b.touch()
			})
		} else if len(names) > 0 {
			ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
				for _, name := range names {
					active := func() bool { return text.Get() == name }
					label := func() string { return b.statusLabel(name) }
					ui.ButtonBase().Label(label).Checked(active).OnClick(func() { text.Set(name); b.touch() }).Disabled(b.busy).
						Style(s.Height(26), s.Padding(0, 9), s.Radius(7), s.FontSize(11.5), s.FontWeight(s.Medium),
							s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.50)), s.Background(s.Palette.Surface),
							s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
							s.When(active, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent.Alpha(.45)), s.Background(s.Palette.Accent.Alpha(.10))), feedback).
						Children(func() { ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(160)).TruncateMiddle().TooltipTruncated() })
				}
			})
		}
	})
}

func (b *vaultView) trackingFooter(d *sheet, save func(), allowClear bool, clearField func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if allowClear {
			kit.DialogQuietButton(b.T("commonClear"), "x", clearField).Style(s.FontSize(12.5)).Disabled(b.busy)
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		kit.DialogOutlineButton(b.T("commonCancel"), "", d.close).Style(s.Height(32), s.FontSize(12.5)).Disabled(b.busy)
		kit.DialogPrimaryButton(b.T("commonSave"), "check", save).Style(s.Height(32), s.FontSize(12.5)).Disabled(b.busy)
	})
}

func (b *vaultView) coolingDialog(e service.PasswordEntry) {
	b.touch()
	var save, clearCooling func()
	b.openDialog(sheetOptions{
		title: b.T("vaultCooling"), subtitle: b.email(e.Email), icon: "clock", width: 470, footerBetween: true,
		footer: func(d *sheet) {
			b.trackingFooter(d, func() { save() }, e.CoolingDays > 0, func() { clearCooling() })
		},
	}, func(d *sheet) {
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
		save = func() {
			next, ok := parse()
			if !ok {
				b.issue.Set(b.T("vaultCoolingInvalid"))
				return
			}
			b.saveTracking(d, next)
		}
		clearCooling = func() {
			next := e
			next.CoolingDays, next.CoolingStart = 0, 0
			b.saveTracking(d, next)
		}
		ui.Text(b.T("vaultCoolingHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45))
		ui.Row().Style(line, s.Gap(10), s.Align(s.Start)).Children(func() {
			ui.Box().Style(stretch).Children(func() { b.field("vaultCoolingStart", start, false, "YYYY-MM-DD HH:mm:ss", nil) })
			ui.Box().Style(s.Width(112), s.NoShrink(true)).Children(func() { b.field("vaultCoolingDays", length, false, "7", save) })
		})
		ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
			for _, offset := range []int{0, 1, 3, 7} {
				label := b.T("vaultNow")
				if offset > 0 {
					label = b.T("sessionsDaysAgo", "count", strconv.Itoa(offset))
				}
				ui.ButtonBase().Label(label).Disabled(b.busy).OnClick(func() {
					start.Set(b.window.Now().AddDate(0, 0, -offset).Format(coolingFormat))
					b.touch()
				}).Style(s.Height(26), s.Padding(0, 9), s.Radius(7), s.FontSize(11.5), s.FontWeight(s.Medium),
					s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.50)), s.Background(s.Palette.Surface),
					s.Hover(s.Background(s.Palette.Accent.Alpha(.08)), s.BorderColor(s.Palette.Accent.Alpha(.38)), s.TextColor(s.Palette.Accent)), feedback).
					Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(9), s.Align(s.Center),
			s.Background(vaultSurface(.38)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.42))).Children(func() {
			kit.Icon("calendar", 13).Style(s.TextColor(kit.TitleColor))
			ui.Text(func() string {
				if draft, ok := parse(); ok {
					return b.T("vaultCoolingEnd", "time", time.Unix(draft.CoolingEnd(), 0).Format(coolingFormat))
				}
				return b.T("vaultCoolingInvalid")
			}).Style(stretch, s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(kit.TitleColor))
		})
	})
}

var vaultQuietPill = s.Of(
	s.MaxWidth(s.Fill), s.Height(22), s.Gap(4), s.Padding(0, 7), s.Radius(6), s.FontSize(11), s.FontWeight(s.Medium),
	s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
	s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.Accent.Alpha(.08)), s.BorderColor(s.Palette.Accent.Alpha(.35)), s.TextColor(s.Palette.Accent)), feedback,
)

func (b *vaultView) renderStatusPill(e service.PasswordEntry, compact bool) {
	hasStatus := e.Status != ""
	btn := ui.ButtonBase().Label(b.actionLabel("vaultStatus", e.Email)).OnClick(func() { b.statusDialog(e) }).Disabled(b.busy)
	if compact {
		btn.Tooltip(b.T("vaultSetStatus"))
		btn.Style(vaultQuietPill, s.Width(22), s.Padding(0), s.Justify(s.Center), s.NoShrink(true),
			s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(btn.FocusVisible, s.Opacity(1))).
			Children(func() { kit.Icon("plus", 11) })
		return
	}
	btn.Style(vaultQuietPill)
	if hasStatus {
		btn.Style(kit.StatusTone(s.Palette.Accent))
	} else {
		btn.Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(btn.FocusVisible, s.Opacity(1)))
	}
	btn.Children(func() {
		if hasStatus {
			dot(5, s.Palette.Accent)
		} else {
			kit.Icon("plus", 11)
		}
		ui.Text(func() string {
			if !hasStatus {
				return b.T("vaultSetStatus")
			}
			return b.statusLabel(e.Status)
		}).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).TooltipTruncated()
	})
}

func (b *vaultView) renderCoolingPill(e service.PasswordEntry, compact bool) {
	end := e.CoolingEnd()
	hasCooling := end > 0
	coolText := func() string {
		if !hasCooling {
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
	btn := ui.ButtonBase().Label(b.actionLabel("vaultCooling", e.Email)).Tooltip(func() string {
		if !hasCooling {
			return coolText()
		}
		return coolText() + " · " + b.T("vaultCoolingEnd", "time", time.Unix(end, 0).Format(coolingFormat))
	}).OnClick(func() { b.coolingDialog(e) }).Disabled(b.busy)
	if compact {
		btn.Style(vaultQuietPill, s.Width(22), s.Padding(0), s.Justify(s.Center), s.NoShrink(true),
			s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(btn.FocusVisible, s.Opacity(1))).
			Children(func() { kit.Icon("clock", 11) })
		return
	}
	btn.Style(vaultQuietPill)
	if hasCooling {
		btn.Style(
			s.When(func() bool { return b.seconds.Get() < end }, kit.StatusTone(warn)),
			s.When(func() bool { return b.seconds.Get() >= end }, kit.StatusTone(good)),
		)
	} else {
		btn.Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(btn.FocusVisible, s.Opacity(1)))
	}
	btn.Children(func() {
		kit.Icon("clock", 11)
		ui.Text(coolText).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
	})
}

func (b *vaultView) tracking(e service.PasswordEntry) {
	hasStatus, hasCooling := e.Status != "", e.CoolingEnd() > 0
	switch {
	case hasStatus && hasCooling:
		ui.Column().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Start)).Children(func() {
			b.renderStatusPill(e, false)
			b.renderCoolingPill(e, false)
		})
	case hasStatus:
		ui.Row().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
			b.renderStatusPill(e, false)
			b.renderCoolingPill(e, true)
		})
	case hasCooling:
		ui.Row().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
			b.renderCoolingPill(e, false)
			b.renderStatusPill(e, true)
		})
	default:
		ui.Row().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text("—").IgnoreInput(true).AccessHidden(true).Style(
				s.Position(s.Absolute), s.Left(2), s.Top(3), s.FontSize(12),
				s.TextColor(s.Palette.TextMuted), s.Opacity(.48), s.GroupHover(s.Opacity(0)), feedback,
			)
			b.renderStatusPill(e, false)
			b.renderCoolingPill(e, true)
		})
	}
}

type vaultRunningTarget struct {
	name      string
	profileID string
	target    model.BrowserLaunchTarget
}

type vaultBrowserSnapshot struct {
	managed  map[string]vaultRunningTarget
	browsers map[string]vaultRunningTarget
	bindings map[string]model.BrowserLaunchTarget
	running  int
}

func (b *vaultView) stopBrowserRefresh() {
	if b.cancelBrowserRefresh != nil {
		b.cancelBrowserRefresh()
		b.cancelBrowserRefresh = nil
	}
}

func (b *vaultView) watchVaultBrowsers() {
	ui.Watch(b.ready.Get, func(ready, _ bool) {
		if ready {
			b.loadVaultBrowsers()
		}
	})
	ui.Watch(b.window.WindowActive().Get, func(active, _ bool) {
		if active && b.ready.Peek() && !b.window.WindowHidden().Peek() {
			b.loadVaultBrowsers()
		}
	})
	ui.Effect(func() {
		if !b.ready.Get() || b.window.WindowHidden().Get() {
			return
		}
		snap := b.browserStates.Get()
		if snap == nil || snap.running == 0 {
			return
		}
		ui.OnCleanup(b.window.After(5*time.Second, b.loadVaultBrowsers))
	})
}

func (b *vaultView) loadVaultBrowsers() {
	if !b.ready.Peek() || b.Svc == nil {
		return
	}
	svc := b.Svc
	generation := b.generation
	var snap *vaultBrowserSnapshot
	b.Load("vault-browsers", func() error {
		env := service.DesktopAccountBrowsers(svc)
		next := &vaultBrowserSnapshot{
			managed:  make(map[string]vaultRunningTarget),
			browsers: make(map[string]vaultRunningTarget),
			bindings: env.AccountBindings,
		}
		for _, m := range env.ManagedProfiles {
			if m.IsRunning {
				next.managed[m.ID] = vaultRunningTarget{
					name:      m.Name,
					profileID: m.ID,
					target:    model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: m.ID},
				}
				next.running++
			}
		}
		for _, k := range env.Browsers {
			if k.IsRunning {
				next.browsers[k.ID] = vaultRunningTarget{name: k.Name}
				next.running++
			}
		}
		snap = next
		return nil
	}, func(err error) {
		if err == nil && generation == b.generation && b.ready.Peek() {
			b.browserStates.Set(snap)
		}
	})
}

func (b *vaultView) runningBrowser(e service.PasswordEntry) (vaultRunningTarget, bool) {
	snap := b.browserStates.Get()
	if snap == nil {
		return vaultRunningTarget{}, false
	}
	target := e.Profile
	if target.Mode == "" && e.AccountID != "" {
		target = snap.bindings[e.AccountID]
	}
	if target.NeedsConfirmation {
		return vaultRunningTarget{}, false
	}
	switch target.Mode {
	case model.BrowserTargetManagedProfile:
		info, ok := snap.managed[target.ProfileID]
		return info, ok
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		info, ok := snap.browsers[target.BrowserID]
		if !ok {
			return vaultRunningTarget{}, false
		}
		info.target = target
		if target.ProfileDirectory != "" {
			info.name = info.name + " · " + target.ProfileDirectory
		}
		return info, true
	default:
		return vaultRunningTarget{}, false
	}
}

func (b *vaultView) rowBrowserButton(e service.PasswordEntry) {
	if e.AccountID == "" && e.Profile.Mode == "" {
		return
	}
	ui.Dynamic(func() {
		if info, ok := b.runningBrowser(e); ok {
			display := cmp.Or(info.name, b.T("browserTabManaged"))
			if b.mask.Get() {
				display = b.T("browserTabManaged")
			}
			kit.IconButton("power", b.T("browserActionCloseInstance"), func() { b.closeVaultBrowser(info, display) }).
				Label(b.actionLabel("browserActionCloseInstance", e.Email)).
				Tooltip(b.T("browserChipCloseTooltip", "target", display)).
				Disabled(b.busy).
				Style(s.Width(28), s.Height(28), s.Radius(7), s.TextColor(warn),
					s.Hover(s.Background(warn.Alpha(.12)), s.TextColor(warn)))
			return
		}
		kit.IconButton("globe", b.T("vaultOpen"), func() { b.openProfile(e) }).
			Label(b.actionLabel("vaultOpen", e.Email)).Disabled(b.busy).
			Style(s.Width(28), s.Height(28), s.Radius(7), s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(s.Palette.Accent)))
	})
}

func (b *vaultView) closeVaultBrowser(info vaultRunningTarget, display string) {
	svc := b.Svc
	if info.profileID != "" {
		b.run(func() error { return svc.CloseManagedBrowserProfile(info.profileID) }, func() {
			b.Toast(b.T("browserToastClosed", "name", display))
			b.loadVaultBrowsers()
		})
		return
	}
	body := b.T("browserChipCloseTooltip", "target", display) + "\n" + b.T("browserCloseAllIncludeDefaultHint", "target", display)
	b.Confirm(b.T("browserActionCloseBrowser"), body, func() {
		b.run(func() error { return svc.CloseBrowserTarget(info.target) }, func() {
			b.Toast(b.T("browserToastClosed", "name", display))
			b.loadVaultBrowsers()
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

func (b *vaultView) scheduleBrowserRefresh() {
	b.stopBrowserRefresh()
	b.cancelBrowserRefresh = b.window.After(900*time.Millisecond, b.loadVaultBrowsers)
}

func (b *vaultView) confirmLaunch(e service.PasswordEntry, launch func() error) {
	now := b.window.Now().Unix()
	end := e.CoolingEnd()
	if now < e.CoolingStart || now >= end {
		b.run(launch, b.scheduleBrowserRefresh)
		return
	}
	generation := b.generation
	b.Confirm(b.T("vaultCoolingActive"), b.email(e.Email)+"\n"+b.T("vaultCoolingConfirm", "time", b.countdown(end-now), "days", strconv.Itoa(e.CoolingDays)), func() {
		if generation != b.generation || !b.ready.Peek() {
			return
		}
		b.run(launch, func() {
			e.CoolingStart = b.window.Now().Unix()
			b.saveEntry(nil, e, vaultSecretChange{})
			b.scheduleBrowserRefresh()
		})
	})
}
