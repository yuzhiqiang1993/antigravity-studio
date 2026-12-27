package settings

import (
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
	cfg := model.AppConfig{ConfigRevision: 2, Language: "en-US", DeveloperMode: true, ActivityPersistenceEnabled: true,
		PricingOverrides: map[string]model.ModelPricingOverride{"test/test-model": {Mode: "custom", Input: new(0.5)}},
	}
	e.accept(cfg)
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(e.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !tt.HasText(e.T("settingsTheme")) || !tt.HasText(e.T("settingsLanguage")) {
		t.Fatal("初始快照未呈现")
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
	click("usagePricingConfigureBtn")
	click("usagePricingModeFree")
	if !tt.HasText(e.T("usagePricingFreeDesc")) {
		t.Fatal("编辑弹窗无法切换到免费模式")
	}
	click("usagePricingModeCustom")
	click("usagePricingFieldOutput")
	tt.Type("0.42")
	cfg.ConfigRevision++
	cfg.CollectNonChatLogs = true
	e.accept(cfg)
	tt.Frame()
	if p := e.pricing.Peek(); p == nil || p.rates[1].Peek() != "0.42" || p.rates[0].Peek() != "0.5" {
		t.Fatal("收到配置事件后费率草稿丢失")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(e.T("providerDiscardConfirmTitle")) {
		t.Fatal("意外关闭时未保护费率草稿")
	}
	click("commonCancel")
	tt.Advance(time.Second)
	if p := e.pricing.Peek(); p == nil || p.rates[1].Peek() != "0.42" {
		t.Fatal("取消关闭后草稿丢失")
	}
	click("commonCancel")
	click("commonConfirm")
	tt.Advance(time.Second)
	click("settingsAiPolicyTab")
	e.modelsLoading.Set(false)
	e.typeName.Set("Worker")
	click("settingsData")
	if e.path.Peek() != "draft.json" || e.typeName.Peek() != "Worker" {
		t.Fatal("页签切换丢失草稿")
	}
	click("settingsPerformanceTab")
	cfg.ConfigRevision++
	cfg.DeveloperMode = false
	e.accept(cfg)
	tt.Frame()
	if e.tab.Peek() != generalTab || tt.HasText(e.T("settingsPerformanceTab")) {
		t.Fatal("关闭开发者模式后仍能访问性能面板")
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
	pending := field(&cfg, func(c *model.AppConfig) *string { return &c.ThemeMode }, "light")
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
	cfg.ThemeMode = "dark"
	cfg.ConfigRevision++
	e.accept(cfg)
	tt.Frame()
	if e.path.Peek() != "personal.json" || e.pathBase.Peek() != "original.json" || e.typeName.Peek() != "Worker" || e.tab.Peek() != dataTab {
		t.Fatal("重建页面后草稿、原始版本或页签丢失")
	}
	if d := e.pending.Peek(); d == nil || d.done != nil || !e.conflict.Peek() || e.preview().ThemeMode != "light" || e.saved.Peek().ThemeMode != "dark" {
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
	}, 1108, 760)
	defer tt.Close()
	cfg := model.AppConfig{ConfigRevision: 1, TrayConfig: model.TrayTitleConfig{ShowTPS: true, Style: model.TrayTitleStyleLabeled}}
	e.accept(cfg)
	tt.Advance(time.Second)
	optionInfo := func(role ui.AccessRole, key string) ui.AccessInfo {
		t.Helper()
		v, ok := tt.AccessByRole(role, e.T(key))
		if !ok {
			t.Fatalf("缺少选项 %s", key)
		}
		return v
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
