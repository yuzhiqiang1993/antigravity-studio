package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func (s *StudioService) loadOfficialCatalogCache() {
	if s.paths == nil || s.catalogProbe == nil {
		return
	}
	if data, err := os.ReadFile(s.paths.OfficialCatalogCacheFile()); err == nil && len(data) > 0 {
		// 禁用名单不参与目录过滤：接口返回的官方模型（含用户已禁用的）都要保留在目录里。
		_ = s.catalogProbe.SetRawCatalog(string(data), nil)
		if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
			reg.LearnFromCatalogModels(s.catalogProbe.IdentityModels())
		}
		s.reconcileCustomRuntimeModelIDs()
	}
}

func (s *StudioService) officialRuntimeModelIDs() map[string]bool {
	if s.catalogProbe == nil {
		return nil
	}
	return s.catalogProbe.OfficialRuntimeModelIDs()
}

func (s *StudioService) reconcileCustomRuntimeModelIDs() {
	if s.configStore == nil {
		return
	}
	officialIDs := s.officialRuntimeModelIDs()
	if len(officialIDs) == 0 {
		return
	}
	snapshot := s.configStore.Get()
	if !model.MigrateCustomRuntimeModelIDs(&snapshot, officialIDs) {
		return
	}
	_, _ = s.updateConfig(func(cfg *model.AppConfig) error {
		model.MigrateCustomRuntimeModelIDs(cfg, officialIDs)
		return nil
	})
}

// providerHTTPClient 返回复用全局出站代理策略的 HTTP 客户端；未注入 Registry 时回退 nil（使用默认客户端）。
func (s *StudioService) providerHTTPClient() *http.Client {
	if s.clientRegistry == nil {
		return nil
	}
	return &http.Client{Transport: s.clientRegistry.GlobalTransport()}
}

// TestProviderModelInline 用「尚未保存」的供应商配置测试单个模型。
//
// 供「添加供应商」向导使用：此时 Provider 还没落库，无法按 ID 查找，
// 因此直接接受内联配置并复用 network.TestProviderModelWithClient 的真实探测。
func (s *StudioService) TestProviderModelInline(provider model.Provider, modelID string) *model.ModelTestResult {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return network.TestProviderModelWithClient(ctx, provider, modelID, s.providerHTTPClient())
}

// FetchProviderModels 探测供应商真实模型列表（只读探测，不写入配置）。
//
// 对齐 CMP `ProviderAdapter.fetchModelCatalog`：按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *StudioService) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return catalog.FetchProviderModelsWithClient(ctx, provider, s.providerHTTPClient())
}

// =========================================================================
// 4. 模型矩阵与 BYOK (Models & BYOK Matrix)
// =========================================================================

// GetModels 汇总官方目录（真实上游拉取）与用户 BYOK 自定义模型矩阵
//
// 官方模型来源：`catalog.Probe` 基于当前有效账号凭据实时拉取的官方 fetchAvailableModels 结果。
// 若尚未拉取过，返回空列表（由前端引导用户点击「同步官方模型」），**绝不返回写死的假卡片**。
func (s *StudioService) GetModels() ([]model.ModelConfig, error) {
	result := make([]model.ModelConfig, 0, 64)

	// 1. 真实官方目录模型
	if s.catalogProbe != nil {
		for _, m := range s.catalogProbe.Models() {
			ctxWindow := int64(0)
			if m.ContextWindow != nil {
				ctxWindow = *m.ContextWindow
			}
			reasoningLevel := "Adaptive"
			if m.ReasoningProfile != nil && m.ReasoningProfile.Level != nil {
				reasoningLevel = *m.ReasoningProfile.Level
			}
			vendor := m.ProviderVendor
			if vendor == "" {
				vendor = m.CatalogAPIProvider
			}
			result = append(result, model.ModelConfig{
				ID:                m.CatalogModelID,
				Name:              m.DisplayName,
				DisplayName:       m.DisplayName,
				Vendor:            vendor,
				Source:            "official",
				Enabled:           !m.IsDeprecated,
				ContextWindow:     ctxWindow,
				ReasoningLevel:    reasoningLevel,
				SupportsVision:    m.SupportsVision,
				SupportsTools:     m.SupportsTools,
				SupportsReasoning: m.SupportsReasoning,
			})
		}
	}

	// 2. 合并 config.v2.json 中用户自定义的 BYOK 绑定
	cfg := s.configStore.Get()
	for _, b := range cfg.ProviderModelBindings {
		ctxWindow := int64(128000)
		if b.TokenLimits.ContextWindow != nil {
			ctxWindow = *b.TokenLimits.ContextWindow
		}
		result = append(result, model.ModelConfig{
			ID:                b.ProviderModelID,
			Name:              b.DisplayName,
			DisplayName:       b.DisplayName,
			Vendor:            b.ProviderVendor,
			Source:            "byok",
			Enabled:           b.Enabled,
			ContextWindow:     ctxWindow,
			ReasoningLevel:    "Adaptive",
			SupportsVision:    true,
			SupportsTools:     b.Capabilities.Tools,
			SupportsReasoning: b.Capabilities.Reasoning.Supported != nil && *b.Capabilities.Reasoning.Supported,
			BindingID:         b.BindingID,
			ProviderID:        b.ProviderConfigID,
		})
	}

	return result, nil
}

