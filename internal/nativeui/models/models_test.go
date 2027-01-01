package models

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestCatalogIdentityAndPolicy(t *testing.T) {
	makeModel := func(id, name string) model.OfficialCatalogModel {
		return model.OfficialCatalogModel{CatalogModelID: id, DisplayName: name, ProviderVendor: "google", IsRecommended: true, Roles: []string{"agent"}}
	}
	models := []model.OfficialCatalogModel{makeModel("gemini-low", "Gemini (Argon) (Low)"), makeModel("gemini-high", "Gemini (Argon) (High)"), makeModel("gemini-carbon", "Gemini (Carbon)"), makeModel("other-low", "Gemini (Argon) (Low)"), makeModel("retired", "Retired")}
	models[4].IsDeprecated = true
	cfg := model.AppConfig{DisabledOfficialCatalogModelIDs: []string{"gemini-low"}, CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{
		{TargetType: model.CompressionTargetOfficialCatalog, TargetID: "gemini-medium"},
		{TargetType: model.CompressionTargetOfficialCatalog, TargetID: "gemini-low"},
	}}
	groups := officialCards(models, cfg, map[string]model.AccountQuotaSnapshot{
		"a": {ModelAvailabilities: map[string]string{"GEMINI-LOW": "HIGH_TRAFFIC"}},
		"b": {IsError: true, ModelAvailabilities: map[string]string{"gemini-high": "CONGESTED"}},
	})
	if len(groups) != 3 {
		t.Fatalf("分组数量 %d", len(groups))
	}
	g := groups[1]
	if g.name != "Gemini (Argon)" || !slices.Equal(g.levels, []string{"High", "Low"}) || g.enabled || g.target.id != "gemini-low" || g.availability != model.ModelAvailabilityHighTraffic {
		t.Errorf("分组状态不符合目录 %+v", g)
	}
}

func TestCredentialsAndRedaction(t *testing.T) {
	p := model.Provider{Name: "test", Protocol: protocols[0], BaseURL: "https://example.invalid/v1", APIKey: new("local-only-secret"), Headers: map[string]string{"X-Api-Key": "custom-value", "X-Client": "sdk"}}
	c := newConnection(p)
	c.generate.Set("https://other.invalid/generate")
	if _, key := c.build(&p, "p", "save"); key != "providerCredentialsTargetChanged" {
		t.Fatal("跨域保存未阻止")
	}
	if _, key := c.build(&p, "p", "generate"); key != "providerCredentialsTargetChanged" {
		t.Fatal("跨域探测未阻止")
	}
	if _, key := c.build(&p, "p", "models"); key != "" {
		t.Fatal("未变更的目录来源应可探测")
	}
	c.generate.Set("")
	c.apiKey.Set("new-local-value")
	edited, key := c.build(&p, "p", "save")
	if key != "" || edited.Headers["X-Api-Key"] != "" || edited.Headers["X-Client"] != "sdk" {
		t.Fatal("更新凭据未正确处理覆盖头")
	}
	c.base.Set("https://other.invalid/v1")
	c.apiKey.Set("")
	edited, key = c.build(&p, "p", "save")
	if key != "" || edited.Headers != nil || edited.APIKey != nil {
		t.Fatal("新来源继承了已保存的凭据")
	}
	raw := `{"id":"model-1","items":[{"API_KEY":"sample-key","credential":"hidden","detail":"local-only-secret","url":"https://example.invalid/path?access_token=exposed","response":"custom-value"}]}`
	cleaned := safeJSON(raw, p)
	if !json.Valid([]byte(cleaned)) || !strings.Contains(cleaned, "model-1") {
		t.Fatal("清理后的目录无法读取")
	}
	for _, bad := range []string{"sample-key", "hidden", "local-only-secret", "custom-value", "exposed"} {
		if strings.Contains(cleaned, bad) {
			t.Fatal("目录含凭据")
		}
	}
}

