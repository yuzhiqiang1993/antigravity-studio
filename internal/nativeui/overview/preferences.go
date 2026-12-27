package overview

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *dashboard) promptPreferences(cfg *model.ComposerHUDConfig, options []model.TitleModelOption) {
	d.modelChoice("composerHudOptimizeModelLabel", &cfg.OptimizeModel, options)
	predict := d.togglePref("composerHudPredictionLabel", &cfg.DisablePromptPrediction, true)
	kit.Muted(d.T("composerHudPredictionDesc"))
	ui.Show(predict, func() { d.modelChoice("composerHudPredictionModelLabel", &cfg.PredictionModel, options) })
	ui.Divider()
	d.optimizeShortcut(cfg)
	if !d.Private && !sensitive.MatchString(cfg.OptimizeCustomPrompt) {
		d.customPrompt(cfg)
	} else {
		kit.Muted(d.T("commonHideSecret"))
	}
	kit.Heading(d.T("composerHudOptimizeContextSectionTitle"))
	d.togglePref("composerHudOptimizeContextWorkspaceLabel", &cfg.OptimizeDisableWorkspace, true)
	kit.Muted(d.T("composerHudOptimizeContextWorkspaceDesc"))
	d.togglePref("composerHudOptimizeContextRulesLabel", &cfg.OptimizeIncludeRules, false)
	kit.Muted(d.T("composerHudOptimizeContextRulesDesc"))
	d.togglePref("composerHudOptimizeContextHistoryLabel", &cfg.OptimizeDisableHistory, true)
	kit.Muted(d.T("composerHudOptimizeContextHistoryDesc"))
}

func (d *dashboard) customPrompt(cfg *model.ComposerHUDConfig) {
	prompt := ui.NewSignal(cfg.OptimizeCustomPrompt)
	set := func(value string) { prompt.Set(value); cfg.OptimizeCustomPrompt = value }
	zh := model.IsChineseLanguage(d.Lang)
	kit.Toolbar(func() {
		kit.Heading(d.T("composerHudOptimizeCustomPromptLabel"))
		kit.Spacer()
		ui.Text(func() string {
			return fmt.Sprintf("%d / %d", len([]rune(prompt.Get())), model.PromptOptimizeCustomPromptMaxRunes)
		}).Style(muted)
		ui.Button(d.T("composerHudOptimizeRestoreDefaultPromptBtn")).OnClick(func() { set("") })
	})
	ui.TextArea(prompt).Lines(3, 6).Placeholder(model.DefaultPromptOptimizeInstruction(zh)).Label(d.T("composerHudOptimizeCustomPromptLabel")).OnChange(func() { cfg.OptimizeCustomPrompt = prompt.Peek() }).Scrollbars(false)
	kit.Muted(d.T("composerHudOptimizePresetsLabel"))
	kit.Toolbar(func() {
		for _, preset := range []struct{ id, label string }{
			{"minimal", "composerHudOptimizePresetMinimal"}, {"engineering", "composerHudOptimizePresetEngineering"}, {"bugfix", "composerHudOptimizePresetBugfix"},
			{"review", "composerHudOptimizePresetReview"}, {"ui", "composerHudOptimizePresetUi"}, {"writing", "composerHudOptimizePresetWriting"},
		} {
			text := model.MergePromptOptimizeInstructions("", []string{preset.id}, zh)
			alt := model.MergePromptOptimizeInstructions("", []string{preset.id}, !zh)
			match := func(v string) bool { return strings.TrimSpace(v) == text || strings.TrimSpace(v) == alt }
			ui.Button(func() string {
				if slices.ContainsFunc(strings.Split(prompt.Get(), "\n"), match) {
					return "✓  " + d.T(preset.label)
				}
				return d.T(preset.label)
			}).Style(compact).Tooltip(text).OnClick(func() {
				lines := strings.Split(prompt.Peek(), "\n")
				if slices.ContainsFunc(lines, match) {
					lines = slices.DeleteFunc(lines, match)
				} else {
					lines = append(lines, text)
				}
				set(strings.TrimSpace(strings.Join(lines, "\n")))
			})
		}
	})
}