// GetOfficialCatalog 返回解析后的官方模型目录完整快照
//
// 1:1 对齐 Kotlin `ModelViewModel.officialModels` 的数据来源。
func (s *StudioService) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	if s.catalogProbe == nil {
		return model.OfficialCatalogSnapshot{}
	}
	return s.catalogProbe.Snapshot()
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
//
// 1:1 对齐 Kotlin `OfficialCatalogProbe.getFormattedRawJson()`。
func (s *StudioService) GetOfficialCatalogRaw() string {
	if s.catalogProbe == nil {
		return ""
	}
	raw := s.catalogProbe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return raw
	}
	return buf.String()
}

// GetOfficialCatalogModified 返回经本地注入处理后的官方目录 JSON 报文（格式化后）
//
// 1:1 对齐 Kotlin `OfficialCatalogProbe.getFormattedModifiedJson(config, proxyPort)`：
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *StudioService) GetOfficialCatalogModified() string {
	if s.catalogProbe == nil {
		return ""
	}
	raw := s.catalogProbe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	port := s.gatewayPort()
	cfg := s.configStore.Get()

	modified, err := catalog.BuildModifiedCatalog(raw, &cfg, port, s.officialRuntimeModelIDs())
	if err != nil {
		return raw
	}
	return modified
}

// SeedOfficialCatalogForTest 注入一份真实结构的官方目录报文。
//
// 仅供测试使用：用于验证 GetModels 的并发读取与解析链路，
// 生产代码路径只能通过 SyncOfficialModels 从真实上游拉取。
func (s *StudioService) SeedOfficialCatalogForTest(rawBody string) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	return s.catalogProbe.SetRawCatalog(rawBody, nil)
}

// GetModelPresets 获取受支持的服务商模型预设模板（1:1 对齐 Kotlin ProviderPresets.kt）
func (s *StudioService) GetModelPresets() []model.ModelPreset {
	var list []model.ModelPreset
	for _, p := range model.AllProviderPresets {
		list = append(list, model.ModelPreset{
			ID:          p.ID,
			Name:        p.Name,
			Vendor:      p.NameEn,
			Description: p.Description,
			Enabled:     true,
		})
	}
	return list
}

// GetProviderPresets 获取详细的服务商全元数据模板（含协议、基地址与标签）
func (s *StudioService) GetProviderPresets() []model.ProviderPresetTemplate {
	return model.AllProviderPresets
}

// SelectGoogleCredentialsFile 打开系统文件选择器选取 Google 服务账号凭据文件并校验；
// 返回路径与项目 ID、服务账号邮箱等非敏感摘要，取消选择时返回 nil。
func (s *StudioService) SelectGoogleCredentialsFile(title string) (*model.GoogleCredentialsFileInfo, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || len(paths) == 0 || paths[0] == "" {
		return nil, err
	}
	return s.InspectGoogleCredentialsFile(paths[0])
}

// InspectGoogleCredentialsFile 校验指定路径的服务账号凭据文件并返回非敏感摘要（不含私钥）。
func (s *StudioService) InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error) {
	account, err := network.LoadGoogleCredentialsFile(path)
	if err != nil {
		return nil, err
	}
	return &model.GoogleCredentialsFileInfo{
		Path:        strings.TrimSpace(path),
		ProjectID:   account.ProjectID,
		ClientEmail: account.ClientEmail,
	}, nil
}

