package providers

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func removeBindingsCascade(cfg *model.AppConfig, shouldRemove func(model.ProviderModelBinding) bool) {
	removedBindingIDs := make(map[string]bool)
	var newBindings []model.ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if shouldRemove(b) {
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
	cfg.CompressionPolicyAssignments = retainValidCompressionPolicyAssignments(
		cfg.CompressionPolicyAssignments,
		cfg.ProviderModelBindings,
		cfg.ModelRouteVariants,
	)
}

// DeleteProviderConfig 从 config.v2.json 删除指定的 Provider 配置
func (s *Service) DeleteProviderConfig(providerID string) error {
	err := s.Update(func(cfg *model.AppConfig) error {
		var newProviders []model.ProviderConfig
		for _, p := range cfg.Providers {
			if p.ID != providerID {
				newProviders = append(newProviders, p)
			}
		}
		cfg.Providers = newProviders
		removeBindingsCascade(cfg, func(b model.ProviderModelBinding) bool {
			return b.ProviderConfigID == providerID
		})
		if len(cfg.CustomRuntimeModelSlots) > 0 {
			now := time.Now().Unix()
			for id, slot := range cfg.CustomRuntimeModelSlots {
				if slot.ProviderConfigID == providerID {
					slot.Retired = true
					if slot.RetiredAt == 0 {
						slot.RetiredAt = now
					}
					cfg.CustomRuntimeModelSlots[id] = slot
				}
			}
		}
		return nil
	})
	if err == nil {
		s.Listings.entries.Delete(providerID)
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

// DefaultCompressionPolicy 根据绑定当前 Token 上限生成默认压缩策略
func DefaultCompressionPolicy(binding model.ProviderModelBinding) *model.ModelCompressionPolicy {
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
		if resolved := model.ResolveEffectiveCompressionPolicy(policy, binding.TokenLimits.ContextWindow, binding.TokenLimits.OutputTokenLimit); resolved != nil {
			return resolved
		}
	}
	return policy
}

var ErrProviderChanged = errors.New("待编辑模型已变更，请刷新后重试")

// ProviderSnapshot 只包含本次整组编辑会替换的配置。新增服务商时 Provider 为空。
type ProviderSnapshot struct {
	Provider *model.Provider
	Bindings []model.ProviderModelBinding
}

func providerBindings(cfg *model.AppConfig, id string) []model.ProviderModelBinding {
	var bindings []model.ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == id {
			bindings = append(bindings, b)
		}
	}
	return bindings
}

// SaveProviderWithBindings 保存服务商配置及其绑定的全部模型。
func (s *Service) SaveProviderWithBindings(provider model.ProviderConfig, bindings []model.ProviderModelBinding) error {
	return s.SaveProviderWithBindingsIfCurrent(provider, bindings, nil)
}

func (s *Service) SaveProviderWithBindingsIfCurrent(provider model.Provider, bindings []model.ProviderModelBinding, before *ProviderSnapshot) error {
	return s.Update(func(cfg *model.AppConfig) error {
		i := slices.IndexFunc(cfg.Providers, func(p model.ProviderConfig) bool { return p.ID == provider.ID })
		if before != nil {
			current := ProviderSnapshot{Bindings: providerBindings(cfg, provider.ID)}
			if i >= 0 {
				current.Provider = &cfg.Providers[i]
			}
			if !reflect.DeepEqual(*before, current) {
				return ErrProviderChanged
			}
		}
		if i < 0 {
			cfg.Providers = append(cfg.Providers, provider)
		} else {
			cfg.Providers[i] = provider
		}
		return syncProviderBindingsLocked(cfg, provider, bindings, s.Probe.OfficialRuntimeModelIDs())
	})
}

// SaveSingleProviderModel 仅编辑目标模型；服务商配置、兄弟模型和开关状态均以锁内的当前配置为准。
func (s *Service) SaveSingleProviderModel(binding model.ProviderModelBinding) error {
	return s.SaveSingleProviderModelIfCurrent(binding, nil, "")
}

// 单模型草稿依赖编辑时的协议和绑定，启用状态由独立开关维护。
func (s *Service) SaveSingleProviderModelIfCurrent(binding model.ProviderModelBinding, before *model.ProviderModelBinding, protocol string) error {
	if strings.TrimSpace(binding.ProviderConfigID) == "" || strings.TrimSpace(binding.BindingID) == "" {
		return fmt.Errorf("服务商 ID 和模型绑定 ID 不能为空")
	}
	return s.Update(func(cfg *model.AppConfig) error {
		i := slices.IndexFunc(cfg.Providers, func(p model.ProviderConfig) bool { return p.ID == binding.ProviderConfigID })
		if before != nil && (i < 0 || cfg.Providers[i].Protocol != protocol) {
			return ErrProviderChanged
		}
		if i < 0 {
			return fmt.Errorf("服务商 %q 不存在", binding.ProviderConfigID)
		}
		provider := cfg.Providers[i]
		bindings := providerBindings(cfg, provider.ID)
		j := slices.IndexFunc(bindings, func(b model.ProviderModelBinding) bool { return b.BindingID == binding.BindingID })
		if j < 0 {
			if before != nil {
				return ErrProviderChanged
			}
			return fmt.Errorf("待编辑模型 %q 不存在，请刷新后重试", binding.BindingID)
		}
		current := bindings[j]
		if current.ProviderModelID != binding.ProviderModelID {
			return ErrProviderChanged
		}
		if before != nil {
			expected := *before
			expected.Enabled = current.Enabled
			if !reflect.DeepEqual(expected, current) {
				return ErrProviderChanged
			}
		}
		binding.Enabled = current.Enabled
		bindings[j] = binding
		return syncProviderBindingsLocked(cfg, provider, bindings, s.Probe.OfficialRuntimeModelIDs())
	})
}

func syncProviderBindingsLocked(
	cfg *model.AppConfig,
	provider model.ProviderConfig,
	bindings []model.ProviderModelBinding,
	officialIDs map[string]bool,
) error {

	syncResult, err := catalog.SynchronizeProviderModels(cfg, provider, bindings, officialIDs)
	if err != nil {
		return err
	}

	// 只重算能用旧绑定识别的自动默认压缩策略，自定义策略原样保留。
	reconciled, err := reconcileProviderCompressionAssignments(cfg, syncResult)
	if err != nil {
		return err
	}

	cfg.ProviderModelBindings = syncResult.ProviderModelBindings
	cfg.ModelRouteVariants = syncResult.ModelRouteVariants
	cfg.CustomRuntimeModelSlots = syncResult.CustomRuntimeModelSlots
	cfg.CompressionPolicyAssignments = reconciled
	return nil
}

func reconcileProviderCompressionAssignments(
	cfg *model.AppConfig,
	syncResult catalog.ProviderSyncResult,
) ([]model.ModelCompressionPolicyAssignment, error) {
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
		if old.CompressionPolicy == nil && next.CompressionPolicy == nil && assignment.Policy == *DefaultCompressionPolicy(old) {
			assignment.Policy = *DefaultCompressionPolicy(next)
			continue
		}
		if err := checkCustomWindow(old, next, assignment.Policy); err != nil {
			return nil, err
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
			policy = DefaultCompressionPolicy(binding)
		} else if old, ok := oldBindings[binding.BindingID]; ok && old.CompressionPolicy != nil {
			if err := checkCustomWindow(old, binding, *policy); err != nil {
				return nil, err
			}
		}
		newAssignments = append(newAssignments, model.ModelCompressionPolicyAssignment{
			TargetType: model.CompressionTargetProviderBinding,
			TargetID:   binding.BindingID,
			Policy:     *policy,
		})
	}
	return append(retained, newAssignments...), nil
}