func TestRediscoveryPreservesConfiguredValues(t *testing.T) {
	b := manualBinding("p", "one")
	b.Enabled = false
	b.DisplayName = "custom"
	b.TokenLimits.OutputTokenLimitSource = "catalog"
	b.Capabilities.Reasoning.Supported = new(false)
	old := newChoice(b, true)
	local := newChoice(manualBinding("p", "local"), false)
	rows, n, kept := mergeDiscovery([]*choice{old, local}, []model.DiscoveredModelInfo{
		{ID: "one", ContextWindow: new(8000), MaxTokens: new(2000), SupportsReasoning: new(true)},
		{ID: "two", SupportsReasoning: new(true), SupportedReasoningLevels: []string{"medium"}, InputModalities: []string{"text"}},
	}, model.Provider{ID: "p", Protocol: protocols[0]})
	if n != 2 || kept != 1 || len(rows) != 3 || rows[2] != local {
		t.Fatal("遗漏本地模型")
	}
	first := rows[0].binding.Peek()
	if first.Enabled || first.BindingID != b.BindingID || first.DisplayName != "custom" || hasReasoning(first.Capabilities.Reasoning) || *first.TokenLimits.ContextWindow != 131072 || *first.TokenLimits.OutputTokenLimit != 2000 {
		t.Fatal("错误覆盖本地绑定")
	}
	second := rows[1].binding.Peek()
	levels, err := model.ParseReasoningMappings(second.Capabilities.Reasoning.Levels)
	if err != nil || levels["medium"].Kind != "effort" || rows[1].checked.Peek() || !incomplete(*second) {
		t.Fatal("新增模型的档位、选择或缺失上限不正确")
	}
}

func TestRediscoveryRestoresTextForLegacyVisionBinding(t *testing.T) {
	legacy := model.ModelCapabilities{Roles: []string{"agent"}, InputModalities: []string{"image"}}
	for _, inputs := range [][]string{nil, {"image"}, {"text", "image"}} {
		caps := legacy
		mergeCapabilities(&caps, model.DiscoveredModelInfo{InputModalities: inputs}, protocols[0], nil, true)
		if !slices.Contains(caps.InputModalities, "image") || slices.Contains(caps.InputModalities, "text") != slices.Contains(inputs, "text") {
			t.Errorf("reported inputs %v, merged inputs %v", inputs, caps.InputModalities)
		}
	}
}

func TestPolicyUnitsAndReserve(t *testing.T) {
	p := &kit.Page{Lang: "zh-CN"}
	target := policyTarget{capacity: 1000000, output: 64000}
	tiny := policyTarget{capacity: 1024, output: 1024}
	if newPolicyDraft(&tiny).validate(p) == "" {
		t.Fatal("无工作窗口仍允许保存默认值")
	}
	d := newPolicyDraft(&target)
	d.preset.Set(len(presetLimits) + 1)
	if parseTokens("1M", 1024) != 1<<20 || parseTokens("1M", 1000) != 1000000 {
		t.Fatal("上限单位混用")
	}
	d.limit.Set("94")
	d.limitUnit.Set(1)
	if d.validate(p) == "" {
		t.Fatal("未扣除主模型预留")
	}
	d.limit.Set("80")
	a, b := d.values()
	if a != 800000 || b <= 0 || b >= a || d.validate(p) != "" {
		t.Fatalf("有效百分比未通过校验: limit=%d threshold=%d err=%q", a, b, d.validate(p))
	}
	// 官方模型保留原有透传 token_threshold 且受安全上限约束。
	official := policyTarget{
		kind: model.CompressionTargetOfficialCatalog, capacity: 1000000, output: 64000,
		defaults: &model.ModelCompressionPolicy{Enabled: true, MaxTokenLimit: 512000, TokenThreshold: 50000, MaxOutputTokens: 32768},
	}
	od := newPolicyDraft(&official)
	od.preset.Set(1)
	od.selectPreset()
	if lim, th := od.values(); lim != 256000 || th != 50000 {
		t.Fatalf("官方模型切预设应保留官方透传阈值: limit=%d threshold=%d", lim, th)
	}
}

// 只挂载内存中的视图，不构造服务，不读宿主目录，不发起真实探测。
func testScreen(t *testing.T, data *snapshot, private bool) (*screen, *ui.Tester) {
	t.Helper()
	var v *screen
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "zh-CN", private, nil)
		v = newScreen(p)
		v.data.Set(data)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.FontSize(13)).Children(v.mount)
	}, 1080, 700)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	return v, tt
}