var punctuation = map[ui.Key]string{
	ui.KeyMinus: "Minus", ui.KeyEqual: "Equal", ui.KeyComma: "Comma", ui.KeyPeriod: "Period", ui.KeySlash: "Slash",
	ui.KeySemicolon: "Semicolon", ui.KeyQuote: "Quote", ui.KeyBracketLeft: "BracketLeft", ui.KeyBracketRight: "BracketRight",
	ui.KeyBackslash: "Backslash", ui.KeyBackquote: "Backquote",
}

func readShortcut(raw string) ui.KeyShortcut {
	var key ui.KeyShortcut
	for _, part := range strings.Split(model.EffectivePromptOptimizeShortcut(raw), "+") {
		switch part {
		case "Ctrl":
			key.Mods |= ui.Ctrl
		case "Mod":
			key.Mods |= ui.Cmd
		case "Alt":
			key.Mods |= ui.Alt
		case "Shift":
			key.Mods |= ui.Shift
		case "Meta":
			key.Mods |= ui.Super
		case model.DisabledPromptOptimizeShortcut:
			return ui.KeyShortcut{}
		default:
			for k, name := range punctuation {
				if name == part {
					key.Key = k
					return key
				}
			}
			v, _ := ui.ParseKeyShortcut(strings.TrimPrefix(strings.TrimPrefix(part, "Key"), "Digit"))
			key.Key = v.Key
		}
	}
	return key
}

func shortcutValue(key ui.KeyShortcut) string {
	if key.IsZero() {
		return model.DisabledPromptOptimizeShortcut
	}
	var parts []string
	if key.Mods&ui.Cmd != 0 {
		parts = append(parts, "Mod")
	}
	if ui.Cmd != ui.Ctrl && key.Mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if key.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if key.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if ui.Cmd != ui.Super && key.Mods&ui.Super != 0 {
		parts = append(parts, "Meta")
	}
	code := punctuation[key.Key]
	switch {
	case key.Key >= ui.KeyA && key.Key <= ui.KeyZ:
		code = "Key" + string(rune('A'+key.Key-ui.KeyA))
	case key.Key >= ui.Key0 && key.Key <= ui.Key9:
		code = "Digit" + string(rune('0'+key.Key-ui.Key0))
	case key.Key >= ui.KeyF1 && key.Key <= ui.KeyF12:
		code = "F" + count(1+int(key.Key-ui.KeyF1))
	}
	if code == "" {
		return ""
	}
	return strings.Join(append(parts, code), "+")
}

func (d *dashboard) optimizeShortcut(cfg *model.ComposerHUDConfig) {
	key := ui.NewSignal(readShortcut(cfg.OptimizeShortcut))
	kit.Toolbar(func() {
		kit.Muted(d.T("composerHudOptimizeShortcutLabel"))
		ui.ShortcutRecorder(key).Label(d.T("composerHudOptimizeShortcutLabel")).Placeholder(d.T("composerHudOptimizeShortcutDisabled")).Validate(func(v ui.KeyShortcut) error {
			value := shortcutValue(v)
			if value == "" {
				return errors.New(d.T("composerHudOptimizeShortcutErrUnsupported"))
			}
			if model.NormalizePromptOptimizeShortcut(value) == "" && value != model.DefaultPromptOptimizeShortcut {
				return errors.New(d.T("composerHudOptimizeShortcutErrReserved"))
			}
			return nil
		}).OnChange(func() { cfg.OptimizeShortcut = shortcutValue(key.Peek()) })
		ui.Button(d.T("composerHudOptimizeShortcutResetBtn")).OnClick(func() { key.Set(readShortcut("")); cfg.OptimizeShortcut = "" })
		ui.Button(d.T("composerHudOptimizeShortcutDisableBtn")).OnClick(func() { key.Set(ui.KeyShortcut{}); cfg.OptimizeShortcut = model.DisabledPromptOptimizeShortcut })
	})
}

