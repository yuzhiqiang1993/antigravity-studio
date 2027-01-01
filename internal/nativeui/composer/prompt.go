package composer

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var presets = [...]struct{ id, label string }{
	{"minimal", "composerHudOptimizePresetMinimal"},
	{"engineering", "composerHudOptimizePresetEngineering"},
	{"bugfix", "composerHudOptimizePresetBugfix"},
	{"review", "composerHudOptimizePresetReview"},
	{"ui", "composerHudOptimizePresetUi"},
	{"writing", "composerHudOptimizePresetWriting"},
}

func promptText(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
	if text == model.DefaultPromptOptimizeInstructionZh || text == model.DefaultPromptOptimizeInstructionEn {
		return ""
	}
	return text
}

// 识别中、英文两种完整预设行，保留用户自行改写的段落。
func togglePreset(text, id string, zh bool) (string, bool) {
	current := promptText(text)
	instruction := model.MergePromptOptimizeInstructions("", []string{id}, zh)
	other := model.MergePromptOptimizeInstructions("", []string{id}, !zh)
	var kept []string
	active := false
	for line := range strings.SplitSeq(current, "\n") {
		if t := strings.TrimSpace(line); t == instruction || t == other {
			active = true
		} else {
			kept = append(kept, line)
		}
	}
	if !active {
		kept = append(kept, instruction)
	}
	next := strings.TrimSpace(strings.Join(kept, "\n"))
	if next == "" {
		next = model.DefaultPromptOptimizeInstruction(zh)
	}
	return next, active
}

func (c *controller) promptDialog(panel ui.Element, cfg model.ComposerHUDConfig) {
	panel.Style(s.Width(720), kit.DialogMaxHeight(.9))
	c.dialogTitle(panel, c.T("composerHudOptimizeSettingsDialogTitle"), c.T("composerHudOptimizeSettingsDialogSubtitle"))
	zh := model.IsChineseLanguage(c.Lang)
	defaultPrompt := model.DefaultPromptOptimizeInstruction(zh)
	initial := cfg.OptimizeCustomPrompt
	if initial == "" {
		initial = defaultPrompt
	}
	locked := c.Private || sensitive.MatchString(initial)
	text := ui.NewSignal(initial)
	shortcut := ui.NewSignal(cfg.OptimizeShortcut)
	workspace := ui.NewSignal(cfg.IncludeOptimizeWorkspace())
	rules := ui.NewSignal(cfg.IncludeOptimizeRules())
	history := ui.NewSignal(cfg.IncludeOptimizeHistory())
	reset := func() {
		if !locked {
			text.Set(defaultPrompt)
		}
		shortcut.Set("")
		workspace.Set(true)
		rules.Set(false)
		history.Set(true)
	}
	scroll(func() {
		if locked {
			kit.Muted(c.T("composerHudOptimizeCustomPromptLabel") + " · " + c.T("commonHideSecret"))
		} else {
			ui.Column().Style(s.Gap(6)).Children(func() { c.promptEditor(text, defaultPrompt, zh) })
		}
		rule()
		c.shortcutRow(shortcut)
		rule()
		ui.Text(c.T("composerHudOptimizeContextSectionTitle")).Style(labelStyle, s.FontSize(12.5))
		context := ui.Box().Style(s.Width(s.Fill), s.Gap(8))
		size := context.Size()
		context.Style(s.Columns(func() s.TrackList {
			if size.Get().Width < 550 {
				return s.Repeat(1, s.Fr(1))
			}
			return s.Repeat(3, s.Fr(1))
		})).Children(func() {
			for _, item := range []struct {
				label, desc string
				value       *ui.Signal[bool]
			}{
				{"composerHudOptimizeContextWorkspaceLabel", "composerHudOptimizeContextWorkspaceDesc", workspace},
				{"composerHudOptimizeContextRulesLabel", "composerHudOptimizeContextRulesDesc", rules},
				{"composerHudOptimizeContextHistoryLabel", "composerHudOptimizeContextHistoryDesc", history},
			} {
				kit.CheckCard(item.value, c.T(item.label)).Disabled(c.saving).Style(
					s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						kit.CheckMark(item.value.Get)
						ui.Text(c.T(item.label)).Style(labelStyle, s.MinWidth(0))
					})
					ui.Text(c.T(item.desc)).Style(hintStyle, s.LineHeight(1.45))
				})
			}
		})
		ui.Text(c.T("composerHudOptimizeContextFallbackHint")).Style(hintStyle, s.FontSize(11))
	})
	dirty := func() bool {
		return !locked && promptText(text.Get()) != cfg.OptimizeCustomPrompt || shortcut.Get() != cfg.OptimizeShortcut ||
			workspace.Get() != cfg.IncludeOptimizeWorkspace() || rules.Get() != cfg.IncludeOptimizeRules() || history.Get() != cfg.IncludeOptimizeHistory()
	}
	invalid := func() bool {
		return !locked && (utf8.RuneCountInString(text.Get()) > model.PromptOptimizeCustomPromptMaxRunes || sensitive.MatchString(text.Get()))
	}
	c.editorActions(c.T("composerHudOptimizeResetBtn"), reset, dirty, invalid, nil, func() {
		prompt, key := promptText(text.Peek()), shortcut.Peek()
		w, r, h := workspace.Peek(), rules.Peek(), history.Peek()
		c.save(func(v *model.ComposerHUDConfig) {
			if !locked && prompt != cfg.OptimizeCustomPrompt {
				v.OptimizeCustomPrompt = prompt
			}
			if key != cfg.OptimizeShortcut {
				v.OptimizeShortcut = key
			}
			if w != cfg.IncludeOptimizeWorkspace() {
				v.OptimizeDisableWorkspace = !w
			}
			if r != cfg.IncludeOptimizeRules() {
				v.OptimizeIncludeRules = r
			}
			if h != cfg.IncludeOptimizeHistory() {
				v.OptimizeDisableHistory = !h
			}
		}, c.dismiss)
	})
}

