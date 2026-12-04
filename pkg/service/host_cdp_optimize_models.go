package service

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

type auxiliaryModelPurpose uint8

const (
	auxiliaryPurposePromptOptimize auxiliaryModelPurpose = iota
	auxiliaryPurposeSessionTitle
)

// GetPromptOptimizeModelOptions 返回已报告的官方文本生成模型及可路由的 BYOK 目录项，不发起探测。
func (s *StudioService) GetPromptOptimizeModelOptions() []model.TitleModelOption {
	return auxiliaryModelOptionsFromConfig(s)
}

func auxiliaryModelOptionsFromConfig(s *StudioService) []model.TitleModelOption {
	var cfg model.AppConfig
	if s != nil && s.configStore != nil {
		cfg = s.configStore.Get()
	}
	return auxiliaryModelOptions(s, cfg)
}

func promptOptimizeModelOptions(s *StudioService, cfg model.AppConfig) []model.TitleModelOption {
	return auxiliaryModelOptions(s, cfg)
}

func auxiliaryModelOptions(s *StudioService, cfg model.AppConfig) []model.TitleModelOption {
	options, byID := officialAuxiliaryModelOptions(s, cfg)
	if options == nil {
		return []model.TitleModelOption{}
	}
	return append(options, byokAuxiliaryModelOptions(s, cfg, byID)...)
}

func officialAuxiliaryModelOptions(s *StudioService, cfg model.AppConfig) ([]model.TitleModelOption, map[string]model.TitleModelOption) {
	options := []model.TitleModelOption{}
	byID := map[string]model.TitleModelOption{}
	if s == nil {
		return nil, byID
	}
	var quotas map[string]model.AccountQuotaSnapshot
	if s.accountStore != nil {
		quotas = s.accountStore.GetQuotas()
	}
	// 一个账号的禁用/耗尽不是全局否决；只有各有效快照均报告不可用时才隐藏。
	quotaAvailable := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(quotas)) {
		snap := quotas[key]
		if snap.IsError || snap.IsForbidden {
			continue
		}
		for _, q := range snap.Models {
			id := model.NormalizeModelID(q.ID)
			ok := !q.Disabled && !q.IsDeprecated && !q.IsInternal && !q.IsExhausted
			quotaAvailable[id] = quotaAvailable[id] || ok
			if _, seen := byID[id]; ok && !seen && optimizeOfficialID(id) && !model.HasNonTextTitleModality(id, q.DisplayName, q.RuntimeModelID) {
				byID[id] = officialOptimizeOption(id, q.DisplayName)
			}
		}
	}

	// 目录元数据优先，包括隐藏项：旧额度快照不能重新引入已废弃、非生成或内部模型。
	snap := optimizeCatalogSnapshot(s)
	for _, m := range snap.Models {
		id := model.NormalizeModelID(m.CatalogModelID)
		available, reported := quotaAvailable[id]
		if !reported {
			available = m.QuotaInfo == nil || m.QuotaInfo.RemainingFraction == nil || *m.QuotaInfo.RemainingFraction > 0
		}
		if available && optimizeOfficialID(id) && optimizeCatalogTextModel(m) {
			byID[id] = officialOptimizeOption(id, m.DisplayName)
		} else {
			delete(byID, id)
		}
	}
	for _, r := range snap.Replacements {
		delete(byID, model.NormalizeModelID(r.CatalogModelID))
	}
	for _, id := range cfg.DisabledOfficialCatalogModelIDs {
		delete(byID, model.NormalizeModelID(id))
	}
	for _, opt := range byID {
		options = append(options, opt)
	}
	slices.SortFunc(options, func(a, b model.TitleModelOption) int {
		return strings.Compare(a.ID, b.ID)
	})

	// 只在可用的官方条目里标记一个默认值，同角色按上面的稳定 ID 顺序选择。
markDefault:
	for _, role := range optimizeDefaultRoles {
		for i := range options {
			if slices.Contains(snap.RoleModelIDs[role], options[i].ID) {
				options[i].IsDefault = true
				break markDefault
			}
		}
	}
	return options, byID
}