// SaveProviderConfig 保存或更新用户自定义 Provider 配置至 config.v2.json
func (s *StudioService) SaveProviderConfig(provider model.ProviderConfig) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		for i, p := range cfg.Providers {
			if p.ID == provider.ID {
				cfg.Providers[i] = provider
				return nil
			}
		}
		cfg.Providers = append(cfg.Providers, provider)
		return nil
	})
	return err
}

func (s *StudioService) updateConfigAndWakePoller(mutate func(*model.AppConfig) error) error {
	if _, err := s.updateConfig(mutate); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// DeleteProviderConfig 从 config.v2.json 删除指定的 Provider 配置
func (s *StudioService) DeleteProviderConfig(providerID string) error {
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		var newProviders []model.ProviderConfig
		for _, p := range cfg.Providers {
			if p.ID != providerID {
				newProviders = append(newProviders, p)
			}
		}
		cfg.Providers = newProviders

		// 级联清理绑定该 Provider 的模型与路由
		removedBindingIDs := make(map[string]bool)
		var newBindings []model.ProviderModelBinding
		for _, b := range cfg.ProviderModelBindings {
			if b.ProviderConfigID == providerID {
				removedBindingIDs[b.BindingID] = true
			} else {
				newBindings = append(newBindings, b)
			}
		}
		cfg.ProviderModelBindings = newBindings

		var newVariants []model.ModelRouteVariant
		for _, v := range cfg.ModelRouteVariants {
			if v.BindingID == nil || !removedBindingIDs[*v.BindingID] {
				newVariants = append(newVariants, v)
			}
		}
		cfg.ModelRouteVariants = newVariants

		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, a := range cfg.CompressionPolicyAssignments {
			if !removedBindingIDs[a.TargetID] {
				newAssignments = append(newAssignments, a)
			}
		}
		cfg.CompressionPolicyAssignments = newAssignments
		return nil
	})
}

