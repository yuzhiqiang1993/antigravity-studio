package models

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *screen) levelName(level string) string {
	if strings.EqualFold(level, "thinking") {
		return v.T("modelsReasoning")
	}
	if strings.EqualFold(level, "default") {
		return v.T("policyPresetDefault")
	}
	key, ok := model.ParseReasoningLevelKey(strings.ReplaceAll(strings.ToLower(level), "-", "_"))
	if !ok {
		return level
	}
	return v.T(map[string]string{
		"low": "modelReasoningLow", "medium": "modelReasoningMedium", "high": "modelReasoningHigh",
		"x_high": "modelReasoningExtraHigh", "max": "modelReasoningMax", "adaptive": "modelReasoningAdaptive",
		"auto": "modelReasoningAuto", "off": "modelReasoningOff",
	}[key])
}

func (v *screen) levelList(c *card) string {
	var names []string
	for _, level := range c.levels {
		names = append(names, v.levelName(level))
	}
	return strings.Join(names, " / ")
}

type formValues struct {
	text                           [8]string
	vision, tools, fast, reasoning bool
	levels                         [len(reasoningLevels)]bool
}

type modelForm struct {
	reasoningChanged bool
	*screen
	original                         model.ProviderModelBinding
	protocol                         string
	create                           bool
	id, name, vendor, input, output  *ui.Signal[string]
	vision, tools, fast, reasoning   *ui.Signal[bool]
	levels                           map[string]*ui.Signal[bool]
	custom, budget, minimum, problem *ui.Signal[string]
	apply                            func(model.ProviderModelBinding)
}

func (v *screen) form(b model.ProviderModelBinding, protocol string) *modelForm {
	cap, limits := b.Capabilities, b.TokenLimits
	number := func(value *int) string {
		if value == nil {
			return ""
		}
		return strconv.Itoa(*value)
	}
	limit := func(n int64) *ui.Signal[string] {
		if n <= 0 {
			return ui.NewSignal("")
		}
		return ui.NewSignal(groupedTokens(n))
	}
	r := cap.Reasoning
	mappings, _ := model.ParseReasoningMappings(r.Levels)
	custom := mappings["auto"]
	text, _ := custom.MappingValueAsString()
	if custom.Kind == "adaptive" {
		text = "adaptive"
	} else if n, ok := custom.MappingValueAsInt(); ok && text == "" {
		text = strconv.Itoa(n)
	}
	f := &modelForm{screen: v, original: b, protocol: protocol,
		id: ui.NewSignal(b.ProviderModelID), name: ui.NewSignal(b.DisplayName), vendor: ui.NewSignal(b.ProviderVendor), problem: ui.NewSignal(""),
		input: limit(firstLimit(limits.ContextWindow, limits.InputTokenLimit)), output: limit(firstLimit(limits.OutputTokenLimit)),
		vision: ui.NewSignal(slices.Contains(cap.InputModalities, "image")), tools: ui.NewSignal(cap.Tools), fast: ui.NewSignal(b.ShowFast), reasoning: ui.NewSignal(hasReasoning(r)),
		levels: make(map[string]*ui.Signal[bool]), custom: ui.NewSignal(text), budget: ui.NewSignal(number(r.ThinkingBudget)), minimum: ui.NewSignal(number(r.MinThinkingBudget))}
	for _, level := range reasoningLevels {
		_, on := mappings[level]
		unsupported := level == "adaptive" && protocol != model.ProtocolAnthropicMessages ||
			protocol == model.ProtocolGeminiGenerateContent && (level == "max" || level == "x_high")
		if level == "auto" || !on && unsupported {
			continue
		}
		f.levels[level] = ui.NewSignal(on)
	}
	return f
}

// 比较输入原值，允许用户改回初值后直接关闭，也不把预填字段算成编辑。
func (f *modelForm) values() formValues {
	v := formValues{text: [8]string{f.id.Peek(), f.name.Peek(), f.vendor.Peek(), f.input.Peek(), f.output.Peek(), f.custom.Peek(), f.budget.Peek(), f.minimum.Peek()},
		vision: f.vision.Peek(), tools: f.tools.Peek(), fast: f.fast.Peek(), reasoning: f.reasoning.Peek()}
	for i, level := range reasoningLevels {
		if on := f.levels[level]; on != nil {
			v.levels[i] = on.Peek()
		}
	}
	return v
}

