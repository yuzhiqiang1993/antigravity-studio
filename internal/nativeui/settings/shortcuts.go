package settings

import (
	"errors"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var appBuiltinShortcuts = map[ui.KeyShortcut]bool{
	{Mods: ui.Cmd, Key: ui.Key1}:     true,
	{Mods: ui.Cmd, Key: ui.Key2}:     true,
	{Mods: ui.Cmd, Key: ui.Key3}:     true,
	{Mods: ui.Cmd, Key: ui.Key4}:     true,
	{Mods: ui.Cmd, Key: ui.Key5}:     true,
	{Mods: ui.Cmd, Key: ui.Key6}:     true,
	{Mods: ui.Cmd, Key: ui.Key7}:     true,
	{Mods: ui.Cmd, Key: ui.Key8}:     true,
	{Mods: ui.Cmd, Key: ui.Key9}:     true,
	{Mods: ui.Cmd, Key: ui.Key0}:     true,
	{Mods: ui.Cmd, Key: ui.KeyComma}: true,
	{Mods: ui.Cmd, Key: ui.KeyB}:     true,
	{Mods: ui.Cmd, Key: ui.KeyR}:     true,
	{Mods: ui.Cmd, Key: ui.KeyMinus}: true,
	{Mods: ui.Cmd, Key: ui.KeyEqual}: true,
}

func parseShortcutValue(raw string) ui.KeyShortcut {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ui.KeyShortcut{}
	}
	k, err := ui.ParseKeyShortcut(trimmed)
	if err != nil {
		return ui.KeyShortcut{}
	}
	return k
}

func formatShortcutText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if k, err := ui.ParseKeyShortcut(trimmed); err == nil && !k.IsZero() {
		return k.String()
	}
	return trimmed
}

func (e *editor) loadShortcuts() {
	svc := e.Svc
	if svc == nil {
		return
	}
	var status model.GlobalShortcutsStatus
	e.Load("settings.shortcuts", func() error {
		status = svc.GetGlobalShortcutsStatus()
		return nil
	}, func(err error) {
		if err == nil {
			e.shortcuts.Set(&status)
		}
	})
}

func (e *editor) retryShortcuts() {
	svc := e.Svc
	if svc == nil {
		return
	}
	var status model.GlobalShortcutsStatus
	e.Load("settings.shortcuts.retry", func() error {
		status = svc.RetryGlobalShortcuts()
		return nil
	}, func(err error) {
		if err == nil {
			e.shortcuts.Set(&status)
		}
	})
}

func (e *editor) setShortcutRecording(on bool) {
	if on {
		e.recordingCount++
		if e.recordingCount == 1 && e.Svc != nil {
			e.Svc.SetGlobalShortcutsPaused(true)
		}
		return
	}
	if e.recordingCount <= 0 {
		return
	}
	e.recordingCount--
	if e.recordingCount == 0 && e.Svc != nil {
		e.Svc.SetGlobalShortcutsPaused(false)
	}
}

func (e *editor) resumeShortcutRecordingOnCleanup() {
	if e.recordingCount > 0 {
		e.recordingCount = 0
		if e.Svc != nil {
			e.Svc.SetGlobalShortcutsPaused(false)
		}
	}
}

func (e *editor) trayShortcutAvailable() bool {
	if st := e.shortcuts.Get(); st != nil {
		return st.TrayAvailable
	}
	return true
}

func (e *editor) shortcutSlotStatus(isTray bool) model.GlobalShortcutSlotStatus {
	st := e.shortcuts.Get()
	if st == nil {
		id := model.GlobalShortcutIDToggleWindow
		if isTray {
			id = model.GlobalShortcutIDToggleTray
		}
		return model.GlobalShortcutSlotStatus{ID: id, State: model.GlobalShortcutStateDisabled}
	}
	if isTray {
		return st.Tray
	}
	return st.Window
}

