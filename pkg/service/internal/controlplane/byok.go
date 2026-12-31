package controlplane

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	defaultBYOKConnectTimeoutMs    = 30_000
	defaultBYOKRequestTimeoutMs    = 600_000
	defaultBYOKStreamIdleTimeoutMs = 600_000
	defaultBYOKMaxRetries          = 2
	defaultBYOKAutoFetchLimit      = 5
	maxBYOKAutoFetchLimit          = 20
	maxBYOKTestModels              = 3
)

// BYOK 只接入目录、凭据检查、连接测试和带快照校验的保存能力。
type BYOK struct {
	Config                       *store.ConfigStore
	FetchProviderModels          func(provider model.Provider) model.ProviderModelCatalogResult
	InspectGoogleCredentialsFile func(path string) (*model.GoogleCredentialsFileInfo, error)
	TestModelConnection          func(req model.TestModelRequest) (*model.TestModelResult, error)
	SaveModelIfCurrent           func(model.ProviderProtocol, model.ProviderModelBinding, model.ProviderModelBinding) error
	SaveProviderIfCurrent        func(model.Provider, []model.ProviderModelBinding, *model.Provider, []model.ProviderModelBinding) error
}

// QuickUpsertBYOKProvider 为外部 AI 提供一键添加/更新 BYOK 服务商与模型的复合能力。
// 拉取目录期间可能有其他入口编辑同组模型，提交时核对读取到的服务商及绑定。
func QuickUpsertBYOKProvider(s *BYOK, req model.ControlBYOKUpsertRequest) (*model.ControlBYOKUpsertResult, error) {
	if s == nil || s.Config == nil {
		return nil, fmt.Errorf("配置存储未初始化")
	}
	cfg := s.Config.Get()
	existingProvider, isUpdate := findExistingBYOKProvider(cfg.Providers, req)
	provider, err := buildControlBYOKProvider(s, existingProvider, isUpdate, req)
	if err != nil {
		return nil, err
	}

	var before *model.Provider
	var existingBindings []model.ProviderModelBinding
	if isUpdate {
		before = &existingProvider
		for _, b := range cfg.ProviderModelBindings {
			if b.ProviderConfigID == provider.ID {
				existingBindings = append(existingBindings, b)
			}
		}
	}

	discoveredByID, fetchedCount, fetchWarning := discoverBYOKCatalogIfNeeded(s, provider, req)
	bindings, err := buildControlBYOKBindings(provider, existingBindings, discoveredByID, req)
	if err != nil {
		return nil, err
	}
	if err := s.SaveProviderIfCurrent(provider, bindings, before, existingBindings); err != nil {
		return nil, err
	}

	testResults := runQuickBYOKConnectionTests(s, provider.ID, req)
	summary := lookupControlBYOKProviderSummary(s, provider.ID)
	return &model.ControlBYOKUpsertResult{
		Created:            !isUpdate,
		Provider:           summary,
		FetchedModelCount:  fetchedCount,
		FetchWarning:       fetchWarning,
		TestResults:        testResults,
		NeedsClientRefresh: len(summary.Models) > 0,
	}, nil
}

func findExistingBYOKProvider(providers []model.Provider, req model.ControlBYOKUpsertRequest) (model.Provider, bool) {
	targetID := strings.TrimSpace(req.ProviderID)
	targetName := strings.TrimSpace(req.Name)
	for _, p := range providers {
		if targetID != "" && p.ID == targetID {
			return p, true
		}
	}
	if targetID == "" && targetName != "" {
		for _, p := range providers {
			if strings.EqualFold(strings.TrimSpace(p.Name), targetName) {
				return p, true
			}
		}
	}
	return model.Provider{}, false
}

