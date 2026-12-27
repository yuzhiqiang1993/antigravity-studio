package composer

import (
	"cmp"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func petSlot(preview model.HostComposerPetPreview, dark bool) (*model.ActiveComposerPetSlot, bool) {
	pet := preview.Pet
	if preview.Status != "supported" || pet == nil {
		return nil, false
	}
	if preview.HostThemeMode == "dark" || preview.HostThemeMode == "light" {
		dark = preview.HostThemeMode == "dark"
	}
	if pet.Light == nil || dark && pet.Dark != nil {
		return pet.Dark, true
	}
	return pet.Light, false
}

func (c *controller) petDescription(p model.HostComposerPetPreview) string {
	name := c.safeText(p.ThemeName)
	if c.Private {
		name = ""
	}
	switch p.Status {
	case "":
		return c.T("commonLoading")
	case "supported":
		if name != "" {
			return c.T("composerHudPetActiveThemeDesc", "name", name)
		}
		return c.T("composerHudOctopusDesc")
	case "no_pet":
		if name != "" {
			return c.T("composerHudPetUnsupportedThemeNamed", "name", name)
		}
		return c.T("composerHudPetUnsupportedTheme")
	case "discovery_disabled":
		return c.T("composerHudPetDiscoveryDisabled")
	default:
		return c.T("composerHudPetNoThemeHint")
	}
}

func (c *controller) petRow(p model.HostComposerPetPreview) {
	slot, _ := petSlot(p, ui.Current().Theme().Dark)
	enabled := func() bool { return slot != nil && !c.config().HideOctopus }
	loaded := p.Status != ""
	hint := c.petDescription(p)
	if !loaded {
		hint = c.T("composerHudOctopusDesc")
	}
	c.prefRow("composerHudOctopusLabel", enabled, func() { kit.Icon("sparkles", 14) }, func() {
		kit.Toolbar(func() {
			ui.Text(c.T("composerHudOctopusLabel")).Style(labelStyle)
			if loaded && slot == nil {
				ui.Text(c.T("composerHudPetUnavailableBadge")).Style(pillStyle)
			}
		})
		ui.Text(hint).Style(hintStyle)
		ui.Show(func() bool { return loaded && (!enabled() || len(slot.Stages) == 0) }, func() {
			kit.Toolbar(func() {
				link := func(label string, click func()) {
					ui.ButtonBase().Label(label).Style(s.TextColor(kit.TitleColor), s.FontSize(12), s.Height(20), s.Hover(s.Underline(true)), focusRing).OnClick(click).Children(func() { ui.Text(label) })
				}
				link(c.T("assistantCopyCheck"), func() { c.copyText(c.T("assistantPetCheck"), "assistantCheckCopied") })
				if slot == nil && c.Navigate != nil {
					link(c.T("navCustomize"), func() { c.Navigate("customize") })
				}
			})
		})
	}, func() {
		ui.Dynamic(func() {
			var summary string
			if slot != nil {
				v := currentPet(c.config(), slot)
				summary = fmt.Sprintf("%d%% · %.1fx", v.size, float64(v.speed)/100)
				if v.custom && len(slot.Stages) > 0 {
					summary += fmt.Sprintf(" · %d/%d%%", v.low, v.high)
				}
			}
			chip := c.settingsChip("composerHudPetTuneTitle", summary, "pet", enabled(), enabled())
			if slot == nil {
				tooltip(chip, func() string { return hint })
			} else if !enabled() {
				tooltip(chip, func() string { return c.T("composerHudPetTurnOnFirstHint") })
			}
		})
		if slot == nil {
			switchControl(ui.NewSignal(false), c.T("composerHudOctopusLabel")).Disabled(true)
			return
		}
		c.toggle("composerHudOctopusLabel", enabled, func(v *model.ComposerHUDConfig, on bool) { v.HideOctopus = !on })
	})
}

type petValues struct {
	size, speed, low, high int
	custom                 bool
}

func currentPet(cfg model.ComposerHUDConfig, slot *model.ActiveComposerPetSlot) petValues {
	v := petValues{size: cmp.Or(cfg.PetSizeScale, 100), speed: cmp.Or(cfg.PetSpeedScale, 100), low: 40}
	if len(slot.Stages) != 0 {
		v.low = cmp.Or(slot.Stages[0].MinContextPct, 40)
	}
	v.high = max(70, v.low+10)
	if len(slot.Stages) > 1 {
		v.high = cmp.Or(slot.Stages[1].MinContextPct, v.high)
	}
	if thresholds := cfg.PetStageThresholds; len(thresholds) != 0 {
		v.custom = true
		v.low = thresholds[0]
		v.high = (v.low + 101) / 2
		if len(thresholds) > 1 {
			v.high = thresholds[1]
		}
	}
	v.low = max(1, min(98, v.low))
	v.high = max(v.low+1, min(99, v.high))
	return v
}

func (v petValues) apply(prev petValues, cfg *model.ComposerHUDConfig) {
	if prev.size != v.size {
		cfg.PetSizeScale = v.size
	}
	if prev.speed != v.speed {
		cfg.PetSpeedScale = v.speed
	}
	if prev.custom != v.custom || v.custom && (v.low != prev.low || v.high != prev.high) {
		cfg.PetStageThresholds = nil
		if v.custom {
			cfg.PetStageThresholds = []int{v.low, v.high}
		}
	}
}

type petDraft struct {
	size, speed, low, high *ui.Signal[float64]
	custom                 *ui.Signal[bool]
}

func (d petDraft) get() petValues {
	return petValues{size: int(d.size.Get()), speed: int(d.speed.Get()), low: int(d.low.Get()), high: int(d.high.Get()), custom: d.custom.Get()}
}

func (c *controller) petDialog(panel ui.Element, cfg model.ComposerHUDConfig, p model.HostComposerPetPreview) {
	slot, dark := petSlot(p, ui.Untrack(func() bool { return ui.Current().Theme().Dark }))
	if slot == nil || cfg.HideOctopus {
		kit.Empty(c.T("composerHudPetUnavailableBadge"), c.petDescription(p))
		ui.Button(c.T("commonClose")).OnClick(c.dismiss)
		return
	}
	panel.Label(c.T("composerHudPetDialogTitle")).Style(s.Width(436), dialogHeight(.9), s.Padding(0), s.Gap(0), s.Overflow(s.Clip), s.Background(surface))
	v := currentPet(cfg, slot)
	defaults := currentPet(model.ComposerHUDConfig{}, slot)
	d := petDraft{ui.NewSignal(float64(v.size)), ui.NewSignal(float64(v.speed)), ui.NewSignal(float64(v.low)), ui.NewSignal(float64(v.high)), ui.NewSignal(v.custom)}
	detail := c.T("composerHudPetTuneTitle")
	if !c.Private && p.ThemeName != "" {
		detail = c.T("composerHudPetDialogThemeBadge", "name", c.safeText(p.ThemeName))
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(16, 20, 14, 20), s.Gap(12), s.TextColor(white), ui.GradientFill(sea)).Children(func() {
		ui.Row().Style(kit.ToolbarStyle, s.Wrap(false)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Basis(0), s.Gap(2)).Children(func() {
				ui.Text(c.T("composerHudPetDialogTitle")).Style(s.SingleLine(true), s.FontWeight(s.Semibold), s.FontSize(14.5), s.LineHeight(1.375))
				ui.Text(detail).Style(s.SingleLine(true), s.FontSize(11), s.LineHeight(1.5), s.TextColor(s.Hex("#e0f2fecc"))).Tooltip(detail)
			})
			c.petActions(d, v, defaults)
		})
		ui.Dynamic(func() {
			active, night := petSlot(p, ui.Current().Theme().Dark)
			if active == nil {
				active, night = slot, dark
			}
			c.spritePreview(p.Pet, active, night, d)
		})
	})
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(0), s.Padding(16, 20), s.Gap(16)).Children(func() {
		c.petScale("composerHudPetScaleLabel", d.size, 75, 150, 5, []petPreset{
			{80, "composerHudPetScalePresetSmall"}, {100, "composerHudPetScaleDefault"}, {125, "composerHudPetScalePresetMedium"}, {150, "composerHudPetScalePresetLarge"},
		})
		c.petScale("composerHudPetSpeedLabel", d.speed, 50, 200, 10, []petPreset{
			{70, "composerHudPetSpeedPresetSlow"}, {100, "composerHudPetScaleDefault"}, {140, "composerHudPetSpeedPresetFast"}, {180, "composerHudPetSpeedPresetSprint"},
		})
		if len(slot.Stages) > 0 {
			c.petThresholds(d, defaults)
		}
	})
}

