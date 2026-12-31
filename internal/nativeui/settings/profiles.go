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
	close                  func()
	disposed               bool
	view                   *ui.Signal[*service.DesktopSettingsProfileSnapshot]
	name, selected, failed *ui.Signal[string]
	rows                   ui.Reader[[]profileDelta]
}

func (e *editor) profileButton() {
	if e.Private {
		kit.Muted(e.T("privacyModeOn"))
		return
	}
	open := ui.NewSignal(false)
	button("layers", e.T("settingsProfilesTitle"), outline, func() { open.Set(true) }).
		Style(s.Height(28), s.Padding(0, 10)).Disabled(func() bool { return e.locked() || e.Busy(profileWrite) })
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
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			submit := func() { d.save(d.name.Peek()) }
			ui.TextInput(d.name).OnSubmit(submit).Placeholder(d.T("settingsProfileExample")).Label(d.T("settingsProfileExample")).
				Style(fieldStyle, s.Grow(1), s.MinWidth(0), s.Height(34), s.PaddingX(10), s.Background(softTint)).Disabled(d.blocked)
			kit.DialogOutlineButton(d.T("settingsProfileSave"), "plus", submit).Disabled(func() bool { return d.blocked() || strings.TrimSpace(d.name.Get()) == "" })
		})
		ui.Dynamic(d.content)
	}, func() {
		kit.DialogQuietButton(d.T("commonDelete"), "trash-2", d.remove).Disabled(func() bool { return d.blocked() || d.selected.Get() == "" })
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.DialogOutlineButton(d.T("commonClose"), "", d.close).Disabled(d.busy)
			kit.DialogPrimaryButton(d.T("settingsPresetApplyBtn"), "check", d.apply).Disabled(func() bool { return d.blocked() || len(d.rows.Get()) == 0 })
		})
	})
}

func (d *profileDialog) content() {
	v := d.view.Get()
	switch {
	case d.failed.Get() != "":
		kit.Muted(d.failed.Get())
		kit.DialogOutlineButton(d.T("commonRetry"), "refresh-cw", func() { d.load(d.selected.Peek()) })
	case v == nil:
		kit.Muted(d.T("commonLoading"))
	case len(v.Profiles) == 0:
		kit.Muted(d.T("settingsProfileEmpty"))
	default:
		divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			kit.DialogSelect(d.selected, slices.Sorted(maps.Keys(v.Profiles)), nil).Label(d.T("settingsProfilesTitle")).Style(s.Grow(1), s.MinWidth(0)).Disabled(d.busy)
			kit.DialogOutlineButton(d.T("settingsProfileReplace"), "refresh-cw", func() { d.save(d.selected.Peek()) }).Disabled(d.busy)
		})
		ui.Dynamic(func() {
			if err := v.Blocked[d.selected.Get()]; err != nil {
				kit.Muted(d.issue(err, "commonError"))
				return
			}
			rows := d.rows.Get()
			if len(rows) == 0 {
				kit.Muted(d.T("settingsProfileSame"))
				return
			}
			ui.Text(d.T("settingsProfileDiff", "count", strconv.Itoa(len(rows)))).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(softTint), s.Padding(6, 14), s.Gap(2)).Children(func() {
				for _, row := range rows {
					profileDiffRow(row)
				}
			})
		})
	}
}

func profileDiffRow(row profileDelta) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingY(7), s.FontSize(12.5)).Children(func() {
		ui.Text(row.label).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(2), s.BreakAll(true)).TooltipTruncated()
		ui.Text(row.from).Style(s.MaxWidth(s.Percent(39)), s.TextColor(variantText), s.BreakAll(true))
		kit.Icon("arrow-right", 13)
		ui.Text(row.to).Style(s.MaxWidth(s.Percent(39)), s.TextColor(primary), s.FontWeight(s.Semibold), s.BreakAll(true))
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
			d.name.Set("")
			d.load(name)
			d.Toast(d.T("settingsConfigSaved"))
		})
	}
	if existing != "" {
		d.Confirm(d.T("settingsProfileReplace"), d.T("settingsProfileOverwrite", "name", name), run)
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
