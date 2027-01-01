package settings

import (
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只在内存中挂载视图，故意不给 Page 绑定服务，不启动宿主、不读用户数据。
func TestDraftSurvivesConfigEventsAndTabs(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "en-US", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1080, 700)
	defer tt.Close()
	cfg := model.AppConfig{ConfigRevision: 2, Language: "en-US", DeveloperMode: true, ActivityPersistenceEnabled: true}
	e.accept(cfg)
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(e.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	// 初始为宽屏双栏（含左目录轨），点击左侧目录切换分域。
	if !tt.HasText(e.T("settingsAtlasTitle")) || !tt.HasText(e.T("settingsPresetsTitle")) {
		t.Fatal("初始星图总览未呈现")
	}
	click("settingsGeneral")
	if !tt.HasText(e.T("settingsLightweightModeTitle")) || !tt.HasText(e.T("settingsLanguage")) {
		t.Fatal("工作区常规设置未呈现")
	}
	if tt.HasText(e.T("settingsTheme")) || tt.HasText(e.T("settingsAutoCheckUpdate")) {
		t.Fatal("已迁出或重复的主题与更新开关不应再出现在常规设置中")
	}
	// 直接点开轻量模式开关时，应先弹出托盘关闭指引确认框，取消后不提交。
	click("settingsLightweightModeTitle")
	if !tt.HasText(e.T("settingsLightweightModeConfirmTitle")) {
		t.Fatal("开启轻量模式开关未弹出确认指引")
	}
	click("commonCancel")
	tt.Advance(time.Second)
	if e.preview().LightweightMode || e.pending.Peek() != nil {
		t.Fatal("取消开启轻量模式后状态未回弹")
	}
	click("settingsData")
	click("settingsDataPricingTitle")
	tt.Type("draft.json")
	cfg.CustomPricingPath, cfg.ConfigRevision = new("other.json"), 3
	e.accept(cfg)
	e.accept(model.AppConfig{ConfigRevision: 1})
	tt.Frame()
	if !tt.HasText(e.T("accountsRelayConfigStale")) || e.path.Peek() != "draft.json" || e.revision != 3 {
		t.Fatal("后台配置更新覆盖了用户输入或过期快照生效")
	}
	click("settingsAiPolicyTab")
	e.modelsLoading.Set(false)
	e.typeName.Set("Worker")
	click("settingsData")
	if e.path.Peek() != "draft.json" || e.typeName.Peek() != "Worker" {
		t.Fatal("页签切换丢失草稿")
	}
	click("settingsAboutTab")
	if !tt.HasText(e.T("settingsPerfRealtimeTitle")) {
		t.Fatal("开发者模式开启时未展示内联性能监控")
	}
	cfg.ConfigRevision++
	cfg.DeveloperMode = false
	e.accept(cfg)
	tt.Frame()
	if tt.HasText(e.T("settingsPerfRealtimeTitle")) {
		t.Fatal("关闭开发者模式后仍展示性能监控")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("响应式绑定不正确，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestRemountKeepsDraftInOriginalWindow(t *testing.T) {
	var e *editor
	private := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.DynamicOn(private.Get, func(on bool) {
			e = newEditor(kit.NewPage(nil, nil, "en-US", on, nil))
			e.rememberDrafts()
			e.content()
		})
	}, 1080, 700)
	defer tt.Close()
	cfg := model.AppConfig{ConfigRevision: 2, CustomPricingPath: new("original.json")}
	e.accept(cfg)
	e.path.Set("personal.json")
	e.typeName.Set("Worker")
	e.tab.Set(dataTab)
	pending := field(&cfg, func(c *model.AppConfig) *string { return &c.Language }, "zh-CN")
	pending.done = func() { t.Fatal("执行了已卸载页面的回调") }
	e.pending.Set(&pending)
	e.conflict.Set(true)
	tt.Frame()
	private.Set(true)
	tt.Frame()
	e.accept(cfg)
	tt.Frame()
	if tt.HasText("personal.json") || tt.HasText("original.json") || tt.HasText("Worker") {
		t.Fatal("隐私模式显示上一视图未脱敏的草稿")
	}
	private.Set(false)
	tt.Frame()
	cfg.Language = "ja"
	cfg.ConfigRevision++
	e.accept(cfg)
	tt.Frame()
	if e.path.Peek() != "personal.json" || e.pathBase.Peek() != "original.json" || e.typeName.Peek() != "Worker" || e.tab.Peek() != dataTab {
		t.Fatal("重建页面后草稿、原始版本或页签丢失")
	}
	if d := e.pending.Peek(); d == nil || d.done != nil || !e.conflict.Peek() || e.preview().Language != "zh-CN" || e.saved.Peek().Language != "ja" {
		t.Fatal("页面重建后未安全保留待确认修改")
	}
	e.pending.Set(nil)
	e.path.Set("original.json")
	e.typeName.Set("")
}

func TestRoutingSelectionAndConflictDialog(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1080, 700)
	defer tt.Close()
	cfg := model.AppConfig{ConfigRevision: 7, SubagentModelPolicy: model.SubagentModelPolicy{Mode: "inherit"}}
	e.accept(cfg)
	e.tab.Set(routingTab)
	items := &catalog{}
	items.routes.add("alpha", "Alpha")
	items.routes.add("beta", "Beta")
	e.models.Set(items)
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(e.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("settingsSubagentModeCustom")
	if e.pending.Peek() == nil || stringValue(e.preview().SubagentModelPolicy.ModelID) != "alpha" {
		t.Fatal("选择固定路由时没有填充有效候选")
	}
	cfg.ConfigRevision++
	cfg.SubagentModelPolicy = e.preview().SubagentModelPolicy
	e.pending.Set(nil)
	e.accept(cfg)
	tt.Frame()
	click("settingsSubagentTargetModel")
	if err := tt.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if stringValue(e.preview().SubagentModelPolicy.ModelID) != "beta" {
		t.Fatal("选择器未正确写入目录 ID")
	}
	cfg.ConfigRevision++
	cfg.SubagentModelPolicy.ModelID = new("concurrent")
	e.accept(cfg)
	e.conflict.Set(true)
	tt.Frame()
	click("commonSave")
	if !tt.HasText("concurrent → beta") {
		t.Fatal("未向用户说明确认将覆盖哪个模型")
	}
	click("commonCancel")
	tt.Advance(time.Second)
	if !tt.HasText("Beta") || stringValue(e.saved.Peek().SubagentModelPolicy.ModelID) != "concurrent" {
		t.Fatal("取消覆盖后丢失草稿或修改了真源")
	}
}

// 配置回读只改控件值，不能重建焦点节点或把被禁用的指标也写回配置。
func TestTrayDisplayAndNetworkTabLifecycle(t *testing.T) {
	var e *editor
	var network *kit.Page
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		e.network = func() { network = e.Child(); ui.Text(network.T("settingsNetwork")) }
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1068, 760)
	defer tt.Close()
	cfg := model.AppConfig{ConfigRevision: 1, TrayConfig: model.TrayTitleConfig{ShowTPS: true, Style: model.TrayTitleStyleLabeled}}
	e.accept(cfg)
	e.tab.Set(generalTab)
	tt.Advance(time.Second)
	if runtime.GOOS == "darwin" {
		optionInfo := func(role ui.AccessRole, key string) ui.AccessInfo {
			t.Helper()
			v, ok := tt.AccessByRole(role, e.T(key))
			if !ok {
				t.Fatalf("缺少选项 %s", key)
			}
			return v
		}
		var prevMetric ui.AccessInfo
		for i, key := range []string{"settingsTrayActiveSessions", "settingsTrayAvgDuration", "settingsTrayTps", "settingsTrayLatestModel"} {
			if !tt.HasText(e.T(key)) {
				t.Fatalf("状态栏指标卡片未渲染可见标题 %s", key)
			}
			cur := optionInfo(ui.RoleCheckBox, key)
			if i > 0 && (cur.Bounds.Y != prevMetric.Bounds.Y || cur.Bounds.H != prevMetric.Bounds.H || cur.Bounds.X <= prevMetric.Bounds.X) {
				t.Fatalf("状态栏指标卡未单行等高排列: prev=%+v cur=%+v", prevMetric.Bounds, cur.Bounds)
			}
			prevMetric = cur
		}
		before := optionInfo(ui.RoleRadio, "settingsTrayOnlyIcon")
		if err := tt.Click(before.Name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if e.pending.Peek() == nil || !e.preview().TrayConfig.ShowOnlyIcon || e.preview().TrayConfig.Style != model.TrayTitleStyleLabeled || e.saved.Peek().TrayConfig.ShowOnlyIcon {
			t.Fatal("显示风格没有生成独立的待保存修改")
		}
		cfg.TrayConfig = e.preview().TrayConfig
		cfg.ConfigRevision++
		e.accept(cfg)
		e.pending.Set(nil)
		tt.Advance(time.Second)
		if current := optionInfo(ui.RoleRadio, "settingsTrayOnlyIcon"); !current.Checked || current.ID != before.ID {
			t.Fatal("保存回读重建或重置了显示风格")
		}
		if metric := optionInfo(ui.RoleCheckBox, "settingsTrayTps"); !metric.Disabled || !metric.Checked {
			t.Fatal("仅显示图标应禁用指标且保留其原值")
		}
		if err := tt.Click(e.T("settingsTrayStyleCompact")); err != nil {
			t.Fatal(err)
		}
		if next := e.preview().TrayConfig; next.ShowOnlyIcon || next.Style != model.TrayTitleStyleCompact || !next.ShowTPS {
			t.Fatal("切回文字模式后指标或风格不正确")
		}
		cfg.TrayConfig = e.preview().TrayConfig
		cfg.ConfigRevision++
		e.accept(cfg)
		e.pending.Set(nil)
		tt.Frame()
		if metric := optionInfo(ui.RoleCheckBox, "settingsTrayTps"); metric.Disabled || !metric.Checked {
			t.Fatal("恢复文字模式后指标未重新可用")
		}
	} else {
		if tt.HasText(e.T("settingsTrayActiveSessions")) {
			t.Fatal("非 macOS 常规偏好页不应渲染状态栏指标卡片")
		}
		for _, item := range e.entries() {
			if item.id == "tray" {
				t.Fatal("非 macOS 设置目录不应包含状态栏显示条目")
			}
		}
	}
	tt.SetReduceMotion(true)
	e.typeName.Set("Worker")
	if err := tt.Click(e.T("settingsNetwork")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if network == nil || network.Ctx.Err() != nil || e.tab.Peek() != networkTab {
		t.Fatal("网络分区未挂载")
	}
	if err := tt.Click(e.T("settingsAboutTab")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if network.Ctx.Err() == nil || e.tab.Peek() != aboutTab || e.typeName.Peek() != "Worker" {
		t.Fatal("切页未释放网络分区或丢失草稿")
	}
}

func TestAtlasPresetsSearchKeysAndAbout(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1600, 900)
	defer tt.Close()
	cfg := model.AppConfig{
		ConfigRevision:              5,
		Language:                    "zh-CN",
		ThemeMode:                   "dark",
		ThemePalette:                "blue",
		ActivityPersistenceEnabled:  true,
		ActivityRetentionDays:       7,
		AutoCheckUpdate:             true,
		DesktopNotificationsEnabled: true,
		SessionAutoRefreshSeconds:   60,
		TrayConfig:                  model.TrayTitleConfig{ShowActiveSessions: true, Style: model.TrayTitleStyleCompact},
	}
	e.accept(cfg)
	tt.Frame()
	// 1. 快捷场景：点击协同降耗办公先预览再应用，涉及开启轻量模式时先弹出托盘关闭指引确认。
	if err := tt.Click(e.T("settingsPresetSaverName")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(e.T("settingsPresetApplyBtn")) {
		t.Fatal("点击快捷场景后未弹出应用确认条")
	}
	if err := tt.Click(e.T("settingsPresetApplyBtn")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(e.T("settingsLightweightModeConfirmTitle")) || !tt.HasText(e.T("settingsLightweightModeConfirmDesc")) {
		t.Fatal("首次开启轻量模式未弹出托盘位置指引确认框")
	}
	if err := tt.Click(e.T("commonConfirm")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !e.preview().LightweightMode || e.preview().SubagentModelPolicy.Mode != model.SubagentModelModeInherit || e.preview().PolicyGuardianModelPolicy.Mode != model.SubagentModelModeInherit {
		t.Fatal("应用协同降耗办公场景未更新轻量模式与子代理策略")
	}
	// 模拟预览后另一个入口改了无关字段。保存和回读走正式的提交逻辑。
	cfg.ConfigRevision++
	cfg.SessionAutoRefreshSeconds = 90
	saved, err := commit(*e.pending.Peek(), nil, func() model.AppConfig { return cfg }, func(next model.AppConfig) error {
		cfg = next
		cfg.ConfigRevision++
		return nil
	})
	if err != nil || !saved.LightweightMode || saved.SessionAutoRefreshSeconds != 90 {
		t.Fatalf("应用预设时覆盖了刷新间隔或误报冲突 %v", err)
	}
	e.pending.Set(nil)
	e.accept(saved)
	tt.Frame()
	// 2. 打开 AI 配置视图弹窗验证脱敏差异配置键。
	if _, ok := tt.AccessByRole(ui.RoleButton, e.T("settingsKeysToggle")); ok {
		t.Fatal("顶部工具栏不应再展示易误解的键名按钮")
	}
	if err := tt.Click(e.T("settingsAiViewBtn")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	diffText := e.blueprintText(true)
	if !tt.HasText(e.T("settingsAiBlueprintTitle")) || !strings.Contains(diffText, "workspace.lightweight_mode =") || !tt.HasText(diffText) {
		t.Fatalf("AI 配置视图弹窗未显示差异配置键，diff=%q", diffText)
	}
	if err := tt.Click(e.T("commonClose")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	// 3. 切到已修改筛选并测试全局搜索。
	e.scope.Set(scopeModified)
	tt.Frame()
	if !tt.HasText(e.T("settingsLightweightModeTitle")) || !tt.HasText(e.T("settingsRestoreDefaultBtn")) {
		t.Fatal("已修改筛选未列出已偏离默认的配置项")
	}
	e.scope.Set(scopeAll)
	e.query.Set("custom_pricing_path")
	tt.Frame()
	if !tt.HasText(e.T("settingsDataPricingTitle")) {
		t.Fatal("按语义键全局搜索未命中自定义费率文件")
	}
	// 4. 关于页突出展示维护者、双开源仓库与求 Star 引导；未触发彩蛋前不直接暴露开发者模式。
	e.selectTab(aboutTab)
	tt.Frame()
	for _, must := range []string{"@yuzhiqiang1993", "yuzhiqiang1993/antigravity-studio", "yuzhiqiang1993/antigravity-themes", e.T("aboutStarCtaBanner"), e.T("aboutStarAction")} {
		if !tt.HasText(must) {
			t.Fatalf("关于页缺少核心元素 %q", must)
		}
	}
	if tt.HasText(e.T("settingsDeveloperBadge")) || tt.HasText(e.T("settingsDeveloperActiveTitle")) {
		t.Fatal("未触发彩蛋前不应直接显示开发者模式入口")
	}
	// 5. 连续点击应用 Logo 8 次触发开发者模式彩蛋弹窗。
	for range 8 {
		if err := tt.Click(model.AppName); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !tt.HasText(e.T("settingsDeveloperBadge")) || !tt.HasText(e.T("settingsDeveloperActiveHint")) {
		t.Fatal("连续点击应用 Logo 8 次未触发开发者模式彩蛋确认框")
	}
	if err := tt.Click(e.T("commonConfirm")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !e.preview().DeveloperMode || !tt.HasText(e.T("settingsPerfRealtimeTitle")) {
		t.Fatal("确认彩蛋后未开启开发者模式并展开性能监控")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("响应式绑定不正确，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestOverviewAndSearchLocateSpotlight(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 1068, 740)
	defer tt.Close()
	e.accept(model.AppConfig{ConfigRevision: 1, Language: "zh-CN", ActivityPersistenceEnabled: true})
	tt.Frame()
	tt.Frame()

	// 0. 最小桌面宽度（1360px -> 工作区 1068px）下，3 张快速场景卡须排在同一行且等高，不退化成 2+1。
	var prev ui.AccessInfo
	for i, p := range presets {
		cur, ok := tt.AccessByRole(ui.RoleButton, e.T(p.nameKey))
		if !ok {
			t.Fatalf("缺少快捷场景按钮 %s", p.id)
		}
		if i > 0 && (cur.Bounds.Y != prev.Bounds.Y || cur.Bounds.H != prev.Bounds.H || cur.Bounds.X <= prev.Bounds.X) {
			t.Fatalf("快捷场景卡未单行等高排列: prev=%+v cur=%+v", prev.Bounds, cur.Bounds)
		}
		prev = cur
	}

	// 1. 从总览点击具体项「界面语言」应跳转到常规偏好并写入对应高亮锚点。
	if err := tt.Click(e.T("settingsLanguage")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e.tab.Peek() != generalTab || e.Spotlight.Peek().ID != "language" {
		t.Fatalf("点击总览项未定位到界面语言: tab=%d spotlight=%+v", e.tab.Peek(), e.Spotlight.Peek())
	}
	tt.Advance(400 * time.Millisecond)

	// 2. 普通切换页签应清空高亮锚点，避免无关卡片闪烁。
	if err := tt.Click(e.T("settingsAiPolicyTab")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e.tab.Peek() != routingTab || e.Spotlight.Peek().ID != "" {
		t.Fatalf("普通切页应清空高亮锚点: tab=%d spotlight=%+v", e.tab.Peek(), e.Spotlight.Peek())
	}

	// 3. 全局搜索后点击定位，应切到对应分域并设置对应高亮锚点（含减少动态模式）。
	tt.SetReduceMotion(true)
	e.query.Set("custom_pricing_path")
	tt.Frame()
	if err := tt.Click(e.T("settingsLocateBtn")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e.tab.Peek() != dataTab || e.Spotlight.Peek().ID != "pricingPath" {
		t.Fatalf("搜索定位未命中自定义费率文件: tab=%d spotlight=%+v", e.tab.Peek(), e.Spotlight.Peek())
	}
	tt.Advance(2 * time.Second)
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("定位高亮存在响应式违规，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestPresetPreviewAndResetSafety(t *testing.T) {
	var e *editor
	tt := ui.NewTester(func() {
		e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(e.content)
	}, 536, 510)
	defer tt.Close()
	tt.SetReduceMotion(true)
	cfg := model.AppConfig{ConfigRevision: 1, ActivityRetentionDays: 30, ActivityPersistenceEnabled: true, SessionAutoRefreshSeconds: 60,
		DesktopNotificationsEnabled: true, CustomPricingPath: new("/demo/private/pricing.json")}
	cfg.SubagentModelPolicy.RoleRules = []model.SubagentRoleRule{{Match: "type:demo", Enabled: false}}
	e.accept(cfg)
	tt.Advance(time.Second)
	click := func(key string) {
		t.Helper()
		if err := tt.Click(e.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	click("settingsPresetDefaultName")
	if !tt.HasText(e.T("settingsActivityRetentionTitle")) || len(e.presetDiff(presets[2], e.saved.Peek())) != 2 || strings.Contains(e.blueprintText(true), "private") {
		t.Fatal("未如实对照保留期和停用规则，或摘要暴露本机路径")
	}
	if n, ok := tt.AccessByRole(ui.RoleButton, e.T("settingsPresetApplyBtn")); !ok || n.Offscreen || n.Bounds.H < 30 {
		t.Fatal("小窗未露出应用按钮")
	}
	click("settingsPresetApplyBtn")
	if e.pending.Peek() != nil || !tt.HasText(e.T("activityRetentionHint")) {
		t.Fatal("缩短保留期前未二次确认")
	}
	click("commonCancel")
	if e.preview().ActivityRetentionDays != 30 || e.previewPreset.Peek() != model.SettingsPresetDefault {
		t.Fatal("取消后应保留原配置和预览")
	}
}