func TestNativeProviderWizard(t *testing.T) {
	v, tt := testScreen(t, &snapshot{presets: model.ProviderPresets()}, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v", label, err)
		}
		tt.Advance(time.Second)
	}
	click("+  " + v.T("modelsAddProvider"))
	preset, _ := model.FindProviderPreset("openai")
	click(preset.Name)
	click(v.T("providerSkipFetchManualAdd"))
	click("+  " + v.T("providerAddNewModel"))
	click(v.T("providerModelIdLabel"))
	tt.Type("gpt-5")
	click(v.T("modelsShowFast"))
	click(v.T("providerAddAndSelect"))
	e := v.editor.Peek()
	if e == nil || len(e.selected()) != 1 || !e.selected()[0].binding.Peek().ShowFast || !tt.HasText("gpt-5") {
		t.Fatal("手动添加模型未回填列表")
	}
	click(v.T("commonCancel"))
	click(v.T("commonCancel"))
	if v.editor.Peek() != e || len(e.selected()) != 1 {
		t.Fatal("取消放弃应保留草稿")
	}
	click(v.T("commonCancel"))
	click(v.T("commonDiscardChanges"))
	if v.editor.Peek() != nil {
		t.Fatal("放弃确认后未关闭向导")
	}
	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Errorf("未追踪的读取 %v", untracked)
	}
}

func TestNativeCardPolicyAndProbes(t *testing.T) {
	p := model.Provider{ID: "p", Name: "Vendor", Protocol: model.ProtocolOpenAIResponses, BaseURL: "https://example.invalid", Enabled: true, APIKey: new("local-marker-key")}
	b := manualBinding(p.ID, "gpt-5")
	b.ShowFast = true
	d := &snapshot{providers: []model.Provider{p}, bindings: byProvider([]model.ProviderModelBinding{b}), source: catalogSource{key: sourceKey{host: "app", preference: "auto"}}}
	for _, id := range []string{"A", "B", "C", "D", "E", "F"} {
		d.groups = append(d.groups, &card{name: "Gemini " + id, id: id, tools: true, vision: true, enabled: true, reasoning: true, levels: []string{"High", "Low"}, target: policyTarget{kind: model.CompressionTargetOfficialCatalog, id: id, name: id, capacity: 1000000, output: 64000}})
	}
	v, tt := testScreen(t, d, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v", label, err)
		}
		tt.Advance(time.Second)
	}
	a, found := tt.Find("Gemini A")
	c, ok := tt.Find("Gemini C")
	f, last := tt.Find("Gemini F")
	if !found || !ok || !last || a.Y != c.Y || f.Y <= a.Y || f.Y > 700 {
		t.Fatalf("三列布局异常 A=%v C=%v F=%v", a, c, f)
	}
	click(v.T("modelsOfficialDefault") + " · 1M")
	click("512K")
	if !tt.HasText("512,000") || !tt.HasText(v.T("policyGaugeTriggerAt", "value", "512K")) {
		t.Error("预设未更新自动压缩上限")
	}
	click(v.T("policyPresetCustom"))
	if !tt.HasText(v.T("policyMaxShort", "value", "936K")) {
		t.Error("自定义模式缺少安全上限快捷按钮")
	}
	click(v.T("commonCancel"))
	click(withCount(p.Name, 1))
	if tt.HasExactText("工具") || !tt.HasText(v.T("modelsFastProbeShort")) {
		t.Fatal("卡片应保留 Fast 测试并移除独立工具测试")
	}
	set := v.probes[p.ID]
	set.batch.Set(true)
	tt.Frame()
	if !tt.HasExactText("测试中") || tt.HasExactText("工具") || !tt.HasExactText(v.T("modelsFastProbeShort")) {
		t.Fatal("批量测试应完整显示状态并保留 Fast 入口")
	}
	set.batch.Set(false)
	set.rows[b.BindingID][ping].Set(&probe{result: model.ModelTestResult{Status: "error", StatusCode: 401}})
	tt.Frame()
	click(v.T("modelsPingProbeShort") + " !")
	if !tt.HasText(v.T("modelsTestDiagnosis401")) {
		t.Fatal("失败详情没有呈现诊断")
	}
	click(v.T("commonClose"))
	click(v.T("modelsEditConfig"))
	if strings.Contains(strings.Join(tt.Texts(), " "), *p.APIKey) {
		t.Fatal("已保存凭据未遮蔽")
	}
	click(v.T("providerStepManageExistingModels"))
	editor := v.editor.Peek()
	click(v.T("browserActionEdit"))
	if tt.HasExactText(v.T("providerBatchSetContext")) || !tt.HasExactText(v.T("modelFormDraftHint")) {
		t.Fatal("编辑模型时应只显示模型表单，并提示应用到服务商草稿")
	}
	click(v.T("modelsTools"))
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !tt.HasText(v.T("modelFormDiscardMessage")) || v.editor.Peek() != editor {
		t.Fatal("Esc 未保护模型或上层服务商草稿")
	}
	click(v.T("commonDiscardChanges"))
	if v.editor.Peek() != editor || !tt.HasExactText(v.T("providerBatchSetContext")) || editor.selected()[0].binding.Peek().Capabilities.Tools != b.Capabilities.Tools {
		t.Fatal("放弃模型修改后应回到原服务商草稿，不应用改动")
	}
	click(v.T("browserActionEdit"))
	click(v.T("modelsReasoningConfig"))
	click(v.T("modelReasoningHigh"))
	click(v.T("commonApply"))
	if !hasReasoning(v.editor.Peek().selected()[0].binding.Peek().Capabilities.Reasoning) {
		t.Fatal("推理档位未保存到草稿")
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("未追踪的读取 %v", reads)
	}
}

