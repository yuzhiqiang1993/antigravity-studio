package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func (s *StudioService) loadOfficialCatalogCache() {
	if s.paths == nil || s.catalogProbe == nil {
		return
	}
	if cached, ok := s.readOfficialCatalogCache(); ok {
		// 禁用名单不参与目录过滤：接口返回的官方模型（含用户已禁用的）都要保留在目录里。
		if _, err := s.catalogProbe.ApplyRawCatalogForSource(cached.Body, nil, cached.Source); err != nil {
			return
		}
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
// 按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *StudioService) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	finish := s.beginProviderModelListing(provider)
	result := catalog.FetchProviderModelsWithClient(ctx, provider, s.providerHTTPClient())
	finish(result)
	return result
}

// =========================================================================
// 4. 模型矩阵与 BYOK (Models & BYOK Matrix)
// =========================================================================

// GetOfficialCatalog 返回解析后的官方模型目录完整快照，并附带后端权威方案 A 上下文画像。
func (s *StudioService) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	if s.catalogProbe == nil {
		return model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{}}
	}
	snap := s.catalogProbe.Snapshot()
	if len(snap.Models) == 0 {
		return snap
	}
	var cfgPtr *model.AppConfig
	if s.configStore != nil {
		cfg := s.configStore.Get()
		cfgPtr = &cfg
	}
	models := make([]model.OfficialCatalogModel, len(snap.Models))
	copy(models, snap.Models)
	for i := range models {
		m := models[i]
		candidates := []string{
			m.RuntimeModelID,
			m.CatalogModelID,
			m.ProviderModelID,
			m.CanonicalModelID,
			m.BaseModelID,
		}
		profile := proxy.ResolveModelContextProfile(candidates, cfgPtr, s.catalogProbe)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			models[i].EffectiveContextProfile = &model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	snap.Models = models
	return snap
}

// ResolveModelContextProfiles 使用后端 proxy.ResolveModelContextProfile 权威逻辑批量解析指定模型 ID 的上下文画像。
func (s *StudioService) ResolveModelContextProfiles(modelIDs []string) map[string]model.EffectiveContextProfile {
	result := make(map[string]model.EffectiveContextProfile, len(modelIDs))
	if len(modelIDs) == 0 {
		return result
	}
	var cfgPtr *model.AppConfig
	if s.configStore != nil {
		cfg := s.configStore.Get()
		cfgPtr = &cfg
	}
	for _, rawID := range modelIDs {
		trimmed := strings.TrimSpace(rawID)
		if trimmed == "" {
			continue
		}
		if _, exists := result[trimmed]; exists {
			continue
		}
		profile := proxy.ResolveModelContextProfile([]string{trimmed}, cfgPtr, s.catalogProbe)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			result[trimmed] = model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	return result
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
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
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *StudioService) GetOfficialCatalogModified() string {
	if s.catalogProbe == nil {
		return ""
	}
	source := s.catalogProbe.Source()
	cfg := s.configStore.Get()
	modified, err := s.catalogProbe.ModifiedCatalogForSource(source, &cfg, s.gatewayPort())
	if err != nil {
		return ""
	}
	return modified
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
	err := s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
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
	if err == nil {
		s.catalogState.providerListings.Delete(providerID)
	}
	return err
}

// retainValidCompressionPolicyAssignments 剔除指向已删除绑定/变体的压缩策略指派。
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
func defaultCompressionPolicyFor(binding model.ProviderModelBinding) *model.ModelCompressionPolicy {
	// 默认压缩策略计算规则：
	//   limit    = (contextWindow * 50 / 100)，无窗口时 256_000，下限 4
	//   output   = min(outputTokenLimit ?: 16384, 16384)，且不超过 limit/2，下限 1
	//   threshold= limit * 54 / 100，且不超过 limit - output，下限 1
	limit := int64(256_000)
	hasWindow := binding.TokenLimits.ContextWindow != nil && *binding.TokenLimits.ContextWindow > 0
	if hasWindow {
		limit = (*binding.TokenLimits.ContextWindow * 50) / 100
	}
	limit = max(limit, 4)

	output := int64(16384)
	if binding.TokenLimits.OutputTokenLimit != nil {
		output = min(*binding.TokenLimits.OutputTokenLimit, int64(16384))
	}
	halfLimit := max(limit/2, 1)
	output = max(min(output, halfLimit), 1)

	threshold := max(min((limit*54)/100, limit-output), 1)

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
	err := s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogHost = normalized
		return nil
	})
	if err == nil {
		s.catalogState.generation.Add(1)
	}
	return err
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