func buildControlBYOKProvider(
	s *BYOK,
	existing model.Provider,
	isUpdate bool,
	req model.ControlBYOKUpsertRequest,
) (model.Provider, error) {
	var preset model.ProviderPresetTemplate
	hasPreset := false
	if strings.TrimSpace(req.PresetID) != "" {
		p, ok := model.FindProviderPreset(req.PresetID)
		if !ok {
			return model.Provider{}, fmt.Errorf("未找到服务商预设 %q，请先运行 studioctl byok presets 查看可用预设", req.PresetID)
		}
		preset = p
		hasPreset = true
	}

	provider := existing
	if !isUpdate {
		id := strings.TrimSpace(req.ProviderID)
		if id == "" {
			id = fmt.Sprintf("p_%x", time.Now().UnixNano())
		}
		provider = model.Provider{
			ID:                  id,
			ConnectTimeoutMs:    defaultBYOKConnectTimeoutMs,
			RequestTimeoutMs:    defaultBYOKRequestTimeoutMs,
			StreamIdleTimeoutMs: defaultBYOKStreamIdleTimeoutMs,
			MaxRetries:          defaultBYOKMaxRetries,
			RetryDelayMs:        1000,
			Enabled:             true,
		}
	}

	if hasPreset {
		if provider.Protocol == "" {
			provider.Protocol = preset.Protocol
		}
		if provider.BaseURL == "" {
			provider.BaseURL = preset.DefaultBaseURL
		}
		if provider.Name == "" {
			provider.Name = preset.Name
		}
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		provider.Name = name
	}
	if proto := strings.TrimSpace(req.Protocol); proto != "" {
		provider.Protocol = proto
	}
	if baseURL := strings.TrimSpace(req.BaseURL); baseURL != "" {
		provider.BaseURL = strings.TrimRight(baseURL, "/")
	}
	if err := applyControlProviderOptions(&provider, req); err != nil {
		return model.Provider{}, err
	}
	if err := validateControlProviderProtocol(provider.Protocol); err != nil {
		return model.Provider{}, err
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		return model.Provider{}, fmt.Errorf("缺少服务商接口地址 base_url（请指定 preset 或 --base-url）")
	}
	if strings.TrimSpace(provider.Name) == "" {
		provider.Name = provider.ID
	}

	if apiKey := strings.TrimSpace(req.APIKey); apiKey != "" {
		provider.APIKey = &apiKey
	}
	if req.ClearCredentialsFile && strings.TrimSpace(req.CredentialsFile) != "" {
		return model.Provider{}, fmt.Errorf("不能同时设置和清除 credentials_file")
	}
	if req.ClearCredentialsFile {
		provider.CredentialsFile = nil
	} else if credFile := strings.TrimSpace(req.CredentialsFile); credFile != "" {
		info, err := s.InspectGoogleCredentialsFile(credFile)
		if err != nil {
			return model.Provider{}, fmt.Errorf("校验 Google 服务账号凭据文件失败: %w", err)
		}
		provider.CredentialsFile = &info.Path
		if strings.TrimSpace(req.GCPProjectID) == "" && info.ProjectID != "" {
			pid := info.ProjectID
			provider.GCPProjectID = &pid
		}
	}
	if pid := strings.TrimSpace(req.GCPProjectID); pid != "" {
		provider.GCPProjectID = &pid
	}
	if loc := strings.TrimSpace(req.GCPLocation); loc != "" {
		provider.GCPLocation = &loc
	}
	return provider, nil
}

func validateControlProviderProtocol(protocol string) error {
	switch protocol {
	case model.ProtocolOpenAIChatCompletions,
		model.ProtocolAnthropicMessages,
		model.ProtocolGeminiGenerateContent,
		model.ProtocolOpenAIResponses:
		return nil
	default:
		return fmt.Errorf("不支持的协议 %q，仅支持 openai_chat_completions / openai_responses / anthropic_messages / gemini_generate_content", protocol)
	}
}

func discoverBYOKCatalogIfNeeded(
	s *BYOK,
	provider model.Provider,
	req model.ControlBYOKUpsertRequest,
) (map[string]model.DiscoveredModelInfo, int, string) {
	if !req.AutoFetch && len(req.Models) == 0 {
		return nil, 0, ""
	}
	// 当请求 auto_fetch 或显式传入模型且希望自动补齐上下文窗口元数据时尝试拉取目录；失败不阻断显式模型保存。
	res := s.FetchProviderModels(provider)
	if res.ErrorMessage != "" {
		return nil, 0, "未能拉取上游模型目录，请核对地址和授权"
	}
	byID := make(map[string]model.DiscoveredModelInfo, len(res.Models))
	for _, m := range res.Models {
		if id := strings.TrimSpace(m.ID); id != "" {
			byID[id] = m
		}
	}
	return byID, len(byID), ""
}

func buildControlBYOKBindings(
	provider model.Provider,
	existing []model.ProviderModelBinding,
	discovered map[string]model.DiscoveredModelInfo,
	req model.ControlBYOKUpsertRequest,
) ([]model.ProviderModelBinding, error) {
	existingByModelID := make(map[string]model.ProviderModelBinding, len(existing))
	for _, b := range existing {
		existingByModelID[b.ProviderModelID] = b
	}

	inputs := slices.Clone(req.Models)
	if len(inputs) == 0 && req.AutoFetch {
		inputs = selectAutoFetchedModels(discovered, req.ModelFilter, req.AutoFetchLimit)
		if len(inputs) == 0 {
			return nil, fmt.Errorf("未能从服务商拉取到匹配的模型，请改用 --models 手动指定模型 ID")
		}
	}

	var result []model.ProviderModelBinding
	if !req.ReplaceModels {
		result = append(result, existing...)
	}

	for _, item := range inputs {
		modelID := strings.TrimSpace(item.ID)
		if modelID == "" {
			continue
		}
		var discPtr *model.DiscoveredModelInfo
		if disc, ok := discovered[modelID]; ok {
			d := disc
			discPtr = &d
		}
		binding, err := buildSingleBYOKBinding(provider, existingByModelID[modelID], discPtr, item)
		if err != nil {
			return nil, fmt.Errorf("模型 %q 参数无效，%w", SanitizeControlModelLabel(modelID, provider), err)
		}
		if idx := slices.IndexFunc(result, func(b model.ProviderModelBinding) bool {
			return b.ProviderModelID == modelID
		}); idx >= 0 {
			result[idx] = binding
		} else {
			result = append(result, binding)
		}
	}
	return result, nil
}

