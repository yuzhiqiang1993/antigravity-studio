package settings

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestCommitRebasesUnrelatedFieldsAndRequiresFreshConfirmation(t *testing.T) {
	cfg := model.AppConfig{ConfigRevision: 7, ThemeMode: "light", GoProxyPort: 8321}
	read := func() model.AppConfig { return cfg }
	write := func(next model.AppConfig) error {
		if next.ConfigRevision != cfg.ConfigRevision {
			t.Fatal("提交了过期快照")
		}
		cfg = next
		cfg.ConfigRevision++
		return nil
	}
	mode := func(c *model.AppConfig) *string { return &c.ThemeMode }
	d := field(&cfg, mode, "dark")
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
	if err != nil || attempts != 2 || saved.ThemeMode != "dark" || saved.ConfigRevision != 9 || cfg.GoProxyPort != 8510 {
		t.Fatalf("未正确合并并发修改，提交 %d 次，错误 %v", attempts, err)
	}
	d = field(&cfg, mode, "system")
	cfg.ConfigRevision++
	cfg.ThemeMode = "light"
	latest, err := commit(d, nil, read, write)
	if !errors.Is(err, service.ErrConfigConflict) || cfg.ThemeMode != "light" || latest.ConfigRevision != 10 {
		t.Fatal("同字段修改没有触发冲突")
	}
	cfg.ConfigRevision++
	fresh, err := commit(d, &latest.ConfigRevision, read, write)
	if !errors.Is(err, service.ErrConfigConflict) || cfg.ThemeMode != "light" {
		t.Fatal("过期的覆盖确认仍然生效")
	}
	if _, err := commit(d, &fresh.ConfigRevision, read, write); err != nil || cfg.ThemeMode != "system" {
		t.Fatal("确认后未保存草稿")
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
	titles := e.titleOptions([]model.TitleModelOption{{ID: "one"}, {ID: "two", IsDefault: true}, {ID: "two"}})
	if !slices.Equal(titles.ids, []string{"", "one", "two"}) || !strings.Contains(titles.labels[""], "two") {
		t.Fatal("未区分跟随默认轻量模型与固定模型")
	}
}

func TestPricesDistinguishMissingFromZero(t *testing.T) {
	candidate := model.PricingCatalogCandidate{HasInput: true, HasOutput: true, Output: 0.75, HasReasoning: true, ReasoningFromOutput: true}
	value := copyCandidate(candidate)
	p := newPriceEditor("vendor/name", value)
	if p.rates[0].Peek() != "0" || p.rates[4].Peek() != "" || p.rates[1].Peek() != "0.75" {
		t.Fatal("复制费率未区分空值、零和跟随输出价")
	}
	for _, input := range []string{"-1", "Inf", "NaN", "invalid"} {
		p.rates[0].Set(input)
		if _, key := p.value(); key != "usagePricingValidationNegative" {
			t.Errorf("接受了非法单价 %q", input)
		}
	}
	p.rates[0].Set("")
	p.rates[1].Set("")
	if _, key := p.value(); key != "usagePricingValidationCustomRequired" {
		t.Fatal("空白费率不应保存")
	}
	p.rates[1].Set("0")
	next, key := p.value()
	if key != "" || next.Input != nil || next.Output == nil || *next.Output != 0 {
		t.Fatal("未按原意保存零单价")
	}
	base := map[string]model.ModelPricingOverride{p.key: value, "other": {Mode: "free"}}
	cfg := model.AppConfig{PricingOverrides: base}
	if _, err := priceChange(p.key, value, next).apply(&cfg, false); err != nil || *base[p.key].Output != 0.75 || cfg.PricingOverrides["other"].Mode != "free" {
		t.Fatal("更新费率时覆盖无关字段或污染了原始快照")
	}
}
