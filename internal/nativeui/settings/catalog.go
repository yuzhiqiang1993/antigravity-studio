package settings

import (
	"cmp"
	"math"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type catalog struct {
	routes, titles options
}

type options struct {
	ids     []string
	labels  map[string]string
	sources map[string]string
}

func (o *options) add(id, name string) {
	if o.labels == nil {
		o.labels = make(map[string]string)
	}
	if _, exists := o.labels[id]; !exists {
		o.ids = append(o.ids, id)
		o.labels[id] = name
	}
}

func (o *options) addSource(id, source, name string) {
	if _, exists := o.labels[id]; exists {
		return
	}
	if o.sources == nil {
		o.sources = make(map[string]string)
	}
	o.sources[id] = source
	o.add(id, "["+source+"] "+name)
}

func (o options) first() string {
	if len(o.ids) == 0 {
		return ""
	}
	return o.ids[0]
}

func (e *editor) loadModels(ensure bool) {
	svc := e.Svc
	var official []model.OfficialCatalogModel
	var titles []model.TitleModelOption
	var cfg model.AppConfig
	if ensure {
		e.modelsLoading.Set(true)
	}
	e.Load("settings.catalog", func() error {
		official = svc.GetOfficialCatalog().Models
		var err error
		if ensure && len(official) == 0 {
			err = svc.EnsureOfficialCatalog()
			official = svc.GetOfficialCatalog().Models
		}
		local := svc.GetConfig()
		cfg.DisabledOfficialCatalogModelIDs = local.DisabledOfficialCatalogModelIDs
		cfg.ProviderModelBindings, cfg.ModelRouteVariants = local.ProviderModelBindings, local.ModelRouteVariants
		for _, provider := range local.Providers {
			if provider.Enabled {
				cfg.Providers = append(cfg.Providers, model.Provider{ID: provider.ID, Enabled: true, Name: provider.Name})
			}
		}
		titles = svc.GetAiTitleModelOptions()
		return err
	}, func(err error) {
		e.modelsLoading.Set(false)
		e.modelsFailed.Set(err != nil || len(official) == 0)
		data := &catalog{routes: e.routeOptions(cfg, official), titles: e.titleOptions(titles)}
		if !reflect.DeepEqual(e.models.Peek(), data) {
			e.models.Set(data)
		}
		if err != nil {
			e.Error(err)
		}
	})
}

// 与模型中心一致，旧目录缺少角色元数据时保留未废弃模型。
func agentModels(items []model.OfficialCatalogModel) []model.OfficialCatalogModel {
	hasRoles := slices.ContainsFunc(items, func(m model.OfficialCatalogModel) bool { return len(m.Roles) != 0 })
	var result []model.OfficialCatalogModel
	for _, m := range items {
		if m.IsDeprecated || (hasRoles && (!m.IsRecommended || !slices.Contains(m.Roles, "agent"))) {
			continue
		}
		result = append(result, m)
	}
	order := func(m model.OfficialCatalogModel) int64 {
		if m.AgentSortOrder == nil {
			return math.MaxInt64
		}
		return *m.AgentSortOrder
	}
	slices.SortStableFunc(result, func(a, b model.OfficialCatalogModel) int {
		return cmp.Or(cmp.Compare(order(a), order(b)), strings.Compare(a.CatalogModelID, b.CatalogModelID))
	})
	return groupVariants(result)
}

// 保持首个家族出现顺序，同一族中的档位按设置页的展示顺序排序。仅拆分受控档位，
// 保留 Preview 等属于模型身份的括号文本，避免改变新建角色规则的默认目标。
func groupVariants(items []model.OfficialCatalogModel) []model.OfficialCatalogModel {
	levels := map[string]int{
		"x-high": 0, "xhigh": 0, "extra": 0, "extra high": 0, "high": 1, "medium": 2, "mid": 2,
		"low": 3, "extra low": 4, "minimal": 4, "thinking": 5, "max": 6, "tiered": 7, "standard": 7,
		"direct": 7, "adaptive": 7, "auto": 7, "default": 7, "off": 8, "disabled": 8,
	}
	type variant struct {
		group, level, index int
	}
	groups := make(map[[3]string]int)
	ordered := make([]variant, 0, len(items))
	for i, item := range items {
		name := cmp.Or(strings.TrimSpace(item.DisplayName), item.CatalogModelID)
		base, suffix := model.SplitModelName(name)
		level, ok := levels[strings.ToLower(strings.Join(strings.Fields(suffix), " "))]
		if !ok {
			base, level = name, 7
			if item.SupportsReasoning {
				level = 5
			}
		}
		vendor := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(item.ProviderVendor)), "model_provider_")
		key := [3]string{base, vendor, modelFamily(item)}
		if _, found := groups[key]; !found {
			groups[key] = len(groups)
		}
		ordered = append(ordered, variant{groups[key], level, i})
	}
	slices.SortStableFunc(ordered, func(a, b variant) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.level, b.level))
	})
	out := make([]model.OfficialCatalogModel, 0, len(items))
	for _, item := range ordered {
		out = append(out, items[item.index])
	}
	return out
}