// ToggleOfficialModelGroup 批量切换官方模型分组的禁用状态
func (s *Service) ToggleOfficialModelGroup(modelIDs []string, enable bool) error {
	return s.Update(func(cfg *model.AppConfig) error {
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

// ToggleCustomModel 切换单个自定义模型的启用状态
func (s *Service) ToggleCustomModel(bindingID string) error {
	return s.Update(func(cfg *model.AppConfig) error {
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
func (s *Service) DeleteSingleModel(bindingID string) error {
	return s.Update(func(cfg *model.AppConfig) error {
		removeBindingsCascade(cfg, func(b model.ProviderModelBinding) bool {
			return b.BindingID == bindingID
		})
		return nil
	})
}

func validateCompressionPolicyInput(targetType, targetID string, policy *model.ModelCompressionPolicy) error {
	switch targetType {
	case model.CompressionTargetOfficialCatalog, model.CompressionTargetProviderBinding, model.CompressionTargetModelRoute:
	default:
		return fmt.Errorf("不支持的压缩策略目标类型: %q", targetType)
	}
	if strings.TrimSpace(targetID) == "" {
		return fmt.Errorf("压缩策略目标 ID 不能为空")
	}
	if policy != nil && policy.Enabled {
		if policy.MaxTokenLimit < 4 || policy.TokenThreshold < 1 || policy.MaxOutputTokens < 0 ||
			(policy.MaxOutputTokens > 0 && policy.MaxOutputTokens >= policy.MaxTokenLimit) {
			return fmt.Errorf("压缩策略阈值配置越界（limit=%d, threshold=%d, output=%d）",
				policy.MaxTokenLimit, policy.TokenThreshold, policy.MaxOutputTokens)
		}
	}
	return nil
}

// SaveCompressionPolicy 保存策略；绑定级 nil 表示恢复默认，其它目标的 nil 表示移除指派。
func (s *Service) SaveCompressionPolicy(targetType string, targetID string, policy *model.ModelCompressionPolicy) error {
	if err := validateCompressionPolicyInput(targetType, targetID, policy); err != nil {
		return err
	}
	return s.Update(func(cfg *model.AppConfig) error {
		var retained []model.ModelCompressionPolicyAssignment
		for _, assignment := range cfg.CompressionPolicyAssignments {
			if assignment.TargetType == targetType && assignment.TargetID == targetID {
				continue
			}
			retained = append(retained, assignment)
		}
		effectivePolicy := policy
		if effectivePolicy == nil && targetType == model.CompressionTargetProviderBinding {
			for i := range cfg.ProviderModelBindings {
				if cfg.ProviderModelBindings[i].BindingID == targetID {
					// 旧配置可能在绑定上直接存有策略；恢复默认时一并清除，避免后续回落到旧值。
					cfg.ProviderModelBindings[i].CompressionPolicy = nil
					effectivePolicy = DefaultCompressionPolicy(cfg.ProviderModelBindings[i])
					break
				}
			}
		}
		if effectivePolicy != nil {
			retained = append(retained, model.ModelCompressionPolicyAssignment{
				TargetType: targetType,
				TargetID:   targetID,
				Policy:     *effectivePolicy,
			})
		}
		cfg.CompressionPolicyAssignments = retained
		return nil
	})
}
