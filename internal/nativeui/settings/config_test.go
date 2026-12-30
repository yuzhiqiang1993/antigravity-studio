package settings

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestCommitRebasesUnrelatedFieldsAndRequiresFreshConfirmation(t *testing.T) {
	cfg := model.AppConfig{ConfigRevision: 7, Language: "en-US", GoProxyPort: 8321}
	read := func() model.AppConfig { return cfg }
	write := func(next model.AppConfig) error {
		if next.ConfigRevision != cfg.ConfigRevision {
			t.Fatal("提交了过期快照")
		}
		cfg = next
		cfg.ConfigRevision++
		return nil
	}
	lang := func(c *model.AppConfig) *string { return &c.Language }
	d := field(&cfg, lang, "zh-CN")
	attempts := 0
	saved, err := commit(d, nil, read, func(next model.AppConfig) error {
		attempts++
		if attempts == 1 {
			cfg.ConfigRevision++
			cfg.GoProxyPort = 8510
			return service.ErrConfigConflict
		}
		return write(next)
	})
	if err != nil || attempts != 2 || saved.Language != "zh-CN" || saved.ConfigRevision != 9 || cfg.GoProxyPort != 8510 {
		t.Fatalf("未正确合并并发修改，提交 %d 次，错误 %v", attempts, err)
	}
	d = field(&cfg, lang, "ja")
	cfg.ConfigRevision++
	cfg.Language = "en-US"
	latest, err := commit(d, nil, read, write)
	if !errors.Is(err, service.ErrConfigConflict) || cfg.Language != "en-US" || latest.ConfigRevision != 10 {
		t.Fatal("同字段修改没有触发冲突")
	}
	cfg.ConfigRevision++
	fresh, err := commit(d, &latest.ConfigRevision, read, write)
	if !errors.Is(err, service.ErrConfigConflict) || cfg.Language != "en-US" {
		t.Fatal("过期的覆盖确认仍然生效")
	}
	if _, err := commit(d, &fresh.ConfigRevision, read, write); err != nil || cfg.Language != "ja" {
		t.Fatal("确认后未保存草稿")
	}
}

func TestResetSettingsChecksFreshValuesBeforeWriting(t *testing.T) {
	for _, id := range []string{"logs", "subagentRules"} {
		t.Run(id, func(t *testing.T) {
			cfg := model.AppConfig{ConfigRevision: 1, ActivityRetentionDays: 21}
			cfg.SubagentModelPolicy.RoleRules = []model.SubagentRoleRule{makeRule("role:coder", "one")}
			var e *editor
			tt := ui.NewTester(func() { e = newEditor(kit.NewPage(nil, nil, "zh-CN", false, nil)) }, 1080, 700)
			defer tt.Close()
			e.accept(cfg)
			for _, item := range e.entries() {
				if item.id == id {
					item.reset()
					break
				}
			}
			d := e.pending.Peek()
			if d == nil {
				t.Fatal("没有生成还原操作")
			}
			cfg.ConfigRevision++
			if id == "logs" {
				cfg.ActivityRetentionDays = 30
			} else {
				cfg.SubagentModelPolicy.RoleRules = []model.SubagentRoleRule{makeRule("role:coder", "two")}
			}
			read := func() model.AppConfig { return cfg }
			writes := 0
			write := func(next model.AppConfig) error {
				writes++
				cfg = next
				cfg.ConfigRevision++
				return nil
			}
			current, err := commit(*d, nil, read, write)
			if !errors.Is(err, service.ErrConfigConflict) || writes != 0 || current.ActivityPersistenceEnabled {
				t.Fatalf("确认前已覆盖新值，写入 %d 次，错误 %v", writes, err)
			}
			if _, err := commit(*d, &current.ConfigRevision, read, write); err != nil {
				t.Fatalf("已确认的还原失败 %v", err)
			}
			if id == "logs" && (!cfg.ActivityPersistenceEnabled || cfg.ActivityRetentionDays != 7) {
				t.Fatal("未同时还原日志保存开关与保留天数")
			}
			if id == "subagentRules" && len(cfg.SubagentModelPolicy.RoleRules) != 0 {
				t.Fatal("角色规则未清空")
			}
			if _, err := commit(*d, nil, read, write); err != nil || writes != 1 {
				t.Fatalf("重复还原应当跳过，写入 %d 次，错误 %v", writes, err)
			}
		})
	}
}

