package settings

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const profileWrite = "settings.profile.write"

type profileDialog struct {
	*editor
	close                         func()
	disposed                      bool
	view                          *ui.Signal[*service.DesktopSettingsProfileSnapshot]
	name, selected, failed, query *ui.Signal[string]
	rows                          ui.Reader[[]profileDelta]
}

func (e *editor) profileButton() {
	if e.Private {
		kit.Muted(e.T("privacyModeOn"))
		return
	}
	open := ui.NewSignal(false)
	button("layers", e.T("settingsProfilesTitle"), outline, func() { open.Set(true) }).
		Style(s.Height(28), s.Padding(0, 10)).Disabled(func() bool { return e.locked() || e.Busy(profileWrite) })
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now && e.Busy(profileWrite) {
			open.Set(true)
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		d := &profileDialog{editor: e, close: func() { open.Set(false) }, view: ui.NewSignal[*service.DesktopSettingsProfileSnapshot](nil),
			name: ui.NewSignal(""), selected: ui.NewSignal(""), failed: ui.NewSignal("")}
		ui.OnCleanup(func() { d.disposed = true })
		d.render(panel)
		if e.Svc != nil {
			d.load("")
		}
	})
}

func (d *profileDialog) busy() bool    { return d.locked() || d.Busy(profileWrite) }
func (d *profileDialog) blocked() bool { return d.busy() || d.view.Get() == nil }

func (d *profileDialog) load(preferred string) {
	d.view.Set(nil)
	d.query.Set("")
	d.failed.Set("")
	svc := d.Svc
	var v *service.DesktopSettingsProfileSnapshot
	d.Load("settings.profile.read", func() error {
		var err error
		v, err = service.DesktopSettingsProfiles(svc)
		return err
	}, func(err error) {
		if d.disposed {
			return
		}
		if err != nil {
			d.failed.Set(d.issue(err, "settingsProfileFileError"))
			return
		}
		if _, ok := v.Profiles[preferred]; !ok {
			preferred = ""
			if len(v.Profiles) > 0 {
				preferred = slices.Sorted(maps.Keys(v.Profiles))[0]
			}
		}
		d.selected.Set(preferred)
		d.view.Set(v)
	})
}

func (d *profileDialog) render(panel ui.Element) {
	d.query = ui.NewSignal("")
	ui.Watch(d.selected.Get, func(_, _ string) { d.query.Set("") })
	d.rows = ui.NewMemoFunc(func() []profileDelta {
		if v := d.view.Get(); v != nil {
			return d.profileDiff(v, d.selected.Get())
		}
		return nil
	}, slices.Equal[[]profileDelta])
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title: d.T("settingsProfilesTitle"), Subtitle: d.T("settingsProfilesHint"), Icon: "layers", Width: 680,
		CloseLabel: d.T("commonClose"), OnClose: d.close, FooterBetween: true, CloseDisabled: d.busy,
	}, func() {
		invalid := func() bool {
			name := strings.TrimSpace(d.name.Get())
			return name != "" && !model.ValidProfileName(name)
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
			submit := func() {
				if !d.blocked() && model.ValidProfileName(strings.TrimSpace(d.name.Peek())) {
					d.save(d.name.Peek())
				}
			}
			ui.TextInput(d.name).OnSubmit(submit).Placeholder(d.T("settingsProfileExample")).Label(d.T("settingsProfileExample")).Invalid(invalid).
				Style(fieldStyle, s.Basis(158), s.Grow(1), s.MinWidth(0), s.Height(34), s.Background(softTint), s.When(invalid, s.BorderColor(s.Palette.Danger))).Disabled(d.blocked)
			kit.DialogOutlineButton(d.T("settingsProfileSave"), "plus", submit).Style(s.MarginLeft(s.AutoMargin)).Disabled(func() bool { return d.blocked() || !model.ValidProfileName(strings.TrimSpace(d.name.Get())) })
		})
		ui.Show(invalid, func() {
			ui.Text(d.T("settingsProfileNameInvalid")).Role(ui.RoleAlert).Style(caption, s.TextColor(s.Palette.Danger))
		})
		ui.Dynamic(d.content)
	}, func() {
		kit.DialogQuietButton(d.T("commonDelete"), "trash-2", d.remove).Disabled(func() bool { return d.blocked() || d.selected.Get() == "" })
		ui.Row().Style(s.MaxWidth(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.End), s.MarginLeft(s.AutoMargin), s.Gap(8)).Children(func() {
			kit.DialogOutlineButton(d.T("commonClose"), "", d.close).Disabled(d.busy)
			kit.DialogPrimaryButton(d.T("settingsPresetApplyBtn"), "check", d.apply).Disabled(func() bool { return d.blocked() || len(d.rows.Get()) == 0 })
		})
	})
}