var sea = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
	{Color: s.Hex("#0b2440")}, {At: .6, Color: s.Hex("#103a63")}, {At: 1, Color: s.Hex("#0e4f7a")},
}}

func (c *controller) petActions(d petDraft, initial, defaults petValues) {
	saved := ui.NewSignal(initial)
	attempted := ui.NewSignal(false)
	commit := func(closeAfter bool) {
		next, prev := d.get(), saved.Peek()
		if next == prev || next.low >= next.high || c.saving() || c.dialog.Peek() != "pet" {
			return
		}
		attempted.Set(true)
		c.save(func(cfg *model.ComposerHUDConfig) { next.apply(prev, cfg) }, func() {
			saved.Set(next)
			if closeAfter && c.dialog.Peek() == "pet" {
				c.dismiss()
			}
		})
	}
	// 合并连续拖动，避免每个像素都落盘并推送一次。失败时保留草稿供手动重试。
	ui.Watch(d.get, func(next, prev petValues) {
		if next.low >= next.high {
			if next.low != prev.low {
				d.low.Set(float64(next.high - 1))
			} else {
				d.high.Set(float64(next.low + 1))
			}
			return
		}
		attempted.Set(false)
		if next != saved.Peek() {
			ui.OnCleanup(ui.Current().After(300*time.Millisecond, func() { commit(false) }))
		}
	})
	ui.Show(func() bool { return d.get() != defaults }, func() {
		label := c.T("composerHudPetResetAll")
		ui.ButtonBase().Label(label).Style(compact, s.Background(white.Alpha(.15)), s.TextColor(white), s.Hover(s.Background(white.Alpha(.25)))).Disabled(c.saving).OnClick(func() {
			c.Confirm(label, c.T("composerHudPetDialogTitle"), func() {
				d.size.Set(100)
				d.speed.Set(100)
				d.custom.Set(false)
				d.low.Set(float64(defaults.low))
				d.high.Set(float64(defaults.high))
			})
		}).Children(func() { kit.Icon("rotate-ccw", 12); ui.Text(label) })
	})
	ui.Show(c.saving, func() { spin(kit.Icon("loader-circle", 14).Label(c.T("composerHudDialogSavingHint"))) })
	ui.Show(func() bool { return attempted.Get() && !c.saving() && d.get() != saved.Get() }, func() {
		ui.PrimaryButton(c.T("composerHudOptimizeSaveBtn")).Style(primaryButton).OnClick(func() { commit(false) })
	})
	kit.IconButton("x", c.T("commonClose"), func() {
		if d.get() != saved.Peek() {
			commit(true)
		} else {
			c.dismiss()
		}
	}).Disabled(c.saving).Style(s.Width(28), s.Height(28), s.TextColor(white), s.Background(white.Alpha(.10)), s.Hover(s.Background(white.Alpha(.20)), s.TextColor(white)), feedback)
}