func modelFamily(m model.OfficialCatalogModel) string {
	for _, id := range []string{m.CanonicalModelID, m.ProviderModelID, m.CatalogModelID, m.RuntimeModelID} {
		id = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "models/")
		id, _, _ = strings.Cut(id, "[")
		if id == "" || strings.HasPrefix(id, "model_placeholder_") || model.IsShortPlaceholderModelID(id) {
			continue
		}
		if _, suffix, found := strings.Cut(id, "/models/"); found {
			id = suffix
		}
		parts := strings.FieldsFunc(id, func(r rune) bool { return strings.ContainsRune("-_/. ", r) })
		if len(parts) > 0 {
			return parts[0]
		}
	}
	return ""
}

func (e *editor) routeOptions(cfg model.AppConfig, official []model.OfficialCatalogModel) options {
	var result options
	disabled := make(map[string]bool, len(cfg.DisabledOfficialCatalogModelIDs))
	for _, id := range cfg.DisabledOfficialCatalogModelIDs {
		disabled[id] = true
	}
	source := e.T("modelsOfficialDefault")
	for _, m := range agentModels(official) {
		id := strings.TrimSpace(m.CatalogModelID)
		if id != "" && !disabled[id] {
			result.addSource(id, source, cmp.Or(strings.TrimSpace(m.DisplayName), id))
		}
	}
	providers := make(map[string]string)
	for _, provider := range cfg.Providers {
		if provider.Enabled {
			name := e.T("settingsSubagentSourceCustom")
			if !e.Private {
				name = cmp.Or(strings.TrimSpace(provider.Name), name)
			}
			providers[provider.ID] = name
		}
	}
	variants := make(map[string][]model.ModelRouteVariant)
	for _, v := range cfg.ModelRouteVariants {
		if v.Enabled && v.Kind != model.ModelVariantTiered && v.BindingID != nil && strings.TrimSpace(v.CatalogModelID) != "" {
			variants[*v.BindingID] = append(variants[*v.BindingID], v)
		}
	}
	for _, b := range cfg.ProviderModelBindings {
		name, enabled := providers[b.ProviderConfigID]
		if !enabled || !b.Enabled {
			continue
		}
		for _, v := range variants[b.BindingID] {
			id := strings.TrimSpace(v.CatalogModelID)
			label := cmp.Or(strings.TrimSpace(v.DisplayName), strings.TrimSpace(b.DisplayName), id)
			if e.Private {
				label = id
			}
			result.addSource(id, name, e.Mask(label))
		}
	}
	return result
}

func (e *editor) titleOptions(items []model.TitleModelOption) options {
	var result options
	for _, opt := range items {
		if id := strings.TrimSpace(opt.ID); opt.IsDefault && id != "" {
			// 空值跟随轻量模型，固定到同一个 ID 是另一项选择。
			result.add("", e.T("composerHudOptimizeModelDefault", "model", e.Mask(id)))
			break
		}
	}
	for _, opt := range items {
		id := strings.TrimSpace(opt.ID)
		if id == "" {
			continue
		}
		label := id
		if opt.GroupName == "BYOK" {
			if name := strings.TrimSpace(opt.DisplayName); !e.Private && name != "" && name != id {
				label = name + " (" + id + ")"
			}
			label = "[BYOK] " + label
		}
		result.add(id, e.Mask(label))
	}
	return result
}

func (e *editor) modelPicker(label, current, empty string, choices options, width float32, choose func(string)) {
	selected := ui.NewSignal(current)
	name := func(id string) string {
		return cmp.Or(choices.labels[id], e.Mask(id), empty)
	}
	icon := "bot"
	if label == e.T("settingsAiTitleModel") {
		icon = "sparkles"
	}
	invalid := current != "" && choices.labels[current] == ""
	menuWidth := float32(280)
	if width == 216 {
		menuWidth = 240
	}
	picker(selected, label, icon, choices.ids, name, choices.sources, menuWidth, 300).Style(s.Width(width), s.MinWidth(140),
		s.When(width == 216, s.Height(28)), s.When(invalid, s.BorderColor(s.Palette.Danger), s.TextColor(s.Palette.Danger))).
		Disabled(func() bool { return len(choices.ids) == 0 || e.locked() || e.modelsLoading.Get() }).
		OnChange(func() { choose(selected.Peek()) })
}