func byokAuxiliaryModelOptions(s *StudioService, cfg model.AppConfig, officialByID map[string]model.TitleModelOption) []model.TitleModelOption {
	options := []model.TitleModelOption{}
	byID := maps.Clone(officialByID)
	if byID == nil {
		byID = map[string]model.TitleModelOption{}
	}
	// 与本地 /v1/models 一样只公布具体变体的 catalog key。再用代理校验这个确切 ID，
	// 避免同名 alias 被前面的变体截走；可直连的官方选项优先占用同名 ID。
	occupied := officialRuntimeModelIDs(s.catalogProbe)
	listed := make(map[string]map[string]listedModel)
	for _, v := range cfg.ModelRouteVariants {
		id := model.CatalogKey(v)
		if _, exists := byID[id]; exists || id == "" || !v.Enabled || v.Kind == model.ModelVariantTiered {
			continue
		}
		route, ok := proxy.ResolveBYOKRouteWithIntent(cfg, id, false, occupied)
		if !ok || route.VariantID != v.VariantID {
			continue
		}
		if _, checked := listed[route.Provider.ID]; !checked {
			listed[route.Provider.ID] = s.catalogState.listedProviderModels(route.Provider)
		}
		opt, valid := evaluateBYOKAuxiliaryRoute(id, route, listed[route.Provider.ID])
		if !valid {
			continue
		}
		byID[id] = opt
		options = append(options, opt)
	}
	return options
}

func evaluateBYOKAuxiliaryRoute(
	id string,
	route *proxy.BYOKRoute,
	listed map[string]listedModel,
) (model.TitleModelOption, bool) {
	if route == nil || route.Variant == nil || !route.Variant.Enabled || route.Variant.Kind == model.ModelVariantTiered {
		return model.TitleModelOption{}, false
	}
	reported, found := listed[route.ProviderModelID]
	if !found || reported.input == textUnsupported || reported.output == textUnsupported {
		return model.TitleModelOption{}, false
	}
	if _, err := proxy.BuildUpstreamURL(route.Provider, route.ProviderModelID, false); err != nil {
		return model.TitleModelOption{}, false
	}
	caps := route.Binding.Capabilities
	if len(caps.OutputModalities) == 0 && reported.output == textSupported {
		// 明确的文本输出优先于旧绑定缺元数据时的名称猜测，但不能放宽绑定自身的限制。
		caps.OutputModalities = []string{"text"}
	}
	if !optimizeTextCapabilities(caps.Roles, caps.InputModalities, caps.OutputModalities, id, route.ProviderModelID, route.DisplayName, route.CanonicalModelID) {
		return model.TitleModelOption{}, false
	}
	return model.TitleModelOption{ID: id, DisplayName: route.ProviderModelID, GroupName: "BYOK"}, true
}

func resolveSingleBYOKAuxiliaryOption(s *StudioService, cfg model.AppConfig, id string) (model.TitleModelOption, bool, error) {
	if s == nil {
		return model.TitleModelOption{}, false, nil
	}
	route, ok := proxy.ResolveBYOKRouteWithIntent(cfg, id, false, officialRuntimeModelIDs(s.catalogProbe))
	if !ok || route.Variant == nil || model.CatalogKey(*route.Variant) != id {
		return model.TitleModelOption{}, false, nil
	}
	listed := s.catalogState.listedProviderModels(route.Provider)
	if _, found := listed[route.ProviderModelID]; !found {
		return model.TitleModelOption{}, false, fmt.Errorf(model.LocalizedText(cfg.Language,
			"当前供应商清单中没有所选 BYOK 模型 %q，请在模型设置中打开供应商 %q 并重新获取模型列表；若仍未列出，请重新选择模型",
			"The selected BYOK model %q is not in the current provider list. Open provider %q in Models and fetch the model list again; if it is still missing, select another model"),
			id, model.FirstNonEmptyTrimmed(route.Provider.Name, route.Provider.ID))
	}
	opt, valid := evaluateBYOKAuxiliaryRoute(id, route, listed)
	return opt, valid, nil
}

func selectedOptimizeOption(s *StudioService, cfg model.AppConfig, id string) (model.TitleModelOption, error) {
	return selectedAuxiliaryModelOption(s, cfg, id, auxiliaryPurposePromptOptimize)
}

func selectedAuxiliaryModelOption(s *StudioService, cfg model.AppConfig, id string, purpose auxiliaryModelPurpose) (model.TitleModelOption, error) {
	id = strings.TrimSpace(id)
	officialOpts, officialByID := officialAuxiliaryModelOptions(s, cfg)
	if id == "" {
		for _, opt := range officialOpts {
			if opt.IsDefault {
				return opt, nil
			}
		}
		if purpose == auxiliaryPurposeSessionTitle {
			return model.TitleModelOption{}, errors.New(model.LocalizedText(cfg.Language,
				"当前目录没有可用的默认轻量模型，请在设置或修改会话标题弹窗中手动选择会话标题提炼模型",
				"No lightweight default is available; choose a session title model in Settings or the Rename Session dialog"))
		}
		return model.TitleModelOption{}, errors.New(model.LocalizedText(cfg.Language,
			"当前目录没有可用的默认轻量模型，请在客户端界面增强设置中选择提示词优化模型",
			"No lightweight default is available; choose a prompt optimization model in Client UI Enhancements"))
	}
	if opt, ok := officialByID[id]; ok {
		return opt, nil
	}
	if opt, ok, unlistedErr := resolveSingleBYOKAuxiliaryOption(s, cfg, id); unlistedErr != nil {
		return model.TitleModelOption{}, unlistedErr
	} else if ok {
		return opt, nil
	}
	if purpose == auxiliaryPurposeSessionTitle {
		return model.TitleModelOption{}, fmt.Errorf(model.LocalizedText(cfg.Language,
			"所选会话标题提炼模型 %q 已不可用，请重新选择",
			"The selected session title model %q is no longer available; select another model"), id)
	}
	return model.TitleModelOption{}, fmt.Errorf(model.LocalizedText(cfg.Language,
		"所选提示词优化模型 %q 已不可用，请重新选择",
		"The selected optimization model %q is no longer available; select another model"), id)
}