func TestProviderEditorKeepsPromptCachePreference(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses} {
		p := model.Provider{ID: "p", Name: "Gateway", BaseURL: "https://example.invalid/v1", Protocol: protocol, SendPromptCacheKey: true}
		c := newConnection(p)
		edited, errKey := c.build(&p, p.ID, "save")
		if errKey != "" || !edited.SendPromptCacheKey {
			t.Fatalf("editing %s lost the cache preference: %s", protocol, errKey)
		}
		c.protocol.Set(model.ProtocolAnthropicMessages)
		edited, errKey = c.build(&p, p.ID, "save")
		if errKey != "" || edited.SendPromptCacheKey {
			t.Fatalf("protocol switch retained an unsupported setting: %s", errKey)
		}
	}
}

func TestProviderConnectionVisibility(t *testing.T) {
	for _, private := range []bool{false, true} {
		d := &snapshot{}
		v, tt := testScreen(t, d, private)
		v.openEditor(d, nil)
		editor := v.editor.Peek()
		const base = "http://127.0.0.1:12345/v1"
		editor.usePreset(model.ProviderPresetTemplate{DefaultBaseURL: base, Protocol: model.ProtocolOpenAIResponses}, "Example")
		editor.apiKey.Set("fake-credential")
		editor.advanced.Set(true)
		tt.Advance(time.Second)
		for _, text := range []string{"Example", base, protocolName(model.ProtocolOpenAIResponses), base + "/models", base + "/responses", v.T("providerPromptCacheKeyLabel")} {
			if !tt.HasExactText(text) {
				t.Fatalf("隐私模式 %t 缺少连接配置 %q", private, text)
			}
		}
		editor.models.Set(base + "/custom-models")
		editor.generate.Set(base + "/custom-responses")
		tt.Frame()
		if !tt.HasExactText(editor.models.Peek()) || !tt.HasExactText(editor.generate.Peek()) {
			t.Fatal("自定义端点不可见")
		}
		editor.models.Set("")
		editor.generate.Set("")
		editor.base.Set("https://user:fake-password@example.invalid/v1?key=fake-query")
		editor.name.Set("fake-credential")
		tt.Frame()
		for _, secret := range []string{"fake-credential", "fake-password", "fake-query"} {
			if tt.HasText(secret) {
				t.Fatal("连接配置暴露了凭据")
			}
		}
		editor.protocol.Set(model.ProtocolGeminiGenerateContent)
		editor.base.Set("https://aiplatform.googleapis.com")
		editor.project.Set("example-project")
		editor.location.Set("us-central1")
		editor.inline.Set(`{"private_key":"fixture-json-key"}`)
		tt.Advance(time.Second)
		if !tt.HasExactText("example-project") || !tt.HasText("/projects/example-project/locations/us-central1/") || tt.HasText("fixture-json-key") {
			t.Fatal("项目或区域配置不可见，或服务账号私钥未隐藏")
		}
	}
}