// retainValidCompressionPolicyAssignments 剔除指向已删除绑定/变体的压缩策略指派
// （1:1 对齐 Kotlin retainValidCompressionPolicyAssignments）。
func retainValidCompressionPolicyAssignments(
	assignments []model.ModelCompressionPolicyAssignment,
	bindings []model.ProviderModelBinding,
	variants []model.ModelRouteVariant,
) []model.ModelCompressionPolicyAssignment {
	validBindings := make(map[string]bool, len(bindings))
	for _, b := range bindings {
		validBindings[b.BindingID] = true
	}
	validVariants := make(map[string]bool, len(variants))
	for _, v := range variants {
		validVariants[v.VariantID] = true
	}

	var out []model.ModelCompressionPolicyAssignment
	for _, a := range assignments {
		switch a.TargetType {
		case model.CompressionTargetProviderBinding:
			if validBindings[a.TargetID] {
				out = append(out, a)
			}
		case model.CompressionTargetModelRoute:
			if validVariants[a.TargetID] {
				out = append(out, a)
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// defaultCompressionPolicyFor 根据绑定当前 Token 上限生成默认压缩策略
// （1:1 对齐 Kotlin ModelCompressionPolicy.defaultForCustomModel）。
func defaultCompressionPolicyFor(binding model.ProviderModelBinding) *model.ModelCompressionPolicy {
	// Kotlin 语义：
	//   limit    = (contextWindow * 50 / 100)，无窗口时 256_000，下限 4
	//   output   = min(outputTokenLimit ?: 16384, 16384)，且不超过 limit/2，下限 1
	//   threshold= limit * 54 / 100，且不超过 limit - output，下限 1
	limit := int64(256_000)
	hasWindow := binding.TokenLimits.ContextWindow != nil && *binding.TokenLimits.ContextWindow > 0
	if hasWindow {
		limit = (*binding.TokenLimits.ContextWindow * 50) / 100
	}
	if limit < 4 {
		limit = 4
	}

	output := int64(16384)
	if binding.TokenLimits.OutputTokenLimit != nil {
		output = *binding.TokenLimits.OutputTokenLimit
	}
	if output > 16384 {
		output = 16384
	}
	halfLimit := limit / 2
	if halfLimit < 1 {
		halfLimit = 1
	}
	if output > halfLimit {
		output = halfLimit
	}
	if output < 1 {
		output = 1
	}

	threshold := (limit * 54) / 100
	if threshold > limit-output {
		threshold = limit - output
	}
	if threshold < 1 {
		threshold = 1
	}

	policy := &model.ModelCompressionPolicy{
		Enabled:                     true,
		CheckpointModel:             "",
		Strategy:                    "CHECKPOINT_STRATEGY_SAME_MODEL",
		MaxOverheadRatio:            "0.30",
		MovingWindowSize:            "1",
		UseLastPlannerModel:         true,
		IsSync:                      false,
		MaxUserRequests:             10,
		IncludeLastUserMessage:      false,
		IncludeConversationLog:      true,
		IncludeRunningTaskSnapshots: true,
		IncludeSubagentSnapshots:    true,
		IncludeArtifactSnapshots:    true,
		RetryConfig: model.CustomModelCheckpointRetryConfig{
			MaxRetries:             0,
			InitialSleepDurationMs: 1000,
			ExponentialMultiplier:  2,
			IncludeErrorFeedback:   false,
		},
		TokenThreshold:  threshold,
		MaxTokenLimit:   limit,
		MaxOutputTokens: output,
	}

	// 有窗口时按真实容量再收敛一次（1:1 对齐 resolveEffective）
	if hasWindow {
		if resolved := model.ResolveEffectiveCompressionPolicy(policy, binding.TokenLimits.ContextWindow, &output); resolved != nil {
			return resolved
		}
	}
	return policy
}

// SaveProviderWithBindings 保存服务商配置及其绑定的全部模型
func (s *StudioService) SaveProviderWithBindings(provider model.ProviderConfig, bindings []model.ProviderModelBinding) error {
	officialIDs := s.officialRuntimeModelIDs()
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		// 1. 更新或添加 Provider
		foundProvider := false
		for i, current := range cfg.Providers {
			if current.ID == provider.ID {
				cfg.Providers[i] = provider
				foundProvider = true
				break
			}
		}
		if !foundProvider {
			cfg.Providers = append(cfg.Providers, provider)
		}

		// 2. 同步 Provider 与其绑定：重建路由变体，使 BYOK 模型可被
		// 目录注入与代理路由解析真实消费。
		syncResult, err := model.SynchronizeProviderModels(cfg, provider, bindings, officialIDs)
		if err != nil {
			return err
		}

		// 3. 压缩策略指派：只重算能用旧绑定识别的自动默认，自定义策略原样保留。
		oldBindings := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
		for _, binding := range cfg.ProviderModelBindings {
			oldBindings[binding.BindingID] = binding
		}
		newBindings := make(map[string]model.ProviderModelBinding, len(syncResult.ProviderModelBindings))
		for _, binding := range syncResult.ProviderModelBindings {
			newBindings[binding.BindingID] = binding
		}
		checkCustomWindow := func(old, next model.ProviderModelBinding, policy model.ModelCompressionPolicy) error {
			oldWindow, newWindow := old.TokenLimits.ContextWindow, next.TokenLimits.ContextWindow
			if oldWindow != nil && newWindow != nil && *newWindow > 0 && *newWindow < *oldWindow &&
				policy.Enabled && policy.MaxOutputTokens > 0 && policy.MaxTokenLimit > *newWindow-policy.MaxOutputTokens {
				return fmt.Errorf("模型 %q 的自定义压缩策略超出新上下文窗口（%d）；请先调整压缩策略再保存", next.EffectiveDisplayName(), *newWindow)
			}
			return nil
		}
		retained := retainValidCompressionPolicyAssignments(cfg.CompressionPolicyAssignments, syncResult.ProviderModelBindings, syncResult.ModelRouteVariants)
		for i := range retained {
			assignment := &retained[i]
			if assignment.TargetType != model.CompressionTargetProviderBinding {
				continue
			}
			old, ok := oldBindings[assignment.TargetID]
			if !ok {
				continue
			}
			next := newBindings[assignment.TargetID]
			if old.CompressionPolicy == nil && next.CompressionPolicy == nil && assignment.Policy == *defaultCompressionPolicyFor(old) {
				assignment.Policy = *defaultCompressionPolicyFor(next)
				continue
			}
			if err := checkCustomWindow(old, next, assignment.Policy); err != nil {
				return err
			}
		}
		existingBindingTargets := make(map[string]bool, len(retained))
		for _, assignment := range retained {
			if assignment.TargetType == model.CompressionTargetProviderBinding {
				existingBindingTargets[assignment.TargetID] = true
			}
		}
		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, binding := range syncResult.ProviderModelBindings {
			if existingBindingTargets[binding.BindingID] {
				continue
			}
			policy := binding.CompressionPolicy
			if policy == nil {
				policy = defaultCompressionPolicyFor(binding)
			} else if old, ok := oldBindings[binding.BindingID]; ok && old.CompressionPolicy != nil {
				if err := checkCustomWindow(old, binding, *policy); err != nil {
					return err
				}
			}
			newAssignments = append(newAssignments, model.ModelCompressionPolicyAssignment{
				TargetType: model.CompressionTargetProviderBinding,
				TargetID:   binding.BindingID,
				Policy:     *policy,
			})
		}

		cfg.ProviderModelBindings = syncResult.ProviderModelBindings
		cfg.ModelRouteVariants = syncResult.ModelRouteVariants
		cfg.CompressionPolicyAssignments = append(retained, newAssignments...)
		return nil
	})
}

// ToggleOfficialModelGroup 批量切换官方模型分组的禁用状态
func (s *StudioService) ToggleOfficialModelGroup(modelIDs []string, enable bool) error {
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		disabledMap := make(map[string]bool)
		for _, id := range cfg.DisabledOfficialCatalogModelIDs {
			disabledMap[id] = true
		}
		for _, id := range modelIDs {
			if enable {
				delete(disabledMap, id)
			} else {
				disabledMap[id] = true
			}
		}
		var newDisabled []string
		for id := range disabledMap {
			newDisabled = append(newDisabled, id)
		}
		cfg.DisabledOfficialCatalogModelIDs = newDisabled
		return nil
	})
}