func (e *editor) shortcutsTile() {
	e.coreTile(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.Icon("keyboard", 15).Style(s.TextColor(s.Palette.Accent))
				ui.Text(e.T("settingsGlobalShortcutsTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
			})
			ui.Text(e.T("settingsGlobalShortcutsDesc")).Style(caption)
		})
		ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)), s.Overflow(s.Clip)).Children(func() {
			e.BindSpotlight(e.shortcutRow(
				false,
				"app-window",
				e.T("settingsGlobalShortcutWindowTitle"),
				e.T("settingsGlobalShortcutWindowDesc"),
				func(c *model.AppConfig) *string { return &c.GlobalShowWindowShortcut },
				func(c *model.AppConfig) string { return c.GlobalToggleTrayShortcut },
			), "windowShortcut", 0, false)
			e.BindSpotlight(e.shortcutRow(
				true,
				"layout-grid",
				e.T("settingsGlobalShortcutTrayTitle"),
				e.T("settingsGlobalShortcutTrayDesc"),
				func(c *model.AppConfig) *string { return &c.GlobalToggleTrayShortcut },
				func(c *model.AppConfig) string { return c.GlobalShowWindowShortcut },
			), "trayShortcut", 0, false)
		})
	})
}

func (e *editor) shortcutRow(
	isTray bool,
	icon, title, detail string,
	target func(*model.AppConfig) *string,
	other func(*model.AppConfig) string,
) ui.Element {
	recorded := follow(func() ui.KeyShortcut {
		c := e.preview()
		if c == nil {
			return ui.KeyShortcut{}
		}
		return parseShortcutValue(*target(c))
	})
	disabled := func() bool {
		return e.locked() || (isTray && !e.trayShortcutAvailable())
	}
	recordingLocal := false
	ui.OnCleanup(func() {
		if recordingLocal {
			recordingLocal = false
			e.setShortcutRecording(false)
		}
	})
	return ui.Column().Style(s.Width(s.Fill), s.Padding(13, 16), s.Gap(8), s.MarginBottom(-1),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.50))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.GapX(16), s.GapY(10), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Basis(220), s.Grow(1), s.Align(s.Center), s.Gap(10)).Children(func() {
				kit.Icon(icon, 15).Style(s.TextColor(variantText))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.375))
					ui.Text(detail).Style(caption)
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginLeft(s.AutoMargin), s.NoShrink(true)).Children(func() {
				e.shortcutStatusChip(isTray, target)
				rec := ui.ShortcutRecorder(recorded).
					Label(title).
					Placeholder(e.T("settingsGlobalShortcutPlaceholder")).
					Validate(func(k ui.KeyShortcut) error {
						return e.validateGlobalShortcut(k, other)
					}).
					OnRecording(func(on bool) {
						if on == recordingLocal {
							return
						}
						recordingLocal = on
						e.setShortcutRecording(on)
					})
				rec.Style(s.Width(186), s.MinWidth(160)).Disabled(disabled).OnChange(func() {
					next := recorded.Peek().Accelerator()
					c := e.preview()
					if c == nil || *target(c) == next {
						return
					}
					d := field(c, target, next)
					d.done = func() {
						e.loadShortcuts()
						e.Toast(e.T("settingsConfigSaved"))
					}
					e.submit(d)
				})
			})
		})
		e.shortcutStatusDetail(isTray, target)
	})
}

func (e *editor) validateGlobalShortcut(k ui.KeyShortcut, other func(*model.AppConfig) string) error {
	if appBuiltinShortcuts[k] {
		return errors.New(e.T("settingsGlobalShortcutErrReserved"))
	}
	acc := k.Accelerator()
	c := e.preview()
	otherAcc := ""
	if c != nil {
		otherAcc = other(c)
	}
	if _, _, err := model.NormalizeGlobalShortcutPair(acc, otherAcc, runtime.GOOS); err != nil {
		switch {
		case errors.Is(err, model.ErrGlobalShortcutDuplicate):
			return errors.New(e.T("settingsGlobalShortcutErrDuplicate"))
		case errors.Is(err, model.ErrGlobalShortcutMacOptionOnly):
			return errors.New(e.T("settingsGlobalShortcutErrMacOption"))
		case errors.Is(err, model.ErrGlobalShortcutReserved):
			return errors.New(e.T("settingsGlobalShortcutErrReserved"))
		default:
			return errors.New(e.T("settingsGlobalShortcutErrUnsupported"))
		}
	}
	return nil
}