func (f *modelForm) close() {
	if f.modelForm.Peek() == f && !f.saving() {
		f.modelForm.Set(nil)
	}
}

func (v *screen) editSaved(p model.Provider, b model.ProviderModelBinding) {
	f := v.form(b, p.Protocol)
	f.apply = func(updated model.ProviderModelBinding) {
		v.saveBinding(p, f.original, updated, func() {
			f.close()
			v.Toast(v.T("providerSaved", "name", v.providerName(p), "count", "1"))
		})
	}
	f.modelForm.Set(f)
}

func (e *providerEditor) editChoice(r *choice) {
	f := e.form(*r.binding.Peek(), e.protocol.Peek())
	f.apply = func(b model.ProviderModelBinding) {
		r.binding.Set(&b)
		r.checked.Set(true)
		e.mark()
		f.close()
	}
	f.modelForm.Set(f)
}

func (e *providerEditor) addManual() {
	f := e.form(manualBinding(e.id, ""), e.protocol.Peek())
	f.create = true
	f.vendor.Set(protocolVendor(e.protocol.Peek()))
	f.id.Set(strings.TrimSpace(e.find.Peek()))
	f.apply = func(b model.ProviderModelBinding) {
		if slices.ContainsFunc(e.rows.Peek(), func(row *choice) bool { return row.binding.Peek().ProviderModelID == b.ProviderModelID }) {
			f.problem.Set(e.T("providerModelAlreadyExists"))
			return
		}
		e.rows.Set(append([]*choice{newChoice(b, true)}, e.rows.Peek()...))
		e.filter.Set(0)
		e.find.Set("")
		e.mark()
		f.close()
	}
	f.modelForm.Set(f)
}

func tokenOptions(input bool) []int64 {
	if input {
		return []int64{131072, 200000, 262144, 380928, 524288, 1048576, 2097152}
	}
	return []int64{2048, 4096, 8192, 16384, 32768, 65536, 131072}
}

func tokenField(p *kit.Page, label string, value *ui.Signal[string], input bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(formLabel)
		ui.Row().Style(line, editorInput, s.BorderWidth(1), s.Padding(3, 5, 3, 0), s.Gap(4)).Children(func() {
			ui.TextInput(value).Label(label).Placeholder(p.T("providerCustomTokenPlaceholder")).Style(fill, s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(13))
			ui.ButtonBase().Style(button, s.Height(28), s.Gap(5), s.Padding(0, 9), s.FontSize(13), s.Radius(6),
				s.Background(s.Palette.Accent.Alpha(.08)), s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.15)))).Children(func() {
				ui.Text(func() string { return tokenLabel(parseTokens(value.Get(), 1024)) })
				kit.Icon("chevron-down", 12)
			}).Menu(func(m *ui.Menu) {
				for _, n := range tokenOptions(input) {
					m.Item(tokenLabel(n)).Checked(n == parseTokens(value.Peek(), 1024)).OnClick(func() { value.Set(groupedTokens(n)) })
				}
				m.Separator()
				m.Item(p.T("providerClearTokenOption")).OnClick(func() { value.Set("") })
			}).Label(label).Tooltip(p.T("providerCustomTokenHint"))
		})
	})
}

func (f *modelForm) render(panel ui.Element, requestClose func()) {
	title, save := f.T("modelsEditModel"), f.T("commonApply")
	draft := f.editor.Peek() != nil
	if f.create {
		title, save = f.T("providerManualAddModelTitle"), f.T("providerAddAndSelect")
	} else if !draft {
		save = f.T("commonSave")
	}
	kit.StyleDialogPanel(panel, title, 776, .92)
	f.header(title, requestClose)
	ui.Divider()
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Columns(s.Repeat(2, s.Fr(1))), s.When(func() bool { return ui.Current().Size().Get().Width < 700 }, s.Columns(s.Repeat(1, s.Fr(1))))).Children(func() {
			f.parameters()
			f.capabilities()
		})
	})
	f.footer(save, draft)
}

