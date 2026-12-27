package models

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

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
		return ui.NewSignal(decimal(n))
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

func (v *screen) editSaved(p model.Provider, b model.ProviderModelBinding) {
	f := v.form(b, p.Protocol)
	f.apply = func(updated model.ProviderModelBinding) {
		v.saveBinding(p, f.original, updated, func() {
			if v.modelForm.Peek() == f {
				v.modelForm.Set(nil)
			}
			v.Toast(v.T("providerSaved", "name", v.providerName(p), "count", "1"))
		})
	}
	v.modelForm.Set(f)
}

func (e *providerEditor) editChoice(r *choice) {
	f := e.form(*r.binding.Peek(), e.protocol.Peek())
	f.apply = func(b model.ProviderModelBinding) {
		r.binding.Set(&b)
		r.checked.Set(true)
		e.mark()
		e.modelForm.Set(nil)
	}
	e.modelForm.Set(f)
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
		e.modelForm.Set(nil)
	}
	e.modelForm.Set(f)
}

func tokenOptions(input bool) []int64 {
	if input {
		return []int64{131072, 200000, 262144, 380928, 524288, 1048576, 2097152}
	}
	return []int64{2048, 4096, 8192, 16384, 32768, 65536, 131072}
}

func tokenField(p *kit.Page, label string, value *ui.Signal[string], input bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(fieldTitle)
		ui.Row().Style(line).Children(func() {
			ui.TextInput(value).Label(label).Placeholder(p.T("providerCustomTokenPlaceholder")).Style(fill)
			ui.ButtonBase().Style(button, outline, s.Height(30), s.Gap(4), s.Padding(0, 8)).Children(func() {
				ui.Text(func() string { return tokenLabel(parseTokens(value.Get(), 1024)) })
				kit.Icon("chevron-down", 12)
			}).Menu(func(m *ui.Menu) {
				for _, n := range tokenOptions(input) {
					m.Item(tokenLabel(n)).Checked(n == parseTokens(value.Peek(), 1024)).OnClick(func() { value.Set(decimal(n)) })
				}
				m.Separator()
				m.Item(p.T("providerClearTokenOption")).OnClick(func() { value.Set("") })
			}).Label(label).Tooltip(p.T("providerCustomTokenHint"))
		})
	})
}

func (f *modelForm) render(panel ui.Element) {
	title, save := f.T("modelsEditModel"), f.T("commonApply")
	if f.create {
		title = f.T("providerManualAddModelTitle")
		save = f.T("providerAddAndSelect")
	} else if f.editor.Peek() == nil {
		save = f.T("commonSave")
	}
	width := float32(650)
	if f.create {
		width = 420
	}
	win := ui.Current().Size()
	dialogPanel(panel, title).Style(s.Dynamic(func() s.Attr {
		height := float32(392)
		if f.create || win.Get().Width < 640 {
			height = 486
		}
		if f.reasoning.Get() {
			height += 232
		}
		return s.Of(s.Width(width), s.Height(min(height, win.Get().Height*.92)))
	}))
	ui.Row().Style(line).Children(func() {
		ui.Text(title).Style(fill, s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
		kit.IconButton("x", f.T("commonClose"), func() { f.modelForm.Set(nil) }).Style(ghost).Disabled(f.saving)
	})
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0), s.Gap(14), s.Padding(0, 4, 0, 0)).Children(func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			label := f.T("providerModelIdLabel")
			ui.Row().Style(line, s.Gap(4)).Children(func() { ui.Text(label).Style(fieldTitle); ui.Text("*").Style(s.TextColor(s.Palette.Danger)) })
			ui.TextInput(f.id).Password(func() bool { return f.Private && strings.Contains(f.id.Get(), "@") }).ReadOnly(!f.create).Placeholder(f.T("providerModelIdPlaceholder")).OnSubmit(f.submit).Label(label).Style(editorInput)
		})
		fields := func() {
			for i, value := range []*ui.Signal[string]{f.name, f.vendor} {
				label := f.T([]string{"providerModelNamePlaceholder", "providerModelVendorPlaceholder"}[i])
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text(label).Style(fieldTitle, s.SingleLine(true)).TooltipTruncated()
					ui.TextInput(value).Password(func() bool { return f.Private && strings.Contains(value.Get(), "@") }).Placeholder(label).OnSubmit(f.submit).Label(label).Style(editorInput)
				})
			}
		}
		if f.create {
			fields()
		} else {
			pair(fields)
		}
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(12)).Children(func() {
			tokenField(f.Page, f.T("modelSpecsContextWindow"), f.input, true)
			tokenField(f.Page, f.T("modelSpecsMaxOutput"), f.output, false)
		})
		kit.Toolbar(func() {
			feature := func(key string, checked *ui.Signal[bool]) ui.Element {
				label := f.T(key)
				active := featureTone(key)
				return ui.CheckboxBase(checked).Style(chip,
					s.Dynamic(func() s.Attr { return s.When(checked.Get(), active) }),
					s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.5)))).Label(label).Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
			}
			feature("modelsVision", f.vision).Disabled(len(f.original.Capabilities.InputModalities) == 1 && f.vision.Peek())
			feature("modelsTools", f.tools)
			feature("modelsReasoningConfig", f.reasoning).OnChange(f.markReasoning)
			ui.Show(func() bool { b := f.original; b.ProviderModelID = f.id.Get(); return b.CanOfferFast(f.protocol) }, func() { feature("modelsShowFast", f.fast).Tooltip(f.T("modelsFastHint")) })
		})
		ui.Show(f.reasoning, f.reasoningFields)
	})
	ui.Show(func() bool { return f.problem.Get() != "" }, func() { ui.Text(f.problem).Style(s.TextColor(s.Palette.Danger), s.MaxLines(2)) })
	kit.Toolbar(func() {
		kit.Spacer()
		action("", f.T("commonCancel"), func() { f.modelForm.Set(nil) }).Style(outline).Disabled(f.saving)
		action("", save, f.submit).Style(primary).Disabled(func() bool { return f.saving() || strings.TrimSpace(f.id.Get()) == "" })
	})
}

func (f *modelForm) markReasoning() { f.reasoningChanged = true; f.problem.Set("") }

func (f *modelForm) reasoningFields() {
	kit.Heading(f.T("reasoningAvailableLevels"))
	kit.Toolbar(func() {
		for _, level := range reasoningLevels {
			if state := f.levels[level]; state != nil {
				label := f.levelName(level)
				ui.Checkbox(state, label).OnChange(f.markReasoning)
			}
		}
	})
	ui.Text(f.T("reasoningCustomValue"))
	ui.TextInput(f.custom).Password(func() bool { return f.Private && strings.Contains(f.custom.Get(), "@") }).OnChange(f.markReasoning).Placeholder(f.T("reasoningCustomValueDesc")).Label(f.T("reasoningCustomValue")).Style(s.Width(s.Fill))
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
		value, ok := customMapping(f.protocol, text, b.TokenLimits.OutputTokenLimit)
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
	if !encodeLevels(&r, next) {
		return f.T("reasoningCustomValueInvalid")
	}
	b.Capabilities.Reasoning = r
	return ""
}

func (f *modelForm) submit() {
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