// SetOfficialCatalogHost 更新模型配置中使用的官方宿主（auto/app/cli/extension/ide）。
func (s *StudioService) SetOfficialCatalogHost(host string) error {
	normalized := model.NormalizeOfficialCatalogHostPreference(host)
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogHost = normalized
		return nil
	})
}

// ToggleCustomModel 切换单个自定义模型的启用状态
func (s *StudioService) ToggleCustomModel(bindingID string) error {
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		var targetEnabled bool
		found := false
		for i := range cfg.ProviderModelBindings {
			if cfg.ProviderModelBindings[i].BindingID == bindingID {
				cfg.ProviderModelBindings[i].Enabled = !cfg.ProviderModelBindings[i].Enabled
				targetEnabled = cfg.ProviderModelBindings[i].Enabled
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("binding not found: %s", bindingID)
		}
		for i := range cfg.ModelRouteVariants {
			if cfg.ModelRouteVariants[i].BindingID != nil && *cfg.ModelRouteVariants[i].BindingID == bindingID {
				cfg.ModelRouteVariants[i].Enabled = targetEnabled
			}
		}
		return nil
	})
}

// DeleteSingleModel 删除单个自定义模型及其关联路由与压缩策略
func (s *StudioService) DeleteSingleModel(bindingID string) error {
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		var newBindings []model.ProviderModelBinding
		for _, binding := range cfg.ProviderModelBindings {
			if binding.BindingID != bindingID {
				newBindings = append(newBindings, binding)
			}
		}
		cfg.ProviderModelBindings = newBindings

		var newVariants []model.ModelRouteVariant
		for _, variant := range cfg.ModelRouteVariants {
			if variant.BindingID == nil || *variant.BindingID != bindingID {
				newVariants = append(newVariants, variant)
			}
		}
		cfg.ModelRouteVariants = newVariants

		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, assignment := range cfg.CompressionPolicyAssignments {
			if assignment.TargetID != bindingID {
				newAssignments = append(newAssignments, assignment)
			}
		}
		cfg.CompressionPolicyAssignments = newAssignments
		return nil
	})
}

// UpdateSingleModel 更新单个自定义模型的属性与配置
func (s *StudioService) UpdateSingleModel(binding model.ProviderModelBinding) error {
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		for i, current := range cfg.ProviderModelBindings {
			if current.BindingID == binding.BindingID {
				cfg.ProviderModelBindings[i] = binding
				return nil
			}
		}
		cfg.ProviderModelBindings = append(cfg.ProviderModelBindings, binding)
		return nil
	})
}