func (f *modelForm) header(title string, requestClose func()) {
	icon, _, tint := (&card{name: f.original.EffectiveDisplayName(), vendor: f.original.ProviderVendor, brandID: f.original.ProviderModelID}).brand()
	if f.create {
		icon, tint = func() { kit.Icon("plus", 19) }, s.Palette.Accent
	}
	kit.DialogHeader(kit.DialogSpec{Title: title, IconColor: tint, IconView: icon, CloseLabel: f.T("commonClose"), OnClose: requestClose, CloseDisabled: f.saving, SubtitleView: func() {
		if f.create {
			ui.Text(protocolName(f.protocol)).Style(dim, s.SingleLine(true)).TooltipTruncated()
			return
		}
		id := f.id.Peek()
		copied, copyID := f.copyFeedback(id, f.T("commonCopied"), 1500*time.Millisecond)
		label := f.T("commonCopy") + " " + f.T("providerModelIdLabel")
		ui.ButtonBase().Style(line, dim, s.AlignSelf(s.Start), s.Gap(6), s.MaxWidth(s.Fill), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Accent))).
			Label(label).Tooltip(label + "\n" + id).OnClick(copyID).Children(func() {
			ui.Text(id).Style(s.Font("monospace"), s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).TruncateMiddle()
			ui.Show(copied, func() { kit.Icon("check", 14).Style(s.TextColor(s.Palette.Success)) }, func() { kit.Icon("copy", 14) })
		})
	}})
}

var formLabel = s.Of(s.FontSize(13), s.FontWeight(s.Medium))
var formHeading = s.Of(s.FontSize(14), s.FontWeight(s.Semibold))

func (f *modelForm) parameters() {
	ui.Column().Style(s.MinWidth(0), s.Padding(22, 24), s.Gap(15)).Children(func() {
		ui.Text(f.T("modelFormBasics")).Style(formHeading)
		field := func(label, hint string, value *ui.Signal[string]) {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(label).Style(formLabel)
				ui.TextInput(value).Placeholder(hint).OnSubmit(f.submit).Label(label).Style(editorInput, s.FontSize(13))
			})
		}
		if f.create {
			field(f.T("providerModelIdLabel"), f.T("providerModelIdPlaceholder"), f.id)
		}
		field(f.T("modelFormName"), cmp.Or(f.id.Peek(), f.T("providerModelNamePlaceholder")), f.name)
		field(f.T("modelFormVendor"), f.T("providerModelVendorPlaceholder"), f.vendor)
		tokenField(f.Page, f.T("modelSpecsContextWindow"), f.input, true)
		tokenField(f.Page, f.T("modelSpecsMaxOutput"), f.output, false)
	})
}

func (f *modelForm) capabilities() {
	ui.Column().Style(s.MinWidth(0), s.Padding(22, 24), s.Gap(12), s.Background(func() s.Color {
		c := kit.Colors()
		return c.High.Mix(c.Primary, .035)
	})).Children(func() {
		ui.Text(f.T("modelFormCapabilities")).Style(formHeading)
		feature := func(key, icon string, state *ui.Signal[bool]) ui.Element {
			label := f.T(key)
			return kit.CheckCard(state, label).Style(line, s.Width(s.Fill), s.MinHeight(38), s.Padding(8, 10)).Children(func() {
				kit.Icon(icon, 16).Style(s.TextColor(s.Palette.TextMuted), s.When(state, s.TextColor(s.Palette.Accent)))
				ui.Text(label).Style(formLabel, fill)
				kit.CheckMark(state.Get)
			})
		}
		ui.Column().Style(s.Gap(6)).Children(func() {
			feature("modelsVision", "image", f.vision).Disabled(len(f.original.Capabilities.InputModalities) == 1 && f.vision.Peek())
			feature("modelsTools", "wrench", f.tools).Tooltip(f.T("modelToolsFunctionDesc"))
			ui.Show(func() bool {
				b := f.original
				b.ProviderModelID = f.id.Get()
				return b.CanOfferFast(f.protocol)
			}, func() { feature("modelsShowFast", "zap", f.fast).Tooltip(f.T("modelsFastHint")) })
		})
		ui.Divider()
		feature("modelsReasoningConfig", "brain", f.reasoning).Tooltip(f.T("reasoningEnableSubtitle")).OnChange(f.markReasoning)
		ui.Show(f.reasoning, f.reasoningFields)
	})
}