func TestOnlyReplaceMatchingRule(t *testing.T) {
	before := makeRule("role:coder", "one")
	before.ID, before.Label = "42", "backend"
	next := before
	next.Enabled = false
	d := ruleChange("role:coder", &before, &next)
	rules := []model.SubagentRoleRule{makeRule("type:Coder", "two"), before}
	rules[1].ModelID = new("one")
	c := model.AppConfig{SubagentModelPolicy: model.SubagentModelPolicy{Mode: "inherit", RoleRules: rules}}
	if changed, err := d.apply(&c, false); err != nil || !changed {
		t.Fatal("不同指针的相同值不应冲突")
	}
	got := c.SubagentModelPolicy.RoleRules
	if !rules[1].Enabled || got[1].Enabled || got[1].ID != "42" || got[1].Label != "backend" || got[0] != rules[0] {
		t.Fatal("修改污染原始切片、覆盖其他规则或丢失元数据")
	}
	if ruleIndex(got, typeMatch(" TYPE: coder ")) != 0 || ruleIndex(got, typeMatch("Coder")) != 0 || typeMatch("type: ") != "" {
		t.Fatal("精确类型未正确去重或与内置角色混淆")
	}
	got[1].Enabled = true
	if _, err := d.apply(&c, false); err != nil {
		t.Fatal(err)
	}
	got[1].ModelID = new("another")
	c.SubagentModelPolicy.RoleRules = got
	if _, err := d.apply(&c, false); !errors.Is(err, service.ErrConfigConflict) {
		t.Fatal("覆盖了被其他操作修改的同一条规则")
	}
}

func TestPresetKeepsUnrelatedChangesAndChecksRetention(t *testing.T) {
	before := model.AppConfig{LightweightMode: true, SessionAutoRefreshSeconds: 90, ActivityRetentionDays: 21}
	restore := settingPreset{id: model.SettingsPresetDefault}
	d := restore.change(&before)
	current := before
	current.ActivityRetentionDays = 30
	if changed, err := d.apply(&current, false); !errors.Is(err, service.ErrConfigConflict) || changed || current.ActivityRetentionDays != 30 {
		t.Fatal("恢复默认预设前未检查最新的日志保留期")
	}
	latest := current
	if changed, err := d.apply(&current, true); !changed || err != nil || current.ActivityRetentionDays != 7 || !restore.active(&current) {
		t.Fatal("确认后未能完整恢复默认设置")
	}
	e := newEditor(&kit.Page{Lang: "zh-CN"})
	if !strings.Contains(e.conflictDetail(&latest, &current), "30 → 7") {
		t.Fatal("覆盖确认应显示日志保留天数的变化")
	}
	current.SessionAutoRefreshSeconds = 120
	if restore.active(&current) {
		t.Fatal("会话刷新间隔已改动，预设不应仍显示生效")
	}

	current = before
	current.SubagentModelPolicy.RoleRules = []model.SubagentRoleRule{makeRule("role:coder", "one")}
	save := settingPreset{id: model.SettingsPresetSaver}.change(&before)
	if changed, err := save.apply(&current, false); !changed || err != nil || len(current.SubagentModelPolicy.RoleRules) != 1 {
		t.Fatal("省额度预设不应覆盖另一处刚添加的角色规则")
	}
}