// SaveCompressionPolicy 保存策略；绑定级 nil 表示恢复默认，其它目标的 nil 表示移除指派。
func (s *StudioService) SaveCompressionPolicy(targetType string, targetID string, policy *model.ModelCompressionPolicy) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		var retained []model.ModelCompressionPolicyAssignment
		for _, assignment := range cfg.CompressionPolicyAssignments {
			if assignment.TargetType == targetType && assignment.TargetID == targetID {
				continue
			}
			retained = append(retained, assignment)
		}
		if policy == nil && targetType == model.CompressionTargetProviderBinding {
			for i := range cfg.ProviderModelBindings {
				if cfg.ProviderModelBindings[i].BindingID == targetID {
					// 旧配置可能在绑定上直接存有策略；恢复默认时一并清除，避免后续回落到旧值。
					cfg.ProviderModelBindings[i].CompressionPolicy = nil
					policy = defaultCompressionPolicyFor(cfg.ProviderModelBindings[i])
					break
				}
			}
		}
		if policy != nil {
			retained = append(retained, model.ModelCompressionPolicyAssignment{
				TargetType: targetType,
				TargetID:   targetID,
				Policy:     *policy,
			})
		}
		cfg.CompressionPolicyAssignments = retained
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// TestProviderModels 并发测试指定服务商下的所有已绑定模型，包含停用绑定。
// Enabled 仅约束正式路由；连通性探测不改变绑定或路由的启停状态。
func (s *StudioService) TestProviderModels(providerID string) ([]model.ModelTestResult, error) {
	cfg := s.configStore.Get()
	var targets []model.ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == providerID {
			targets = append(targets, b)
		}
	}
	if len(targets) == 0 {
		return []model.ModelTestResult{}, nil
	}

	results := make([]model.ModelTestResult, len(targets))
	var wg sync.WaitGroup
	for i, b := range targets {
		wg.Add(1)
		go func(idx int, binding model.ProviderModelBinding) {
			defer wg.Done()
			res, _ := s.TestModelConnection(model.TestModelRequest{
				BindingID: binding.BindingID,
			})
			if res != nil {
				results[idx] = *res
			} else {
				results[idx] = model.ModelTestResult{
					BindingID: binding.BindingID,
					Status:    "error",
					Error:     "测试请求失败",
				}
			}
		}(i, b)
	}
	wg.Wait()
	return results, nil
}

// TestModelConnection 真实测试模型连通性与往返延迟
func (s *StudioService) TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	modelID := req.BindingID
	if modelID == "" {
		modelID = req.ModelID
	}

	// 1. 优先在自定义 ProviderModelBindings 中查找
	cfg := s.configStore.Get()
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID == modelID || b.ProviderModelID == modelID {
			for _, p := range cfg.Providers {
				if p.ID == b.ProviderConfigID {
					res := network.TestProviderModelWithClient(ctx, p, b.ProviderModelID, s.providerHTTPClient())
					res.BindingID = b.BindingID
					return res, nil
				}
			}
		}
	}

	// 2. 若指定了 Provider 自身 ID（未选定具体模型），直接测试服务商端点健康
	for _, p := range cfg.Providers {
		if p.ID == modelID {
			res := network.TestProviderModelWithClient(ctx, p, "", s.providerHTTPClient())
			res.BindingID = modelID
			return res, nil
		}
	}

	// 3. 作为官方模型测试
	accounts := s.accountStore.GetAccounts()
	activeAcc, missingAccount := resolveOfficialTestAccount(accounts, req.AccountID)
	if missingAccount {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 404,
			Error:      "指定账号不存在: " + req.AccountID,
		}, nil
	}
	if activeAcc == nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 401,
			Error:      "未配置或激活任何 Google 账号，无法测试官方模型",
		}, nil
	}

	probeAcc := *activeAcc
	if store.IsOAuthTokenExpiringSoon(probeAcc.Tokens, 60) && strings.TrimSpace(probeAcc.Tokens.RefreshToken) != "" {
		if refreshed, err := s.refreshAccountTokenContext(ctx, probeAcc.Tokens.RefreshToken); err == nil && refreshed != "" {
			probeAcc.Tokens.AccessToken = refreshed
		}
	}

	var client *http.Client
	if s.clientRegistry != nil {
		client = s.clientRegistry.GetAPIClient(&probeAcc)
	}
	res := network.TestOfficialModel(ctx, &probeAcc, modelID, client)
	return res, nil
}