func (f *modelForm) footer(save string, draft bool) {
	ui.Column().Style(s.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return f.problem.Get() != "" }, func() {
			ui.Text(f.problem).Role(ui.RoleAlert).Style(s.Padding(8, 24), s.TextColor(s.Palette.Danger), s.MaxLines(3)).TooltipTruncated()
		})
		kit.DialogFooter(false, func() {
			info := protocolName(f.protocol)
			if draft {
				info = f.T("modelFormDraftHint")
			}
			ui.Text(info).Style(fill, dim, s.MaxLines(2)).TooltipTruncated()
			kit.DialogOutlineButton(f.T("commonCancel"), "", f.close).Disabled(f.saving)
			kit.DialogPrimaryButton(save, "check", f.submit).Disabled(func() bool { return f.saving() || strings.TrimSpace(f.id.Get()) == "" })
		})
	})
}

func (f *modelForm) markReasoning() { f.reasoningChanged = true; f.problem.Set("") }

func (f *modelForm) reasoningFields() {
	ui.Column().Style(s.Gap(9)).Children(func() {
		ui.Text(f.T("modelFormLevels")).Style(formLabel)
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			for _, level := range reasoningLevels {
				state := f.levels[level]
				if state == nil {
					continue
				}
				label := f.levelName(level)
				width := ui.Current().ShapeText(label, formLabel, 0).Width + 32
				ui.CheckboxBase(state).Label(label).OnChange(f.markReasoning).Style(center, s.MinWidth(width), s.Grow(1), s.Gap(4), s.MinHeight(32),
					s.Padding(0, 6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Cursor(s.CursorPointer),
					s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.6))),
					s.Checked(s.Background(s.Palette.Accent.Alpha(.11)), s.BorderColor(s.Palette.Accent.Alpha(.55))), feedback).Children(func() {
					ui.Show(state, func() { kit.Icon("check", 13).Style(s.TextColor(kit.TitleColor)) })
					ui.Text(label).Style(formLabel, s.SingleLine(true), s.TextColor(func() s.Color {
						if state.Get() {
							return kit.TitleColor()
						}
						return s.Palette.TextMuted
					}))
				})
			}
		})
	})
	advanced := ui.NewSignal(f.custom.Peek() != "" || f.budget.Peek() != "" || f.minimum.Peek() != "")
	ui.ButtonBase().Label(f.T("modelFormAdvanced")).Expanded(advanced).Style(line, s.AlignSelf(s.Start), s.Height(32), s.Gap(5),
		s.Cursor(s.CursorPointer), s.TextColor(kit.TitleColor), s.Hover(s.TextColor(s.Palette.Accent))).
		OnClick(func() { advanced.Set(!advanced.Peek()) }).Children(func() {
		kit.Icon("chevron-right", 14).Style(s.When(advanced, s.Rotate(90)), ease200)
		ui.Text(f.T("modelFormAdvanced")).Style(formLabel)
	})
	ui.Show(advanced, f.advancedReasoning)
}

func (f *modelForm) advancedReasoning() {
	ui.Text(f.T("reasoningCustomValue")).Style(formLabel)
	ui.TextInput(f.custom).OnChange(f.markReasoning).Placeholder(f.T("reasoningOptional")).Label(f.T("reasoningCustomValue")).Style(editorInput).Tooltip(f.T("reasoningCustomValueDesc"))
	if f.protocol == model.ProtocolGeminiGenerateContent {
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
			ui.Text(f.T("reasoningDefaultBudget"))
			ui.Text(f.T("reasoningMinBudgetTitle"))
			ui.TextInput(f.budget).OnChange(f.markReasoning).Placeholder(f.T("reasoningDynamicBudgetPlaceholder")).Label(f.T("reasoningBudget")).Style(s.Width(s.Fill))
			ui.TextInput(f.minimum).OnChange(f.markReasoning).Placeholder(f.T("reasoningOptional")).Label(f.T("reasoningMinBudget")).Style(s.Width(s.Fill))
		})
	}
}