func (d *profileDialog) content() {
	v := d.view.Get()
	switch {
	case d.failed.Get() != "":
		ui.Text(d.failed.Get()).Role(ui.RoleAlert).Style(caption, s.TextColor(s.Palette.Danger))
		kit.DialogOutlineButton(d.T("commonRetry"), "refresh-cw", func() { d.load(d.selected.Peek()) })
	case v == nil:
		kit.Muted(d.T("commonLoading"))
	case len(v.Profiles) == 0:
		kit.Muted(d.T("settingsProfileEmpty"))
	default:
		divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
			kit.DialogSelect(d.selected, slices.Sorted(maps.Keys(v.Profiles)), nil).Label(d.T("settingsProfilesTitle")).Style(s.Grow(1), s.Basis(158), s.MinWidth(0)).Disabled(d.busy)
			kit.DialogOutlineButton(d.T("settingsProfileReplace"), "refresh-cw", func() { d.save(d.selected.Peek()) }).Style(s.MarginLeft(s.AutoMargin)).Disabled(d.busy)
		})
		ui.Dynamic(func() {
			if err := v.Blocked[d.selected.Get()]; err != nil {
				ui.Text(d.issue(err, "commonError")).Role(ui.RoleAlert).Style(caption, s.TextColor(s.Palette.Danger))
				return
			}
			rows := d.rows.Get()
			if len(rows) == 0 {
				kit.Muted(d.T("settingsProfileSame"))
				return
			}
			ui.Text(d.T("settingsProfileDiff", "count", strconv.Itoa(len(rows)))).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			if len(rows) < 12 {
				profileDiffRows(rows)
				return
			}
			search := ui.SearchField(d.query).Placeholder(d.T("settingsSearchPlaceholder")).Label(d.T("settingsSearchPlaceholder")).Style(fieldStyle, s.Width(s.Fill), s.PaddingX(28))
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
			ui.Dynamic(func() {
				term := strings.ToLower(strings.TrimSpace(d.query.Get()))
				var matches []profileDelta
				for _, row := range rows {
					if term == "" || strings.Contains(strings.ToLower(row.label+" "+row.from+" "+row.to), term) {
						matches = append(matches, row)
					}
				}
				if len(matches) == 0 {
					kit.Muted(d.T("settingsSearchEmpty"))
					return
				}
				profileDiffRows(matches)
			})
		})
	}
}

func profileDiffRows(rows []profileDelta) {
	ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.Background(softTint), s.Padding(2, 12)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border.Alpha(.55)}).Children(func() {
		for _, row := range rows {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.GapX(12), s.GapY(4), s.PaddingY(7), s.FontSize(12.5)).Children(func() {
				ui.Text(row.label).Style(s.Basis(176), s.Grow(1), s.MinWidth(0), s.MaxLines(2), s.BreakAll(true)).TooltipTruncated()
				ui.Row().Style(s.Basis(234), s.Grow(1.45), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
					value := s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.BreakAll(true))
					ui.Text(row.from).Style(value, s.TextAlign(s.End), s.TextColor(variantText))
					kit.Icon("arrow-right", 13).Style(s.TextColor(variantText))
					ui.Text(row.to).Style(value, s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold))
				})
			})
		}
	})
}