func resolveOfficialTestAccount(accounts []model.AccountInfo, requestedID string) (*model.AccountInfo, bool) {
	if requestedID != "" {
		for i := range accounts {
			if accounts[i].ID == requestedID {
				return &accounts[i], false
			}
		}
		return nil, true
	}
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive {
			return &accounts[i], false
		}
	}
	if len(accounts) > 0 {
		return &accounts[0], false
	}
	return nil, false
}

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return network.TestOutboundProxy(ctx, cfg, s.outboundProbe(), s.gatewayPort()), nil
}

// outboundProbe 构造真实会话探测上下文。
func (s *StudioService) outboundProbe() network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/"),
		UserAgent: cloudCodeUserAgentProvider()(),
	}
	if s.accountStore == nil {
		return probe
	}
	for _, account := range s.accountStore.GetAccounts() {
		if account.Status == model.AccountStatusActive || account.IsActive {
			probe.AccessToken = account.Tokens.AccessToken
			break
		}
	}
	return probe
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 对齐 CMP PlatformNetworkConfig.inspectOutboundProxy：纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return network.InspectOutboundProxy(cfg, environmentMap(), s.gatewayPort())
}

func environmentMap() map[string]string {
	out := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 10 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	port := s.gatewayPort()
	proxiesConfigured := false
	if s.configStore != nil {
		inspection := network.InspectOutboundProxy(s.configStore.Get().OutboundProxy, environmentMap(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return network.Diagnose(ctx, network.DiagnosisOptions{GatewayPort: port, ProxiesConfigured: proxiesConfigured})
}

// ExplainNetworkDiagnosis 让 AI 标题模型把体检结论润色成一句建议。
//
// 失败（未登录、网络不通、模型不支持）一律返回空串，前端保留规则文案。
func (s *StudioService) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	if s.configStore == nil {
		return ""
	}
	baseURL := s.localProxyBaseURL()
	if baseURL == "" {
		return ""
	}
	cfg := s.configStore.Get()
	modelID := s.resolvePreferredAdviceModelID(cfg.AITitleModel)
	if modelID == "" {
		return ""
	}
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
	ctx, cancel := context.WithTimeout(s.operationContext(), 6*time.Second)
	defer cancel()
	advice, err := network.AdviseNetwork(ctx, baseURL, modelID, diag, isZh)
	if err != nil {
		log.Printf("[Network] AI 建议生成失败: %v", err)
		return ""
	}
	return advice
}

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
// 1:1 对齐 Kotlin `ProviderModelDelegate.syncOfficialModels()`：
//   - 取当前池中首个 ACTIVE 账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *StudioService) SyncOfficialModels() error {
	return s.syncOfficialModels(s.operationContext())
}

func (s *StudioService) syncOfficialModels(ctx context.Context) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}

	accounts := s.accountStore.GetAccounts()
	var active *model.AccountInfo
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError {
			active = &accounts[i]
			break
		}
	}
	if active == nil {
		for i := range accounts {
			if accounts[i].Status == model.AccountStatusActive || accounts[i].Status == "" {
				active = &accounts[i]
				break
			}
		}
	}
	if active == nil && len(accounts) > 0 {
		active = &accounts[0]
	}
	if active == nil {
		return fmt.Errorf("请先在「账号配额」页添加或激活有效账号")
	}

	cfg := s.configStore.Get()

	// 1:1 对齐 CMP `DefaultModelService.fetchOfficialModels`：
	// 仅排除自定义模型（BYOK 注入的 catalog key），**不排除**用户手动禁用的官方模型。
	// 禁用状态只在下发 IDE 的报文里由 `removeDisabledOfficialModels` 生效，
	// 这样模型卡片仍会展示已禁用模型（仅样式不同），用户可随时重新启用。
	excludedModelIDs := catalog.ExcludedCustomModelIDs(&cfg)

	result, err := s.catalogProbe.Fetch(ctx, catalog.FetchOptions{
		AccessToken:      active.Tokens.AccessToken,
		RefreshToken:     active.Tokens.RefreshToken,
		ExpiryTimestamp:  active.Tokens.ExpiryTimestamp,
		TokenRefresh:     s.refreshAccountTokenContext,
		ExcludedModelIDs: excludedModelIDs,
	})
	if err != nil {
		return fmt.Errorf("同步官方模型失败: %w", err)
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		reg.LearnFromCatalogModels(s.catalogProbe.IdentityModels())
	}
	s.reconcileCustomRuntimeModelIDs()

	// 持久化到本地磁盘缓存，保障下次启动时直接呈现真实快照
	if s.catalogProbe.RawBody() != "" {
		s.persistOfficialCatalogCache(s.catalogProbe.RawBody())
	}

	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":      len(result.Models),
			"project_id": result.ProjectID,
			"host":       result.UsedHost,
		})
	}
	return nil
}