func TestRouteAndTitleModels(t *testing.T) {
	e := newEditor(&kit.Page{Lang: "en-US", Private: true})
	cfg := model.AppConfig{
		DisabledOfficialCatalogModelIDs: []string{"off"},
		Providers:                       []model.Provider{{ID: "a", Name: "personal", Enabled: true}, {ID: "b"}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{ProviderConfigID: "a", BindingID: "1", Enabled: true},
			{ProviderConfigID: "b", BindingID: "2", Enabled: true},
			{ProviderConfigID: "a", BindingID: "3"},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{CatalogModelID: "ok", BindingID: new("1"), Enabled: true},
			{CatalogModelID: "private", DisplayName: "sensitive", BindingID: new("1"), Enabled: true},
			{CatalogModelID: "no", BindingID: new("2"), Enabled: true},
			{CatalogModelID: "hidden", BindingID: new("3"), Enabled: true},
			{CatalogModelID: "group", BindingID: new("1"), Kind: model.ModelVariantTiered, Enabled: true},
		},
	}
	options := e.routeOptions(cfg, []model.OfficialCatalogModel{
		{CatalogModelID: "ok", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "off", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "old", Roles: []string{"agent"}, IsRecommended: true, IsDeprecated: true},
		{CatalogModelID: "internal", Roles: []string{"tool"}, IsRecommended: true},
	})
	if !slices.Equal(options.ids, []string{"ok", "private"}) || strings.Contains(options.labels["private"], "personal") || strings.Contains(options.labels["private"], "sensitive") {
		t.Fatal("候选筛选、去重或隐私模式错误")
	}
	ordered := e.routeOptions(model.AppConfig{}, []model.OfficialCatalogModel{
		{CatalogModelID: "text-low", DisplayName: "Text (Low)", AgentSortOrder: new(int64(1))},
		{CatalogModelID: "text-preview", DisplayName: "Text (Preview)", AgentSortOrder: new(int64(2))},
		{CatalogModelID: "text-high", DisplayName: "Text (High)", AgentSortOrder: new(int64(3))},
	})
	if !slices.Equal(ordered.ids, []string{"text-high", "text-low", "text-preview"}) {
		t.Fatal("旧目录的档位排序或模型身份括注处理不正确")
	}
}

func TestGraphicsRenderChoicesAndChange(t *testing.T) {
	if got := graphicsRenderChoices("windows", ""); !slices.Equal(got, []string{"auto", "no_partial", "software"}) {
		t.Fatalf("windows 选项应含三档，实际 %v", got)
	}
	if got := graphicsRenderChoices("darwin", ""); !slices.Equal(got, []string{"auto", "software"}) {
		t.Fatalf("非 Windows 默认选项应仅含两档，实际 %v", got)
	}
	if got := graphicsRenderChoices("darwin", "no_partial"); !slices.Equal(got, []string{"auto", "no_partial", "software"}) {
		t.Fatalf("存在历史 no_partial 值时应保留展示以便切回，实际 %v", got)
	}

	cfg := model.AppConfig{}
	if changed, err := graphicsRenderChange(&cfg, model.GraphicsRenderModeSoftware).apply(&cfg, false); err != nil || !changed || cfg.GraphicsRenderMode != "software" {
		t.Fatalf("切到软件渲染失败: changed=%t err=%v val=%q", changed, err, cfg.GraphicsRenderMode)
	}
	e := newEditor(&kit.Page{Lang: "zh-CN"})
	if detail := e.conflictDetail(&model.AppConfig{}, &cfg); !strings.Contains(detail, "自动 → 软件渲染") {
		t.Fatalf("冲突详情缺少图形渲染模式变化: %q", detail)
	}
	if changed, err := graphicsRenderChange(&cfg, model.GraphicsRenderModeAuto).apply(&cfg, false); err != nil || !changed || cfg.GraphicsRenderMode != "" {
		t.Fatalf("切回自动应清空持久化字段: changed=%t err=%v val=%q", changed, err, cfg.GraphicsRenderMode)
	}
}