func (f *modelForm) applyReasoning(b *model.ProviderModelBinding) string {
	if !f.reasoningChanged {
		return ""
	}
	old := b.Capabilities.Reasoning
	if !f.reasoning.Peek() {
		if hasReasoning(old) {
			b.Capabilities.Reasoning = model.ReasoningCapability{Supported: new(false), Type: old.Type}
		}
		return ""
	}
	r := model.ReasoningCapability{Supported: new(true), Type: old.Type}
	if f.protocol == model.ProtocolGeminiGenerateContent {
		if text := strings.TrimSpace(f.budget.Peek()); text != "" {
			n, err := strconv.Atoi(text)
			if err != nil || n < -1 {
				return f.T("reasoningGeminiBudgetValidation")
			}
			r.ThinkingBudget = &n
		}
		if text := strings.TrimSpace(f.minimum.Peek()); text != "" {
			n, err := strconv.Atoi(text)
			if err != nil || n <= 0 {
				return f.T("reasoningMinBudgetMustPositive")
			}
			if r.ThinkingBudget != nil && *r.ThinkingBudget > 0 && n > *r.ThinkingBudget {
				return f.T("reasoningMinBudgetExceedsBudget")
			}
			r.MinThinkingBudget = &n
		}
	}
	mappings, err := model.ParseReasoningMappings(old.Levels)
	if err != nil {
		return f.T("reasoningCustomValueInvalid")
	}
	next := make(map[string]model.ReasoningMapping)

	for _, level := range reasoningLevels {
		if state := f.levels[level]; state == nil || !state.Peek() {
			continue
		}
		value := model.ResolveReasoningMapping(f.protocol, level, mappings, b.TokenLimits.OutputTokenLimit)
		if value == nil {
			return f.T("reasoningLevelInvalid", "level", f.levelName(level))
		}
		next[level] = *value
	}
	if text := strings.TrimSpace(f.custom.Peek()); text != "" {
		value, ok := model.ParseCustomReasoningMapping(f.protocol, text, b.TokenLimits.OutputTokenLimit)
		if !ok {
			return f.T("reasoningCustomValueInvalid")
		}
		next["auto"] = value
	}
	if len(next) == 0 && r.ThinkingBudget == nil && r.MinThinkingBudget == nil {
		return f.T("reasoningSelectAtLeastOne")
	}
	if off, ok := mappings["off"]; ok {
		next["off"] = off
	}
	if r.SetLevelMappings(next) != nil {
		return f.T("reasoningCustomValueInvalid")
	}
	b.Capabilities.Reasoning = r
	return ""
}

func (f *modelForm) submit() {
	if f.saving() {
		return
	}
	b := f.original
	if f.create {
		b.ProviderModelID = strings.TrimSpace(f.id.Peek())
	}
	if strings.TrimSpace(b.ProviderModelID) == "" {
		f.problem.Set(f.T("providerModelIdRequired"))
		return
	}
	b.DisplayName = cmp.Or(strings.TrimSpace(f.name.Peek()), b.ProviderModelID)
	b.ProviderVendor = strings.TrimSpace(f.vendor.Peek())
	in, out := parseTokens(f.input.Peek(), 1024), parseTokens(f.output.Peek(), 1024)
	if in == 0 || out == 0 {
		f.problem.Set(f.T("providerTokenLimitRequiredPrompt"))
		return
	}
	if in > math.MaxUint32 || out > math.MaxUint32 {
		f.problem.Set(f.T("policyTokenValueTooLarge"))
		return
	}
	if in != firstLimit(b.TokenLimits.ContextWindow, b.TokenLimits.InputTokenLimit) {
		setLimit(&b, true, in)
	}
	if out != firstLimit(b.TokenLimits.OutputTokenLimit) {
		setLimit(&b, false, out)
	}
	cap := &b.Capabilities
	cap.Tools = f.tools.Peek()
	setVision(cap, f.vision.Peek())
	b.ShowFast = f.fast.Peek() && b.CanOfferFast(f.protocol)
	if msg := f.applyReasoning(&b); msg != "" {
		f.problem.Set(msg)
		return
	}
	if key := alignProtocol(&b, f.protocol); key != "" {
		f.problem.Set(f.T(key))
		return
	}
	f.problem.Set("")
	f.apply(b)
}

func setVision(cap *model.ModelCapabilities, on bool) {
	if len(cap.InputModalities) == 0 {
		cap.InputModalities = []string{"text"}
	}
	if on != slices.Contains(cap.InputModalities, "image") {
		if on {
			cap.InputModalities = append(slices.Clone(cap.InputModalities), "image")
		} else {
			cap.InputModalities = slices.DeleteFunc(slices.Clone(cap.InputModalities), func(m string) bool { return m == "image" })
		}
	}
	alignMIME(cap)
}