func selectAutoFetchedModels(
	discovered map[string]model.DiscoveredModelInfo,
	filter string,
	limit int,
) []model.ControlBYOKModelInput {
	if limit <= 0 {
		limit = defaultBYOKAutoFetchLimit
	}
	if limit > maxBYOKAutoFetchLimit {
		limit = maxBYOKAutoFetchLimit
	}
	needle := strings.ToLower(strings.TrimSpace(filter))
	ids := make([]string, 0, len(discovered))
	for id := range discovered {
		if needle != "" && !strings.Contains(strings.ToLower(id), needle) {
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	out := make([]model.ControlBYOKModelInput, 0, len(ids))
	for _, id := range ids {
		out = append(out, model.ControlBYOKModelInput{ID: id})
	}
	return out
}

func buildSingleBYOKBinding(
	provider model.Provider,
	prev model.ProviderModelBinding,
	disc *model.DiscoveredModelInfo,
	input model.ControlBYOKModelInput,
) (model.ProviderModelBinding, error) {
	binding := prev
	if binding.BindingID == "" {
		binding.BindingID = "b_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	}
	binding.ProviderConfigID = provider.ID
	binding.ProviderModelID = strings.TrimSpace(input.ID)
	binding.Source = "byok"
	if binding.IdentityResolution.Status == "" {
		binding.IdentityResolution = model.IdentityResolution{
			Status:     "resolved",
			Source:     "user_configured",
			Confidence: "exact",
		}
	}
	if vendor := strings.TrimSpace(input.Vendor); vendor != "" {
		binding.ProviderVendor = vendor
	} else if binding.ProviderVendor == "" {
		if disc != nil && strings.TrimSpace(disc.Vendor) != "" {
			binding.ProviderVendor = strings.TrimSpace(disc.Vendor)
		} else {
			binding.ProviderVendor = provider.Name
		}
	}
	if name := strings.TrimSpace(input.DisplayName); name != "" {
		binding.DisplayName = name
	} else if binding.DisplayName == "" {
		if disc != nil && strings.TrimSpace(disc.DisplayName) != "" {
			binding.DisplayName = strings.TrimSpace(disc.DisplayName)
		} else {
			binding.DisplayName = binding.ProviderModelID
		}
	}
	if len(binding.Capabilities.Roles) == 0 {
		binding.Capabilities.Roles = []model.ModelRole{model.ModelRoleAgent}
	}
	if err := applyBYOKCapabilitiesAndLimits(&binding, provider.Protocol, disc, input); err != nil {
		return model.ProviderModelBinding{}, err
	}
	if input.Enabled != nil {
		binding.Enabled = *input.Enabled
	} else if prev.BindingID == "" {
		binding.Enabled = true
	}
	return binding, nil
}

func applyBYOKCapabilitiesAndLimits(
	binding *model.ProviderModelBinding,
	protocol model.ProviderProtocol,
	disc *model.DiscoveredModelInfo,
	input model.ControlBYOKModelInput,
) error {
	if disc != nil {
		// 重启后辅助模型选择依赖绑定，保存服务商明确声明的输入与输出限制。
		binding.Capabilities.RestoreVisionTextInput(model.ContainsTrimmedFold(disc.InputModalities, "text"))
		if len(binding.Capabilities.InputModalities) == 0 {
			binding.Capabilities.InputModalities = slices.Clone(disc.InputModalities)
		}
		if len(binding.Capabilities.OutputModalities) == 0 {
			binding.Capabilities.OutputModalities = slices.Clone(disc.OutputModalities)
		}
		if disc.SupportsTools != nil {
			binding.Capabilities.Tools = *disc.SupportsTools
		} else if binding.BindingID != "" {
			binding.Capabilities.Tools = true
		}
		if disc.SupportsVision != nil && *disc.SupportsVision {
			setBindingVision(&binding.Capabilities, true)
		}
		if disc.SupportsReasoning != nil {
			supported := *disc.SupportsReasoning
			binding.Capabilities.Reasoning.Supported = &supported
		}
		if disc.ContextWindow != nil && *disc.ContextWindow > 0 && binding.TokenLimits.ContextWindow == nil {
			v := int64(*disc.ContextWindow)
			binding.TokenLimits.ContextWindow = &v
			binding.TokenLimits.ContextWindowSource = model.TokenLimitSourceCatalog
		}
		if disc.OutputTokenLimit != nil && *disc.OutputTokenLimit > 0 && binding.TokenLimits.OutputTokenLimit == nil {
			v := int64(*disc.OutputTokenLimit)
			binding.TokenLimits.OutputTokenLimit = &v
			binding.TokenLimits.OutputTokenLimitSource = model.TokenLimitSourceCatalog
		}
	} else if !binding.Capabilities.Tools {
		binding.Capabilities.Tools = true
	}

	if input.Tools != nil {
		binding.Capabilities.Tools = *input.Tools
	}
	if input.Vision != nil {
		setBindingVision(&binding.Capabilities, *input.Vision)
	}
	if input.Reasoning != nil {
		supported := *input.Reasoning
		binding.Capabilities.Reasoning.Supported = &supported
		if !supported {
			binding.Capabilities.Reasoning.Levels = nil
			binding.Capabilities.Reasoning.ThinkingBudget = nil
			binding.Capabilities.Reasoning.MinThinkingBudget = nil
		}
	}
	if input.ThinkingBudget != nil {
		if *input.ThinkingBudget <= 0 {
			binding.Capabilities.Reasoning.ThinkingBudget = nil
		} else {
			binding.Capabilities.Reasoning.ThinkingBudget = new(*input.ThinkingBudget)
		}
	}
	if input.MinThinkingBudget != nil {
		if *input.MinThinkingBudget <= 0 {
			binding.Capabilities.Reasoning.MinThinkingBudget = nil
		} else {
			binding.Capabilities.Reasoning.MinThinkingBudget = new(*input.MinThinkingBudget)
		}
	}
	if input.ShowFast != nil {
		binding.ShowFast = *input.ShowFast && binding.CanOfferFast(protocol)
	}
	if input.ContextWindow != nil && *input.ContextWindow > 0 {
		v := *input.ContextWindow
		binding.TokenLimits.ContextWindow = &v
		binding.TokenLimits.InputTokenLimit = &v
		binding.TokenLimits.ContextWindowSource = model.TokenLimitSourceConfigured
		binding.TokenLimits.InputTokenLimitSource = model.TokenLimitSourceConfigured
	}
	if input.OutputLimit != nil && *input.OutputLimit > 0 {
		v := *input.OutputLimit
		binding.TokenLimits.OutputTokenLimit = &v
		binding.TokenLimits.OutputTokenLimitSource = model.TokenLimitSourceConfigured
	}
	// 显式上限优先于目录值，预算校验必须使用最终上限。
	if len(input.ReasoningLevels) > 0 {
		if err := applyReasoningLevels(binding, protocol, input.ReasoningLevels); err != nil {
			return fmt.Errorf("reasoning_levels %w", err)
		}
	}
	if input.AutoReasoning != nil {
		if err := applyAutoReasoningMapping(binding, protocol, *input.AutoReasoning); err != nil {
			return fmt.Errorf("auto_reasoning %w", err)
		}
	}
	return nil
}

func runQuickBYOKConnectionTests(
	s *BYOK,
	providerID string,
	req model.ControlBYOKUpsertRequest,
) []model.ModelTestResult {
	if !req.TestConnection {
		return nil
	}
	cfg := s.Config.ReadOnlySnapshot()
	var bindingIDs []string
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == providerID && b.Enabled {
			bindingIDs = append(bindingIDs, b.BindingID)
			if len(bindingIDs) >= maxBYOKTestModels {
				break
			}
		}
	}
	if len(bindingIDs) == 0 {
		res, err := s.TestModelConnection(model.TestModelRequest{ModelID: providerID})
		if err != nil {
			res = nil
		}
		return []model.ModelTestResult{model.ControlModelTestSummary(res, "")}
	}
	out := make([]model.ModelTestResult, 0, len(bindingIDs))
	for _, id := range bindingIDs {
		res, err := s.TestModelConnection(model.TestModelRequest{BindingID: id})
		if err != nil {
			res = nil
		}
		out = append(out, model.ControlModelTestSummary(res, id))
	}
	return out
}

func lookupControlBYOKProviderSummary(s *BYOK, providerID string) model.ControlBYOKProviderSummary {
	for _, item := range BuildControlBYOKProviders(s) {
		if item.ID == providerID {
			return item
		}
	}
	return model.ControlBYOKProviderSummary{ID: providerID, Models: []model.ControlBYOKModelSummary{}}
}