func (c *controller) promptEditor(text *ui.Signal[string], defaultPrompt string, zh bool) {
	const limit = model.PromptOptimizeCustomPromptMaxRunes
	custom := func() bool { return promptText(text.Get()) != "" }
	kit.Toolbar(func() {
		ui.Text(c.T("composerHudOptimizeCustomPromptLabel")).Style(labelStyle, s.FontSize(12.5))
		ui.Text(func() string {
			if custom() {
				return c.T("composerHudOptimizePromptStatusCustom")
			}
			return c.T("composerHudOptimizePromptStatusDefault")
		}).Style(pillStyle, feedback, s.Dynamic(func() s.Attr {
			if custom() {
				return activeStyle()
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
		kit.Spacer()
		ui.Show(func() bool { return text.Get() != defaultPrompt }, func() {
			label := c.T("composerHudOptimizeRestoreDefaultPromptBtn")
			ui.ButtonBase().Label(label).Style(textButton, s.Height(22), s.Padding(0, 6)).Disabled(c.saving).OnClick(func() { c.Confirm(label, "", func() { text.Set(defaultPrompt) }) }).Children(func() { kit.Icon("rotate-ccw", 11); ui.Text(label) })
		})
		ui.Text(func() string { return fmt.Sprintf("%d / %d", utf8.RuneCountInString(text.Get()), limit) }).Style(hintStyle, s.FontSize(11), s.When(func() bool { return utf8.RuneCountInString(text.Get()) > limit }, s.TextColor(s.Palette.Danger)))
	})
	ui.TextArea(text).Label(c.T("composerHudOptimizeCustomPromptLabel")).Placeholder(c.T("composerHudOptimizeCustomPromptPlaceholder")).
		Style(outline, s.Width(s.Fill), s.Height(102), s.Radius(12), s.Background(low), s.Padding(10, 12), s.FontSize(12.5), s.LineHeight(1.625), s.Focused(s.BorderColor(s.Palette.Accent))).Disabled(c.saving).Scrollbars(false)
	ui.Show(func() bool { return sensitive.MatchString(text.Get()) }, func() { kit.Muted(c.T("commonHideSecret")) })
	ui.Text(c.T("composerHudOptimizePresetsLabel")).Style(s.FontSize(11), s.TextColor(secondary), s.FontWeight(s.Medium))
	ui.Box().Style(s.Width(s.Fill), s.Gap(6), s.Columns(s.RepeatAutoFit(s.Fr(1).Min(166)))).Children(func() {
		for _, preset := range presets {
			instruction := model.MergePromptOptimizeInstructions("", []string{preset.id}, zh)
			type presetState struct {
				next   string
				active bool
			}
			state := ui.NewMemo(func() presetState {
				next, active := togglePreset(text.Get(), preset.id, zh)
				return presetState{next, active}
			})
			active := func() bool { return state.Get().active }
			ui.ButtonBase().Label(c.T(preset.label)).Checked(active).Tooltip(instruction).Style(outlined, s.Height(28), s.FontSize(11.5), s.FontWeight(s.Medium), s.Dynamic(func() s.Attr {
				if active() {
					return activeStyle()
				}
				return s.Of(s.Background(surface()), s.TextColor(secondary))
			})).Disabled(func() bool {
				v := state.Get()
				return c.saving() || !v.active && utf8.RuneCountInString(v.next) > limit
			}).OnClick(func() { text.Set(state.Peek().next) }).Children(func() {
				ui.DynamicOn(active, func(selected bool) {
					if selected {
						kit.Icon("check", 12)
					} else {
						kit.Icon("plus", 12).Style(s.Opacity(.65))
					}
				})
				ui.Text(c.T(preset.label)).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			})
		}
	})
	ui.Text(c.T("composerHudOptimizeCustomPromptHint")).Style(hintStyle, s.FontSize(11))
}

var punctuation = map[ui.Key]string{
	ui.KeyMinus: "Minus", ui.KeyEqual: "Equal", ui.KeyBracketLeft: "BracketLeft", ui.KeyBracketRight: "BracketRight",
	ui.KeyBackslash: "Backslash", ui.KeySemicolon: "Semicolon", ui.KeyQuote: "Quote", ui.KeyComma: "Comma",
	ui.KeyPeriod: "Period", ui.KeySlash: "Slash", ui.KeyBackquote: "Backquote",
}

func keyCode(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return "Key" + string('A'+rune(key-ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return "Digit" + string('0'+rune(key-ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return fmt.Sprintf("F%d", 1+key-ui.KeyF1)
	default:
		return punctuation[key]
	}
}

func parseShortcut(raw string) ui.KeyShortcut {
	var k ui.KeyShortcut
	for token := range strings.SplitSeq(model.EffectivePromptOptimizeShortcut(raw), "+") {
		switch token {
		case "Mod":
			k.Mods |= ui.Cmd
		case "Ctrl":
			k.Mods |= ui.Ctrl
		case "Alt":
			k.Mods |= ui.Alt
		case "Shift":
			k.Mods |= ui.Shift
		case "Meta":
			k.Mods |= ui.Super
		default:
			for key := ui.KeyF1; key <= ui.KeyZ; key++ {
				if keyCode(key) == token {
					k.Key = key
					break
				}
			}
		}
	}
	return k
}

func shortcutCode(k ui.KeyShortcut) string {
	if k.IsZero() {
		return model.DisabledPromptOptimizeShortcut
	}
	code := keyCode(k.Key)
	if code == "" {
		return ""
	}
	var parts []string
	if k.Mods&ui.Cmd != 0 {
		parts = append(parts, "Mod")
	}
	if ui.Cmd != ui.Ctrl && k.Mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if k.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if k.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if ui.Cmd != ui.Super && k.Mods&ui.Super != 0 {
		parts = append(parts, "Meta")
	}
	return strings.Join(append(parts, code), "+")
}

func shortcutConflict(key string) bool {
	switch key {
	case "Mod+KeyP", "Mod+Shift+KeyP", "Mod+KeyS", "Mod+KeyF", "Mod+KeyK", "Mod+KeyL", "Mod+Shift+KeyL",
		"Alt+KeyF", "Alt+KeyE", "Alt+KeyV", "Alt+KeyG", "Alt+KeyR", "Alt+KeyT", "Alt+KeyH", "Alt+Backslash", "Ctrl+Period", "Ctrl+Semicolon":
		return true
	}
	return false
}

func (c *controller) shortcutRow(key *ui.Signal[string]) {
	recorded := ui.NewSignal(parseShortcut(key.Peek()))
	ui.Watch(key.Get, func(raw, _ string) { recorded.Set(parseShortcut(raw)) })
	ui.Row().Style(kit.ToolbarStyle, outline, s.Radius(12), s.Padding(10, 14), s.Background(low), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Basis(120), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				kit.Icon("keyboard", 13)
				ui.Text(c.T("composerHudOptimizeShortcutLabel")).Style(labelStyle, s.FontSize(12.5))
			})
			ui.Text(c.T("composerHudOptimizeShortcutDesc")).Style(hintStyle, s.FontSize(11), s.LineHeight(1.375))
		})
		ui.ShortcutRecorder(recorded).Label(c.T("composerHudOptimizeShortcutLabel")).Placeholder(c.T("composerHudOptimizeShortcutDisabled")).
			Validate(func(k ui.KeyShortcut) error {
				value := shortcutCode(k)
				if value == "" {
					return errors.New(c.T("composerHudOptimizeShortcutErrUnsupported"))
				}
				if value != model.DefaultPromptOptimizeShortcut && model.NormalizePromptOptimizeShortcut(value) == "" {
					return errors.New(c.T("composerHudOptimizeShortcutErrReserved"))
				}
				return nil
			}).Style(outline, s.Width(116), s.Height(28), s.FontSize(11), s.Background(low), feedback).Disabled(c.saving).OnChange(func() {
			key.Set(model.NormalizePromptOptimizeShortcut(shortcutCode(recorded.Peek())))
		})
		ui.Show(func() bool { return key.Get() != model.DisabledPromptOptimizeShortcut }, func() {
			ui.Button(c.T("composerHudOptimizeShortcutDisableBtn")).Style(textButton, s.Background(s.Transparent), s.TextColor(secondary)).Disabled(c.saving).OnClick(func() { key.Set(model.DisabledPromptOptimizeShortcut) })
		})
		ui.Show(func() bool { return key.Get() != "" }, func() {
			ui.Button(c.T("composerHudOptimizeShortcutResetBtn")).Style(textButton, s.Background(s.Transparent)).Disabled(c.saving).OnClick(func() { key.Set("") })
		})
	})
	ui.Show(func() bool { return shortcutConflict(key.Get()) }, func() {
		ui.Text(c.T("composerHudOptimizeShortcutWarnConflict")).Style(s.TextColor(warning))
	})
}
