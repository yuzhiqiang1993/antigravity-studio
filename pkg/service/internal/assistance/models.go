package assistance

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
)

type modelPurpose uint8

const (
	promptOptimization modelPurpose = iota
	sessionTitle
)

func (s *Service) GetPromptOptimizeModelOptions() []model.TitleModelOption {
	return s.ModelOptions(s.readConfig())
}

func (s *Service) ModelOptions(cfg model.AppConfig) []model.TitleModelOption {
	options, byID := s.officialOptions(cfg)
	if options == nil {
		return []model.TitleModelOption{}
	}
	return append(options, s.byokOptions(cfg, byID)...)
}

func (s *Service) officialOptions(cfg model.AppConfig) ([]model.TitleModelOption, map[string]model.TitleModelOption) {
	options := []model.TitleModelOption{}
	byID := map[string]model.TitleModelOption{}
	if s == nil {
		return nil, byID
	}
	var quotas map[string]model.AccountQuotaSnapshot
	if s.Accounts != nil {
		quotas = s.Accounts.GetQuotas()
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
	snap := s.catalogSnapshot()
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
	for _, role := range defaultRoles() {
		for i := range options {
			if slices.Contains(snap.RoleModelIDs[role], options[i].ID) {
				options[i].IsDefault = true
				break markDefault
			}
		}
	}
	return options, byID
}

func (s *Service) byokOptions(cfg model.AppConfig, officialByID map[string]model.TitleModelOption) []model.TitleModelOption {
	options := []model.TitleModelOption{}
	byID := maps.Clone(officialByID)
	if byID == nil {
		byID = map[string]model.TitleModelOption{}
	}
	// 与本地 /v1/models 一样只公布具体变体的 catalog key。再用代理校验这个确切 ID，
	// 避免同名 alias 被前面的变体截走；可直连的官方选项优先占用同名 ID。
	occupied := s.Catalog.Probe.OfficialRuntimeModelIDs()
	listed := make(map[string]map[string]providers.ListedModel)
	for _, v := range cfg.ModelRouteVariants {
		id := model.CatalogKey(v)
		if _, exists := byID[id]; exists || id == "" || !v.Enabled || v.Kind == model.ModelVariantTiered {
			continue
		}
		route, ok := byok.ResolveBYOKRouteWithIntent(cfg, id, false, occupied)
		if !ok || route.VariantID != v.VariantID {
			continue
		}
		if _, checked := listed[route.Provider.ID]; !checked {
			listed[route.Provider.ID] = s.Listings.Models(route.Provider)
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
	route *byok.BYOKRoute,
	listed map[string]providers.ListedModel,
) (model.TitleModelOption, bool) {
	if route == nil || route.Variant == nil || !route.Variant.Enabled || route.Variant.Fast || route.Variant.Kind == model.ModelVariantTiered {
		return model.TitleModelOption{}, false
	}
	reported, found := listed[route.ProviderModelID]
	if !found || reported.RejectsText() {
		return model.TitleModelOption{}, false
	}
	if _, err := byok.BuildUpstreamURL(route.Provider, route.ProviderModelID, false); err != nil {
		return model.TitleModelOption{}, false
	}
	caps := route.Binding.Capabilities
	if len(caps.OutputModalities) == 0 && reported.ReportsTextOutput() {
		// 明确的文本输出优先于旧绑定缺元数据时的名称猜测，但不能放宽绑定自身的限制。
		caps.OutputModalities = []string{"text"}
	}
	if !optimizeTextCapabilities(caps.Roles, caps.InputModalities, caps.OutputModalities, id, route.ProviderModelID, route.DisplayName, route.CanonicalModelID) {
		return model.TitleModelOption{}, false
	}
	return model.TitleModelOption{ID: id, DisplayName: route.ProviderModelID, GroupName: "BYOK"}, true
}

func (s *Service) byokOption(cfg model.AppConfig, id string) (model.TitleModelOption, bool, error) {
	if s == nil {
		return model.TitleModelOption{}, false, nil
	}
	route, ok := byok.ResolveBYOKRouteWithIntent(cfg, id, false, s.Catalog.Probe.OfficialRuntimeModelIDs())
	if !ok || route.Variant == nil || model.CatalogKey(*route.Variant) != id {
		return model.TitleModelOption{}, false, nil
	}
	listed := s.Listings.Models(route.Provider)
	if _, found := listed[route.ProviderModelID]; !found {
		return model.TitleModelOption{}, false, fmt.Errorf(model.LocalizedText(cfg.Language,
			"当前服务商列表中没有所选自定义模型 %q，请在「模型」页打开服务商 %q 并重新获取模型列表；若仍未列出，请改选其他模型",
			"The selected BYOK model %q is not in the current provider list. Open provider %q in Models and fetch the model list again; if it is still missing, select another model"),
			id, model.FirstNonEmptyTrimmed(route.Provider.Name, route.Provider.ID))
	}
	opt, valid := evaluateBYOKAuxiliaryRoute(id, route, listed)
	return opt, valid, nil
}

func (s *Service) SelectTitle(cfg model.AppConfig, id string) (model.TitleModelOption, error) {
	return s.selectModel(cfg, id, sessionTitle)
}

func (s *Service) SelectPrompt(cfg model.AppConfig, id string) (model.TitleModelOption, error) {
	return s.selectModel(cfg, id, promptOptimization)
}

func (s *Service) selectModel(cfg model.AppConfig, id string, purpose modelPurpose) (model.TitleModelOption, error) {
	id = strings.TrimSpace(id)
	officialOpts, officialByID := s.officialOptions(cfg)
	if id == "" {
		for _, opt := range officialOpts {
			if opt.IsDefault {
				return opt, nil
			}
		}
		if purpose == sessionTitle {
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
	if opt, ok, unlistedErr := s.byokOption(cfg, id); unlistedErr != nil {
		return model.TitleModelOption{}, unlistedErr
	} else if ok {
		return opt, nil
	}
	if purpose == sessionTitle {
		return model.TitleModelOption{}, fmt.Errorf(model.LocalizedText(cfg.Language,
			"所选会话标题提炼模型 %q 已不可用，请重新选择",
			"The selected session title model %q is no longer available; select another model"), id)
	}
	return model.TitleModelOption{}, fmt.Errorf(model.LocalizedText(cfg.Language,
		"所选提示词优化模型 %q 已不可用，请重新选择",
		"The selected optimization model %q is no longer available; select another model"), id)
}

func (s *Service) catalogSnapshot() model.OfficialCatalogSnapshot {
	if s.Catalog.Probe != nil {
		snap, identities := s.Catalog.Probe.ReadOnlySnapshot()
		if len(snap.Models) > 0 {
			snap.Models = identities // 包含隐藏条目，旧快照不得将其恢复为可选模型。
			return snap
		}
	}
	if cached, ok := s.Catalog.ReadCache(); ok {
		snap, _ := catalog.ParseCatalogSnapshot(cached.Body)
		snap.Models = catalog.ParseCatalogIdentityModels(cached.Body)
		if cached.Source == s.Catalog.Source() {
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
	if methods != nil && !model.ContainsTrimmedFold(methods, "generateContent", "streamGenerateContent") {
		return false
	}
	return optimizeTextCapabilities(m.Roles, optimizeCatalogStrings(m.RawExtra, "inputModalities", "input_modalities"), optimizeCatalogStrings(m.RawExtra, "outputModalities", "output_modalities"), m.CatalogModelID, m.DisplayName, m.ProviderModelID, m.RuntimeModelID, m.CanonicalModelID)
}

// 按轻量文本用途选取，而不是按型号名字或版本号猜测延迟。
func defaultRoles() []string { return []string{"commit_message", "mquery", "command", "web_search"} }

func optimizeTextCapabilities(roles, inputs, outputs []string, names ...string) bool {
	if len(roles) > 0 && !model.ContainsTrimmedFold(roles, "agent", "chat", "completion") && !model.ContainsTrimmedFold(roles, defaultRoles()...) {
		return false
	}
	if len(inputs) > 0 && !model.ContainsTrimmedFold(inputs, "text") {
		return false
	}
	if len(outputs) > 0 {
		return model.ContainsTrimmedFold(outputs, "text")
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

// AdviceModelID 动态选取网络诊断 AI 建议使用的模型（复用共享辅助模型目录），无可用模型时返回空串。
func (s *Service) AdviceModelID(preferred string) string {
	if cleaned := strings.TrimSpace(preferred); cleaned != "" {
		return cleaned
	}
	if s != nil {
		options := s.GetPromptOptimizeModelOptions()
		for _, opt := range options {
			if opt.IsDefault && opt.ID != "" {
				return opt.ID
			}
		}
		if len(options) > 0 && options[0].ID != "" {
			return options[0].ID
		}
	}
	if s != nil && s.Config != nil {
		snap := s.Config.ReadOnlySnapshot()
		if snap == nil {
			return ""
		}
		cfg := *snap
		for _, variant := range cfg.ModelRouteVariants {
			if !variant.Enabled || variant.Fast {
				continue
			}
			if key := strings.TrimSpace(model.CatalogKey(variant)); key != "" {
				return key
			}
			if runtimeID := strings.TrimSpace(variant.RuntimeModelID); runtimeID != "" {
				return runtimeID
			}
		}
		for _, binding := range cfg.ProviderModelBindings {
			if binding.Enabled && strings.TrimSpace(binding.ProviderModelID) != "" {
				return strings.TrimSpace(binding.ProviderModelID)
			}
		}
	}
	return ""
}

func isPlaceholderOrInternalTitleID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	if lower == "" || strings.HasPrefix(lower, "model_placeholder_") ||
		strings.HasPrefix(lower, "tab_") || strings.HasPrefix(lower, "chat_") ||
		strings.HasPrefix(lower, "byok-") || strings.HasSuffix(lower, "-trial") {
		return true
	}
	return model.IsShortPlaceholderModelID(lower)
}