func (e *editor) shortcutStatusChip(isTray bool, target func(*model.AppConfig) *string) {
	ui.Dynamic(func() {
		c := e.preview()
		if c == nil || *target(c) == "" {
			return
		}
		st := e.shortcutSlotStatus(isTray)
		switch st.State {
		case model.GlobalShortcutStateActive:
			ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(3, 8), s.Radius(999),
				s.Background(s.Palette.Success.Alpha(.12)), s.BorderWidth(1), s.BorderColor(s.Palette.Success.Alpha(.28))).Children(func() {
				ui.Box().Style(s.Size(6), s.Radius(3), s.Background(s.Palette.Success))
				ui.Text(e.T("settingsGlobalShortcutActive")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Success))
			})
		case model.GlobalShortcutStateError:
			ui.Text(e.T("settingsGlobalShortcutFailedBadge")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(3, 8), s.Radius(999),
				s.Background(s.Palette.Danger.Alpha(.12)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.28)), s.TextColor(s.Palette.Danger))
		case model.GlobalShortcutStateUnsupported:
			ui.Text(e.T("settingsGlobalShortcutUnavailableBadge")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(3, 8), s.Radius(999),
				s.Background(s.Palette.Warning.Alpha(.14)), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(.30)), s.TextColor(s.Palette.Warning))
		}
	})
}

func (e *editor) shortcutStatusDetail(isTray bool, target func(*model.AppConfig) *string) {
	ui.Dynamic(func() {
		c := e.preview()
		if c == nil {
			return
		}
		configured := *target(c)
		if isTray && !e.trayShortcutAvailable() {
			ui.Text(e.T("settingsGlobalShortcutReasonNoTray")).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning))
			return
		}
		if configured == "" {
			return
		}
		st := e.shortcutSlotStatus(isTray)
		switch st.State {
		case model.GlobalShortcutStateActive:
			if st.BoundKeys != "" && !strings.EqualFold(st.BoundKeys, configured) && st.BoundKeys != formatShortcutText(configured) {
				ui.Text(e.T("settingsGlobalShortcutBoundBySystem", "keys", st.BoundKeys)).Style(caption, s.FontSize(11.5))
			}
		case model.GlobalShortcutStateError:
			msg := e.shortcutErrorText(st)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.TextColor(s.Palette.Danger))
				button("refresh-cw", e.T("commonRetry"), outline, e.retryShortcuts).Disabled(e.locked).Style(s.Height(24), s.Padding(0, 8), s.FontSize(11.5))
			})
		case model.GlobalShortcutStateUnsupported:
			ui.Text(e.shortcutErrorText(st)).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning))
		}
	})
}

func (e *editor) shortcutErrorText(st model.GlobalShortcutSlotStatus) string {
	switch st.Reason {
	case model.GlobalShortcutReasonConflict:
		return e.T("settingsGlobalShortcutReasonConflict")
	case model.GlobalShortcutReasonNoTray:
		return e.T("settingsGlobalShortcutReasonNoTray")
	case model.GlobalShortcutReasonPortalDenied:
		return e.T("settingsGlobalShortcutReasonPortalDenied")
	case model.GlobalShortcutReasonPortalDesktopEntry:
		return e.T("settingsGlobalShortcutReasonPortalDesktopEntry")
	case model.GlobalShortcutReasonUnsupported:
		return e.T("settingsGlobalShortcutReasonUnsupported")
	default:
		if strings.TrimSpace(st.ErrorMessage) != "" {
			return st.ErrorMessage
		}
		return e.T("settingsGlobalShortcutReasonConflict")
	}
}