func (d *dashboard) petPreferences(cfg *model.ComposerHUDConfig, preview model.HostComposerPetPreview) {
	enabled := d.togglePref("composerHudOctopusLabel", &cfg.HideOctopus, true)
	if preview.Status != "supported" || preview.Pet == nil {
		key := "composerHudPetNoThemeHint"
		if preview.Status == "discovery_disabled" {
			key = "composerHudPetDiscoveryDisabled"
		} else if preview.Status == "no_pet" {
			key = "composerHudPetUnsupportedTheme"
		}
		kit.Muted(d.T(key))
		ui.Button(d.T("navCustomize")).OnClick(func() { d.showHUD.Set(false); d.Navigate("customize") })
		return
	}
	if !d.Private && preview.ThemeName != "" {
		kit.Muted(d.T("composerHudPetDialogThemeBadge", "name", d.display(preview.ThemeName)))
	}
	reset := ui.NewSignal(0)
	ui.Show(enabled, func() {
		ui.DynamicOn(reset.Get, func(_ int) {
			d.petScale("composerHudPetScaleLabel", &cfg.PetSizeScale, 75, 150)
			d.petScale("composerHudPetSpeedLabel", &cfg.PetSpeedScale, 50, 200)
			if slot := cmp.Or(preview.Pet.Light, preview.Pet.Dark); slot != nil && len(slot.Stages) > 0 {
				d.petStages(cfg, slot.Stages)
			}
			ui.Button(d.T("composerHudPetResetAll")).OnClick(func() {
				cfg.PetSizeScale = 0
				cfg.PetSpeedScale = 0
				cfg.PetStageThresholds = nil
				reset.Set(reset.Peek() + 1)
			})
		})
	}, func() { kit.Muted(d.T("composerHudPetTurnOnFirstHint")) })
}

func (d *dashboard) petScale(label string, field *int, low, high float64) {
	v := ui.NewSignal(float64(cmp.Or(*field, 100)))
	ui.Row().Style(s.Gap(12)).Children(func() {
		ui.Text(d.T(label)).Style(s.Width(144))
		ui.StepSlider(v, low, high, 1).Label(d.T(label)).OnChange(func() { *field = int(v.Peek()) }).Style(s.Grow(1))
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", v.Get()) }).Style(s.Width(54))
	})
}

func (d *dashboard) petStages(cfg *model.ComposerHUDConfig, stages []model.ActiveComposerPetStage) {
	var levels []int
	for _, stage := range stages {
		if stage.MinContextPct > 0 && stage.MinContextPct < 100 {
			levels = append(levels, stage.MinContextPct)
		}
	}
	if len(cfg.PetStageThresholds) > 0 {
		levels = slices.Clone(cfg.PetStageThresholds)
	}
	if len(levels) == 0 {
		return
	}
	if len(levels) == 1 {
		levels[0] = min(98, levels[0])
		levels = append(levels, (levels[0]+100)/2)
	}
	first, second := ui.NewSignal(float64(levels[0])), ui.NewSignal(float64(levels[1]))
	custom := ui.NewSignal(len(cfg.PetStageThresholds) > 0)
	update := func() {
		if custom.Peek() {
			cfg.PetStageThresholds = []int{int(first.Peek()), int(second.Peek())}
		} else {
			cfg.PetStageThresholds = nil
		}
	}
	ui.Switch(custom, d.T("composerHudPetStagesSwitchCustom")).OnChange(update)
	ui.Show(custom, func() {
		kit.Toolbar(func() {
			kit.Muted(d.T("composerHudPetStage2ThresholdLabel"))
			ui.NumberInput(first, 1, 98, 1).Label(d.T("composerHudPetStage2Label")).OnChange(update)
			kit.Muted(d.T("composerHudPetStage3ThresholdLabel"))
			ui.NumberInput(second, 2, 99, 1).Label(d.T("composerHudPetStage3Label")).OnChange(update)
		})
	})
}