func (s *StudioService) persistOfficialCatalogCache(rawBody string) {
	if s == nil || s.paths == nil || strings.TrimSpace(rawBody) == "" {
		return
	}
	cachePath := s.paths.OfficialCatalogCacheFile()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return
	}
	_ = store.WriteFileAtomically(cachePath, []byte(rawBody), true)
}

// handleProxyOfficialCatalogUpdated 处理代理透传权威刷新全局官方目录后的落盘、事件广播与活跃主号配额补齐。
func (s *StudioService) handleProxyOfficialCatalogUpdated(rawBody, accountID string) {
	if s == nil {
		return
	}
	s.persistOfficialCatalogCache(rawBody)
	s.reconcileCustomRuntimeModelIDs()

	models := []model.OfficialCatalogModel(nil)
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":  len(models),
			"source": "proxy_passthrough",
		})
	}

	if strings.TrimSpace(accountID) != "" && s.accountStore != nil && len(models) > 0 {
		snap, ok := s.accountStore.GetQuotaSnapshot(accountID)
		if !ok || hasMissingVisibleCatalogModel(models, snap) {
			s.refreshAccountQuotaAsync(accountID, time.Now().Add(-30*time.Second))
		}
	}
}

// handleOfficialHostBuildUpdated 当代理观测到更高版本或带有构建 CL 的官方宿主请求时，
// 为仍缺失最新官方目录模型的可用账号触发一次按需额度/模型刷新。
func (s *StudioService) handleOfficialHostBuildUpdated(version, buildCL string) {
	if s == nil || strings.TrimSpace(buildCL) == "" {
		return
	}
	log.Printf("[Quota] 已从宿主代理流量同步构建标识 version=%s cl=%s，准备补齐账号模型权限", version, buildCL)
	s.refreshAccountsMissingVisibleCatalogModelsAsync(time.Now().Add(-2 * time.Second))
}

func (s *StudioService) refreshAccountsMissingVisibleCatalogModelsAsync(since time.Time) {
	if s == nil || s.quotaService == nil || s.accountStore == nil {
		return
	}
	var models []model.OfficialCatalogModel
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	accounts := s.accountStore.GetAccounts()
	var targetIDs []string
	for _, acc := range accounts {
		if acc.ID == "" || acc.Status == model.AccountStatusError || acc.Status == model.AccountStatusExpired {
			continue
		}
		snap, ok := s.accountStore.GetQuotaSnapshot(acc.ID)
		if ok && (snap.IsForbidden || snap.IsError) {
			continue
		}
		if !ok || len(models) == 0 || hasMissingVisibleCatalogModel(models, snap) {
			targetIDs = append(targetIDs, acc.ID)
		}
	}
	if len(targetIDs) == 0 {
		return
	}

	s.lifecycleMu.Lock()
	if s.closed || !s.started || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	go func() {
		defer s.backgroundWG.Done()
		var wg sync.WaitGroup
		sem := make(chan struct{}, 3)
		for _, id := range targetIDs {
			select {
			case <-ctx.Done():
				wg.Wait()
				return
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(accountID string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, _ = s.quotaService.RefreshAccountSince(ctx, accountID, since)
			}(id)
		}
		wg.Wait()
	}()
}

func hasMissingVisibleCatalogModel(catalogModels []model.OfficialCatalogModel, snap model.AccountQuotaSnapshot) bool {
	supported := make(map[string]bool, len(snap.Models)*2)
	for _, q := range snap.Models {
		if q.Disabled {
			continue
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.ID)); norm != "" {
			supported[norm] = true
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.RuntimeModelID)); norm != "" {
			supported[norm] = true
		}
	}
	for _, m := range catalogModels {
		if m.IsDeprecated {
			continue
		}
		matched := false
		for _, cand := range []string{m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID} {
			if norm := strings.ToLower(model.NormalizeModelID(cand)); norm != "" && supported[norm] {
				matched = true
				break
			}
		}
		if !matched {
			return true
		}
	}
	return false
}