type petPreset struct {
	value float64
	key   string
}

func (c *controller) petScale(label string, value *ui.Signal[float64], lo, hi, step float64, choices []petPreset) {
	format := func() string {
		if label == "composerHudPetSpeedLabel" {
			return fmt.Sprintf("%.1fx", value.Get()/100)
		}
		return fmt.Sprintf("%.0f%%", value.Get())
	}
	ui.Column().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(kit.ToolbarStyle, s.FontSize(12.5), s.FontWeight(s.Semibold), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(c.T(label))
			ui.Text(format).Style(s.TextColor(kit.TitleColor))
		})
		ui.Box().Style(s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(6)).Children(func() {
			for _, opt := range choices {
				name := c.T(opt.key)
				ui.ButtonBase().Label(name).Tooltip(name).Disabled(c.saving).Checked(func() bool { return value.Get() == opt.value }).Style(outlined, s.Height(28), s.FontSize(11.5), s.FontWeight(s.Medium), s.Padding(0, 3), s.Background(low), s.TextColor(secondary),
					s.Dynamic(func() s.Attr {
						return s.Checked(s.Background(primary()), s.BorderColor(primary()), s.TextColor(white), s.FontWeight(s.Semibold))
					})).OnClick(func() { value.Set(opt.value) }).Children(func() { ui.Text(name).Style(s.SingleLine(true)) })
			}
		})
		pct := func() s.Length { return s.Percent(float32((value.Get() - lo) * 100 / (hi - lo))) }
		ui.SliderBase(value, lo, hi, ui.SliderOptions{Step: step}).Group().Label(c.T(label)).Tooltip(format).Disabled(c.saving).Style(sliderStyle).Children(func() {
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(s.Palette.SurfacePressed)).Children(func() {
				ui.Box().Style(s.Width(pct), s.Height(6), s.Radius(3), s.Background(primary), trackMotion)
			})
			sliderThumb(pct)
		})
	})
}