func (d *profileDialog) issue(err error, fallback string) string {
	switch {
	case errors.Is(err, service.ErrConfigConflict), errors.Is(err, model.ErrProfileConflict):
		return d.T("settingsProfileStale")
	case errors.Is(err, model.ErrProfileReference):
		return d.T("settingsProfileReference")
	case errors.Is(err, model.ErrProfileProxy):
		return d.T("settingsProfileProxy")
	case errors.Is(err, model.ErrProfileName):
		return d.T("settingsProfileNameInvalid")
	case errors.Is(err, model.ErrProfileInvalid):
		return d.T("settingsProfileFileError")
	case errors.Is(err, service.ErrRelayPoolEmpty):
		return d.T("accountsRelayEmptyPoolTooltip")
	case errors.Is(err, service.ErrRelayHostOnlyPool):
		return d.T("accountsRelayHostOnlyPoolTooltip")
	case errors.Is(err, service.ErrRelayRequiresMultipleAccounts):
		return d.T("accountsRelaySingleAccountTooltip")
	}
	return d.T(fallback)
}

func (d *profileDialog) write(work func() error, applied bool, done func()) {
	if d.disposed || d.blocked() {
		return
	}
	var result error
	d.Do(profileWrite, func() error {
		result = work()
		return nil
	}, func() {
		if applied {
			d.refresh()
		}
		if d.disposed {
			return
		}
		if result != nil {
			fallback := "settingsProfileFileError"
			if applied {
				fallback = "commonError"
			}
			d.Error(errors.New(d.issue(result, fallback)))
			d.load(d.selected.Peek())
			return
		}
		done()
	})
}

func (d *profileDialog) save(input string) {
	if d.blocked() {
		return
	}
	name := strings.TrimSpace(input)
	if !model.ValidProfileName(name) {
		d.Error(errors.New(d.T("settingsProfileNameInvalid")))
		return
	}
	v, svc := d.view.Peek(), d.Svc
	existing := v.MatchingName(name)
	if existing != "" {
		name = existing
	}
	run := func() {
		d.write(func() error { return service.SaveDesktopSettingsProfile(svc, name, v) }, false, func() {
			if strings.EqualFold(strings.TrimSpace(d.name.Peek()), name) {
				d.name.Set("")
			}
			d.load(name)
			d.Toast(d.T("settingsConfigSaved"))
		})
	}
	if existing != "" {
		d.ConfirmDanger(d.T("settingsProfileReplace"), d.T("settingsProfileOverwrite", "name", name), d.T("settingsProfileReplace"), run)
		return
	}
	run()
}

func (d *profileDialog) remove() {
	if d.blocked() || d.selected.Peek() == "" {
		return
	}
	name, v, svc := d.selected.Peek(), d.view.Peek(), d.Svc
	d.ConfirmDanger(d.T("commonDelete"), d.T("settingsProfileDelete", "name", name), d.T("commonDelete"), func() {
		d.write(func() error { return service.DeleteDesktopSettingsProfile(svc, name, v) }, false, func() { d.load("") })
	})
}

func (d *profileDialog) apply() {
	if d.blocked() || len(d.rows.Get()) == 0 {
		return
	}
	name, v, svc := d.selected.Peek(), d.view.Peek(), d.Svc
	run := func() {
		d.write(func() error { return service.ApplyDesktopSettingsProfile(svc, name, v) }, true, func() {
			d.previewPreset.Set("")
			d.close()
			d.Toast(d.T("settingsPresetApplied", "name", name))
		})
	}
	var warnings []string
	// 搜索只筛选预览。应用前再指出真正生效的总项数。
	if strings.TrimSpace(d.query.Peek()) != "" {
		warnings = append(warnings, d.T("settingsProfileDiff", "count", strconv.Itoa(len(d.rows.Get()))))
	}
	src, dst := v.Current, v.Profiles[name]
	if src.Outbound != dst.Outbound || src.HostProxyEnv != dst.HostProxyEnv {
		warnings = append(warnings, d.T("settingsProfileNetwork"))
	}
	if !src.Lightweight && dst.Lightweight {
		warnings = append(warnings, d.T("settingsLightweightModeConfirmDesc"))
	}
	if len(warnings) > 0 {
		d.Confirm(d.T("settingsPresetConfirmTitle", "name", name), strings.Join(warnings, "\n\n"), run)
		return
	}
	run()
}