func optimizeCatalogSnapshot(s *StudioService) model.OfficialCatalogSnapshot {
	if s.catalogProbe != nil && s.catalogProbe.HasData() {
		snap := s.catalogProbe.Snapshot()
		snap.Models = s.catalogProbe.IdentityModels() // includes disabled and isInternal
		return snap
	}
	if cached, ok := readOfficialCatalogCache(s); ok {
		snap, _ := catalog.ParseCatalogSnapshot(cached.Body)
		snap.Models = catalog.ParseCatalogIdentityModels(cached.Body)
		if cached.Source == officialCatalogSource(s) {
			return snap
		}
	}
	return model.OfficialCatalogSnapshot{}
}

func officialOptimizeOption(id, display string) model.TitleModelOption {
	display = model.FirstNonEmptyTrimmed(display, id)
	group, variant := model.SplitModelName(display)
	if group == "BYOK" { // GroupName is also the routing discriminator.
		group = "Official"
	}
	return model.TitleModelOption{ID: id, DisplayName: display, GroupName: group, VariantLabel: variant}
}

func optimizeOfficialID(id string) bool {
	lower := strings.ToLower(id)
	if isPlaceholderOrInternalTitleID(lower) || strings.HasPrefix(lower, "internal_") || strings.Contains(lower, "checkpointer") || strings.Contains(lower, "summarizer") {
		return false
	}
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool { return r == '-' || r == '_' || r == '/' }) {
		switch token {
		case "disabled", "tiered", "live", "embeddings", "rerank", "reranker":
			return false
		}
	}
	return true
}

func optimizeCatalogTextModel(m model.OfficialCatalogModel) bool {
	if m.IsDeprecated {
		return false
	}
	for _, key := range []string{"disabled", "isInternal", "is_internal", "isDeprecated", "is_deprecated", "deprecated"} {
		if flag, _ := m.RawExtra[key].(bool); flag {
			return false
		}
	}
	methods := optimizeCatalogStrings(m.RawExtra, "supportedGenerationMethods", "supported_generation_methods")
	if methods != nil && !optimizeContains(methods, "generateContent", "streamGenerateContent") {
		return false
	}
	return optimizeTextCapabilities(m.Roles, optimizeCatalogStrings(m.RawExtra, "inputModalities", "input_modalities"), optimizeCatalogStrings(m.RawExtra, "outputModalities", "output_modalities"), m.CatalogModelID, m.DisplayName, m.ProviderModelID, m.RuntimeModelID, m.CanonicalModelID)
}

// 按轻量文本用途选取，而不是按型号名字或版本号猜测延迟。
var optimizeDefaultRoles = []string{"commit_message", "mquery", "command", "web_search"}

func optimizeTextCapabilities(roles, inputs, outputs []string, names ...string) bool {
	if len(roles) > 0 && !optimizeContains(roles, "agent", "chat", "completion") && !optimizeContains(roles, optimizeDefaultRoles...) {
		return false
	}
	if len(inputs) > 0 && !optimizeContains(inputs, "text") {
		return false
	}
	if len(outputs) > 0 {
		return optimizeContains(outputs, "text")
	}
	// 老目录/绑定可能没有能力字段，此时才用名称识别明显的非文本模型。
	return !model.HasNonTextTitleModality(names...)
}

func optimizeCatalogStrings(raw map[string]any, keys ...string) []string {
	for _, key := range keys {
		switch v := raw[key].(type) {
		case []any: // RawExtra comes from JSON.
			values := make([]string, 0, len(v))
			for _, item := range v {
				if str, ok := item.(string); ok {
					values = append(values, str)
				}
			}
			return values
		case []string:
			return v
		case string:
			return []string{v}
		}
	}
	return nil
}

func optimizeContains(values []string, want ...string) bool {
	for _, v := range values {
		v = strings.TrimSpace(v)
		for _, w := range want {
			if strings.EqualFold(v, w) {
				return true
			}
		}
	}
	return false
}