func TestPrivateEditorSurvivesReload(t *testing.T) {
	p := model.Provider{ID: "saved", Name: "Example provider", BaseURL: "https://private.invalid/v1", APIKey: new("isolated-credential"), Enabled: true, Protocol: protocols[0]}
	d := &snapshot{developer: true, providers: []model.Provider{p}, source: catalogSource{key: sourceKey{host: "app", account: "id"}, accounts: []catalogAccount{{id: "id", email: "private@example.invalid"}}}}
	v, tt := testScreen(t, d, true)
	if tt.HasText("JSON") || tt.HasText("private@example.invalid") {
		t.Fatal("隐私模式暴露目录或邮箱")
	}
	v.tab.Set(p.ID)
	tt.Frame()
	if !tt.HasExactText(p.Name) || !tt.HasExactText(p.BaseURL) {
		t.Fatal("隐私模式不应隐藏服务商名称和地址")
	}
	if err := tt.Click(v.T("modelsEditConfig")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	editor := v.editor.Peek()
	if editor == nil {
		t.Fatal("未打开服务商配置")
	}
	editor.name.Set("private edit")
	fresh := *d
	fresh.nodeIssue = "diagnostic"
	v.data.Set(&fresh)
	tt.Frame()
	if v.editor.Peek() != editor || editor.name.Peek() != "private edit" {
		t.Fatal("刷新快照覆盖了在编草稿")
	}
	text := strings.Join(tt.Texts(), " ")
	if !tt.HasExactText("private edit") || !tt.HasExactText(p.BaseURL) {
		t.Fatal("隐私模式不应遮挡服务商配置草稿")
	}
	for _, secret := range []string{*p.APIKey, v.T("providerViewModelsResponse")} {
		if strings.Contains(text, secret) {
			t.Fatal("编辑器暴露隐私字段")
		}
	}
	if v.modelHint("gpt-5") != v.T("assistantModelChoose") {
		t.Fatal("排查指令泄露模型名")
	}
}

func TestSingleModelDraftSurvivesReload(t *testing.T) {
	p := model.Provider{ID: "saved", Protocol: model.ProtocolOpenAIResponses}
	b := manualBinding(p.ID, "example-model@20260101")
	v, tt := testScreen(t, &snapshot{providers: []model.Provider{p}, bindings: byProvider([]model.ProviderModelBinding{b})}, true)
	v.editSaved(p, b)
	form := v.modelForm.Peek()
	form.name.Set("我的草稿")
	changed := b
	changed.DisplayName = "其他窗口已保存"
	v.data.Set(&snapshot{providers: []model.Provider{p}, bindings: byProvider([]model.ProviderModelBinding{changed})})
	tt.Frame()
	if !tt.HasExactText(b.ProviderModelID) {
		t.Fatal("模型版本号被当作邮箱隐藏")
	}
	var draft model.ProviderModelBinding
	form.apply = func(next model.ProviderModelBinding) { draft = next }
	form.submit()
	if v.modelForm.Peek() != form || form.original.DisplayName != b.DisplayName || draft.DisplayName != "我的草稿" || draft.ProviderModelID != b.ProviderModelID {
		t.Fatal("列表更新覆盖了原始模型、绑定或未保存的输入")
	}
}

func TestCatalogSourceAndReauthorization(t *testing.T) {
	accounts := []model.AccountInfo{{ID: "id", Profile: model.AccountProfile{Email: "account@example.invalid"}, HasUsableCredential: true}}
	hosts := []model.HostDetailedStatus{{Type: model.HostTypeVSCode, IsRunning: true, IsInstalled: true, ActiveEmail: &accounts[0].Profile.Email}}
	d := resolveSource(model.AppConfig{}, hosts, map[string]string{"vscode": ""}, accounts, nil)
	if d.problem != "modelsOfficialAccountNotLoggedIn" || d.key.account != "" {
		t.Fatal("权威登出状态被旧登录信息覆盖")
	}
	d = resolveSource(model.AppConfig{}, hosts, nil, accounts, nil)
	if d.key.host != model.HostTypeExtension || d.key.account != "id" || d.problem != "" {
		t.Fatal("宿主别名未正确归并")
	}
	d = resolveSource(model.AppConfig{OfficialCatalogAccountID: "id"}, hosts, nil, accounts, map[string]model.AccountQuotaSnapshot{"id": {IsForbidden: true, IneligibleReason: "SUBSCRIPTION_REQUIRED"}})
	if d.problem != "accountsBadgeNoLicense" {
		t.Fatal("不可用账号被错误分类")
	}
}

func TestProbeInvalidation(t *testing.T) {
	p := model.Provider{ID: "p", Protocol: protocols[0], BaseURL: "https://example.invalid", APIKey: new("test-value")}
	b := manualBinding(p.ID, "gpt-5")
	b.ShowFast = true
	set := newProbeSet(p, []model.ProviderModelBinding{b})
	for _, s := range set.rows[b.BindingID] {
		s.Set(&probe{result: model.ModelTestResult{Status: "success"}})
	}
	b.Enabled = false
	b.ShowFast = false
	next := set.reconcile(p, []model.ProviderModelBinding{b})
	if next == nil || next.rows[b.BindingID][ping].Peek() == nil || next.rows[b.BindingID][fast].Peek() != nil {
		t.Fatal("普通版和 Fast 探测状态未隔离")
	}
	p.APIKey = new("changed-value")
	if set.reconcile(p, []model.ProviderModelBinding{b}) != nil {
		t.Fatal("凭据变更后沿用旧结果")
	}
}

func TestProviderEditorHidesScrollbarsAndScrolls(t *testing.T) {
	p := model.Provider{ID: "p_scroll", Name: "Magpie", Protocol: model.ProtocolOpenAIResponses, BaseURL: "https://example.invalid/v1", Enabled: true}
	var bindings []model.ProviderModelBinding
	for i := range 7 {
		b := manualBinding(p.ID, "m-"+string(rune('a'+i)))
		b.DisplayName = "Model " + string(rune('A'+i))
		bindings = append(bindings, b)
	}
	d := &snapshot{presets: model.ProviderPresets(), providers: []model.Provider{p}, bindings: byProvider(bindings)}
	v, tt := testScreen(t, d, false)
	tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: true})
	v.openEditor(d, &p)
	v.editor.Peek().goStep(2)
	tt.Advance(time.Second)

	first, ok := tt.Find("Model A")
	if !ok {
		t.Fatal("未渲染首个模型卡片")
	}
	tt.Scroll(ui.Point{X: first.X + 80, Y: first.Y + 40}, 0, 420)
	tt.Advance(200 * time.Millisecond)
	last, ok := tt.Find("Model G")
	if !ok || last.Y >= 640 || last.Y < 160 {
		t.Fatalf("滚轮滚动后底部模型未进入可见区: ok=%v box=%+v", ok, last)
	}
	// 使用默认浅色主题（滚动条原色为明显灰块）并悬停列表右缘；无滚动条时测试按钮右侧不应被灰条覆盖。
	panel, ok := tt.Find(v.T("providerEditTitle", "name", p.Name))
	if !ok {
		t.Fatal("未找到编辑弹窗")
	}
	rightX := int(panel.X + panel.W - 26)
	tt.MoveTo(ui.Point{X: float32(rightX), Y: last.Y})
	tt.Advance(100 * time.Millisecond)
	img := tt.Image()
	darkPixels := 0
	for y := int(panel.Y + 180); y < int(panel.Y+panel.H-80); y++ {
		c := img.RGBAAt(rightX, y)
		if c.R < 200 && c.G < 200 && c.B < 200 {
			darkPixels++
		}
	}
	if darkPixels > 40 {
		t.Fatalf("弹窗模型列表右缘仍检测到疑似滚动条像素数=%d (x=%d)", darkPixels, rightX)
	}
	// 模型表单暂时取代向导，返回时要保留列表位置，筛选词变化时才回顶。
	e := v.editor.Peek()
	e.editChoice(e.rows.Peek()[6])
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if restored, found := tt.Find("Model G"); !found || restored.Y < 160 || restored.Y >= 640 || e.modelScroll.Y() == 0 {
		t.Fatalf("返回时丢失滚动位置 %+v", restored)
	}
	e.find.Set("Model A")
	tt.Advance(time.Second)
	if e.modelScroll.Y() != 0 || !tt.HasText("Model A") {
		t.Fatal("筛选后未回到列表首项")
	}

}

func TestCardHoverBottomEdgeDoesNotOscillate(t *testing.T) {
	c := &card{name: "Sample Model", enabled: true, target: policyTarget{capacity: 128000}}
	tt := ui.NewTester(func() {
		v := &screen{Page: kit.NewPage(nil, nil, "zh-CN", false, nil)}
		ui.Box().Style(s.Padding(20), s.Width(320), s.Height(240)).Children(func() {
			v.cardView(c, nil)
		})
	}, 360, 280)
	defer tt.Close()
	tt.Frame()
	// 卡片区域位于 (20,20,320,240)，将鼠标停在底边 1px 内验证不会因上移产生悬停振荡。
	tt.MoveTo(ui.Point{X: 160, Y: 259.5})
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatal("鼠标停在卡片底边时悬停动画未能稳定停止，疑似发生边缘振荡")
	}
}

func TestPendingRestartLifecycleAndCardBadge(t *testing.T) {
	svc := &service.StudioService{}
	kind, id := model.CompressionTargetProviderBinding, "binding-demo"
	runningOld := []model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: true, PIDs: []int{4101}}}
	runningNew := []model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: true, PIDs: []int{5202}}}

	// 1. 无运行宿主时不挂待重启标记
	markPolicyPendingRestart(svc, kind, id, nil)
	if got := reconcilePolicyPendingRestarts(svc, nil); len(got) != 0 {
		t.Fatalf("无运行宿主时不应记录待重启: %+v", got)
	}
	// 2. 有运行宿主时标记待重启，且旧 PID 未变期间保持
	markPolicyPendingRestart(svc, kind, id, runningOld)
	active := reconcilePolicyPendingRestarts(svc, runningOld)
	if !active[policyPendingKey(kind, id)] {
		t.Fatalf("运行中宿主保存策略后应标记待重启: %+v", active)
	}
	// 3. 卡片渲染出「待重启」标记
	c := &card{name: "BYOK Model", enabled: true, target: policyTarget{kind: kind, id: id, capacity: 512000}}
	tt := ui.NewTester(func() {
		v := &screen{Page: kit.NewPage(svc, nil, "zh-CN", false, nil), data: ui.NewSignal(&snapshot{pendingRestart: active})}
		ui.Box().Style(s.Padding(12), s.Width(320), s.Height(240)).Children(func() { v.cardView(c, nil) })
	}, 360, 280)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("待重启") {
		t.Fatalf("保存后卡片未显示待重启标记: %v", tt.Texts())
	}
	// 4. 宿主以新 PID 重启后自动消除待重启标记
	if got := reconcilePolicyPendingRestarts(svc, runningNew); len(got) != 0 {
		t.Fatalf("宿主重启后应清除待重启标记: %+v", got)
	}
}

func TestModelFormDismissalProtectsDraft(t *testing.T) {
	p := model.Provider{ID: "saved", Protocol: model.ProtocolOpenAIResponses}
	v, tt := testScreen(t, &snapshot{providers: []model.Provider{p}}, false)
	v.editSaved(p, manualBinding(p.ID, "original"))
	tt.Advance(time.Second)
	f := v.modelForm.Peek()
	f.name.Set("未保存的别名")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !tt.HasText(v.T("modelFormDiscardMessage")) || !tt.Focused(v.T("commonCancel")) {
		t.Fatal("误关编辑器时应默认保留草稿", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if v.modelForm.Peek() != f || !tt.HasText("未保存的别名") {
		t.Fatal("取消确认后草稿丢失")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if err := tt.Click(v.T("commonDiscardChanges")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if v.modelForm.Peek() != nil || tt.HasText(v.T("modelFormDiscardMessage")) {
		t.Fatal("明确放弃后未退出")
	}
}
