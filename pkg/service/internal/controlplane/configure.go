package controlplane

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountProxyInput 是控制面写入账号专属代理的入参。密码不进入响应。
type AccountProxyInput struct {
	TestBeforeSave bool
	Target         string
	Enabled        bool
	Protocol       string
	Host           string
	Port           int
	Username       string
	Password       string
	PasswordEnv    string
}

// OutboundProxyInput 是控制面写入全局出站代理的入参。
type OutboundProxyInput struct {
	TestBeforeSave bool
	Mode           string
	Protocol       string
	Host           string
	Port           int
	Fallback       *bool
	Username       string
	Password       string
	PasswordEnv    string
	ClearAuth      bool
}

// AccountSwitchInput 指定切号目标和确认过的重启范围。
type AccountSwitchInput struct {
	Target        string
	ApplyIDE      bool
	ApplyAppCLI   bool
	RestartIDE    bool
	RestartApp    bool
	RestartVSCode bool
}

// SubagentPolicyInput 覆盖子代理模型策略。nil 字段保持原值。
type SubagentPolicyInput struct {
	Role      string
	Remove    bool
	Mode      *string
	ModelID   *string
	RoleRules *[]model.SubagentRoleRule
}

// GuardianPolicyInput 覆盖工具审查模型策略。
type GuardianPolicyInput struct {
	Mode    *string
	ModelID *string
}

// CompressionInput 调整压缩开关、工作上限和 token 阈值；官方模型支持首次创建压缩策略。
type CompressionInput struct {
	TargetType     string
	TargetID       string
	Enabled        *bool
	MaxTokenLimit  *int64
	TokenThreshold *int64
	Clear          bool
}

// SwitchControlAccount 将指定账号切到 IDE、App 或 CLI。调用方必须已经确认需要重启的宿主。
func SwitchControlAccount(s *Service, in AccountSwitchInput) (*model.AccountSwitchReport, error) {
	acc, err := findControlAccount(s, in.Target)
	if err != nil {
		return nil, err
	}
	if !in.ApplyIDE && !in.ApplyAppCLI {
		return nil, fmt.Errorf("至少指定一个切换目标：ide 或 app")
	}
	return s.SwitchAccount(model.AccountSwitchRequest{
		TargetAccountID: acc.ID,
		ApplyToIDE:      in.ApplyIDE,
		ApplyToAppCli:   in.ApplyAppCLI,
		RestartIDE:      in.RestartIDE,
		RestartApp:      in.RestartApp,
		RestartVSCode:   in.RestartVSCode,
	})
}

// ApplySubagentPolicy 在最新配置内只改指定角色，其他规则和顺序保持不变。
func ApplySubagentPolicy(s *Service, in SubagentPolicyInput) (model.SubagentModelPolicy, error) {
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		p := &c.SubagentModelPolicy
		if in.Role != "" || in.Remove {
			return updateRoleRule(p, in)
		}
		if in.Mode == nil && in.ModelID == nil && in.RoleRules == nil {
			return fmt.Errorf("请指定子代理策略或角色规则")
		}
		if in.RoleRules != nil {
			p.RoleRules = *in.RoleRules
		}
		if in.Mode != nil || in.ModelID != nil {
			return updatePolicy(&p.Mode, &p.ModelID, in.Mode, in.ModelID)
		}
		return nil
	})
	return saved.SubagentModelPolicy, err
}

// ApplyGuardianPolicy 局部更新工具审查模型策略。
func ApplyGuardianPolicy(s *Service, in GuardianPolicyInput) (model.PolicyGuardianModelPolicy, error) {
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		p := &c.PolicyGuardianModelPolicy
		return updatePolicy(&p.Mode, &p.ModelID, in.Mode, in.ModelID)
	})
	return saved.PolicyGuardianModelPolicy, err
}

// ApplyTitleModel 设置 AI 起名模型。空字符串恢复默认。
func ApplyTitleModel(s *Service, modelID string) error {
	return s.UpdateAiTitleModel(strings.TrimSpace(modelID))
}

// ApplyLanguage 设置界面语言。
func ApplyLanguage(s *Service, lang string) error {
	return s.UpdateLanguage(strings.TrimSpace(lang))
}

// ApplyQuotaRefresh 局部更新额度自动刷新。
func ApplyQuotaRefresh(s *Service, enabled *bool, active, background *int, idle *bool) error {
	cfg := s.GetConfig()
	on := cfg.QuotaAutoRefreshEnabled
	if enabled != nil {
		on = *enabled
	}
	activeSec := cfg.QuotaActiveIntervalSeconds
	if active != nil {
		activeSec = *active
	}
	bgSec := cfg.QuotaBackgroundIntervalSeconds
	if background != nil {
		bgSec = *background
	}
	idleOn := cfg.QuotaBackgroundAutoRefreshEnabled == nil || *cfg.QuotaBackgroundAutoRefreshEnabled
	if idle != nil {
		idleOn = *idle
	}
	return s.UpdateQuotaRefreshConfig(on, activeSec, bgSec, idleOn)
}

// ApplyHostPath 设置或清除某个宿主的自定义安装路径。
func ApplyHostPath(s *Service, hostType, path string, clear bool) (map[string]string, error) {
	key := strings.ToLower(strings.TrimSpace(hostType))
	switch key {
	case "app", "ide", "vscode", "extension", "cli":
	default:
		return nil, fmt.Errorf("未知宿主 %q", hostType)
	}
	if clear == (strings.TrimSpace(path) != "") {
		return nil, fmt.Errorf("请明确指定安装路径或清除路径，两者只能选一项")
	}
	if key == "extension" {
		key = "vscode"
	}
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		if c.CustomHostPaths == nil {
			c.CustomHostPaths = map[string]string{}
		}
		if clear {
			delete(c.CustomHostPaths, key)
			return nil
		}
		c.CustomHostPaths[key] = strings.TrimSpace(path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved.CustomHostPaths, nil
}

// ApplyCompressionThreshold 调整压缩开关、工作上限和 token 阈值；官方模型与 BYOK 绑定缺失既有策略时按默认参数创建。
func ApplyCompressionThreshold(s *Service, in CompressionInput) error {
	if in.Clear {
		return s.SaveCompressionPolicy(in.TargetType, in.TargetID, nil)
	}
	cfg := s.GetConfig()
	current := findCompression(cfg, in.TargetType, in.TargetID)
	if current == nil {
		switch in.TargetType {
		case model.CompressionTargetOfficialCatalog:
			current = defaultOfficialCompression(s.GetOfficialCatalog(), in.TargetID)
		case model.CompressionTargetProviderBinding:
			current = defaultBindingCompression(cfg, in.TargetID)
			if current == nil {
				return fmt.Errorf("未找到对应的第三方模型绑定 %q", in.TargetID)
			}
		default:
			return fmt.Errorf("该目标还没有压缩策略，请先在模型页创建后再调整阈值")
		}
	}
	next := *current
	model.RepairLegacyZeroedCompressionPolicy(&next)
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
	}
	if in.MaxTokenLimit != nil {
		next.MaxTokenLimit = *in.MaxTokenLimit
	}
	if in.TokenThreshold != nil {
		next.TokenThreshold = *in.TokenThreshold
	}
	if next.Enabled && next.MaxTokenLimit > 0 && next.MaxOutputTokens >= next.MaxTokenLimit {
		next.MaxOutputTokens = max(min(next.MaxOutputTokens, next.MaxTokenLimit/2), 1)
	}
	if next.Enabled && next.TokenThreshold > 0 && next.MaxTokenLimit > 0 && next.TokenThreshold > next.MaxTokenLimit-next.MaxOutputTokens {
		next.TokenThreshold = max(next.MaxTokenLimit-next.MaxOutputTokens, 1)
	}
	return s.SaveCompressionPolicy(in.TargetType, in.TargetID, &next)
}

func defaultBindingCompression(cfg model.AppConfig, bindingID string) *model.ModelCompressionPolicy {
	id := strings.TrimSpace(bindingID)
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID != id {
			continue
		}
		if b.CompressionPolicy != nil {
			p := *b.CompressionPolicy
			model.RepairLegacyZeroedCompressionPolicy(&p)
			return &p
		}
		limit := int64(256_000)
		if b.TokenLimits.ContextWindow != nil && *b.TokenLimits.ContextWindow > 0 {
			limit = max(*b.TokenLimits.ContextWindow/2, 4)
		}
		output := int64(16_384)
		if b.TokenLimits.OutputTokenLimit != nil && *b.TokenLimits.OutputTokenLimit > 0 {
			output = min(*b.TokenLimits.OutputTokenLimit, int64(16_384))
		}
		output = max(min(output, max(limit/2, 1)), 1)
		threshold := max(min((limit*54)/100, limit-output), 1)
		return &model.ModelCompressionPolicy{
			Enabled: true, Strategy: "CHECKPOINT_STRATEGY_SAME_MODEL", MaxOverheadRatio: "0.30", MovingWindowSize: "1",
			UseLastPlannerModel: true, MaxUserRequests: 10, IncludeConversationLog: true, IncludeRunningTaskSnapshots: true,
			IncludeSubagentSnapshots: true, IncludeArtifactSnapshots: true,
			RetryConfig:   model.CustomModelCheckpointRetryConfig{InitialSleepDurationMs: 1000, ExponentialMultiplier: 2},
			MaxTokenLimit: limit, TokenThreshold: threshold, MaxOutputTokens: output,
		}
	}
	return nil
}

func defaultOfficialCompression(snap model.OfficialCatalogSnapshot, targetID string) *model.ModelCompressionPolicy {
	norm := model.NormalizeModelID(targetID)
	limit := int64(256_000)
	output := int64(16_384)
	for _, m := range snap.Models {
		if model.NormalizeModelID(m.CatalogModelID) == norm || model.NormalizeModelID(m.RuntimeModelID) == norm {
			if m.CompressionPolicy != nil {
				p := *m.CompressionPolicy
				p.Enabled = true
				return &p
			}
			if m.ContextWindow != nil && *m.ContextWindow > 0 {
				limit = max(*m.ContextWindow/2, 4)
			}
			if m.OutputTokenLimit != nil && *m.OutputTokenLimit > 0 {
				output = min(*m.OutputTokenLimit, int64(16_384))
			}
			break
		}
	}
	output = max(min(output, max(limit/2, 1)), 1)
	threshold := max(min((limit*54)/100, limit-output), 1)
	return &model.ModelCompressionPolicy{
		Enabled: true, Strategy: "CHECKPOINT_STRATEGY_SAME_MODEL", MaxOverheadRatio: "0.30", MovingWindowSize: "1",
		UseLastPlannerModel: true, MaxUserRequests: 10, IncludeConversationLog: true, IncludeRunningTaskSnapshots: true,
		IncludeSubagentSnapshots: true, IncludeArtifactSnapshots: true,
		RetryConfig:   model.CustomModelCheckpointRetryConfig{InitialSleepDurationMs: 1000, ExponentialMultiplier: 2},
		MaxTokenLimit: limit, TokenThreshold: threshold, MaxOutputTokens: output,
	}
}

// ApplyCatalogSource 设置官方目录使用的宿主和账号。空账号表示跟随宿主当前登录账号。
func ApplyCatalogSource(s *Service, host, account string, clearAccount bool) error {
	if strings.TrimSpace(host) != "" {
		if err := s.SetOfficialCatalogHost(host); err != nil {
			return err
		}
	}
	if clearAccount {
		return s.SetOfficialCatalogAccount("")
	}
	if strings.TrimSpace(account) == "" {
		return nil
	}
	acc, err := findControlAccount(s, account)
	if err != nil {
		return err
	}
	return s.SetOfficialCatalogAccount(acc.ID)
}

// ApplyAccountMeta 更新主号、置顶、手动禁用、标签、备注或 Ultra 档位。
func ApplyAccountMeta(s *Service, target string, primary, pin, disabled *bool, tags *[]string, note *string, tier *string) (model.ControlAccountSummary, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	if primary != nil && !*primary {
		return model.ControlAccountSummary{}, fmt.Errorf("请选择另一个账号设为主号")
	}
	if tier != nil {
		if _, ok := model.NormalizeUltraTier(*tier); !ok {
			return model.ControlAccountSummary{}, fmt.Errorf("Ultra 档位仅支持 5x、20x 或空串")
		}
	}
	if primary != nil && !acc.IsActive {
		if err := s.SetPrimaryAccount(acc.ID); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	if pin != nil && acc.IsPinned != *pin {
		if err := s.TogglePinAccount(acc.ID); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	if disabled != nil && acc.Disabled != *disabled {
		if err := s.SetAccountDisabled(acc.ID, *disabled); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	if tags != nil {
		text := controlAccountNote(acc.CustomNote)
		if note != nil {
			text = *note
		}
		err = s.UpdateAccountTags(acc.ID, *tags, text)
	} else if note != nil {
		err = s.UpdateAccountNote(acc.ID, *note)
	}
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	if tier != nil {
		if err := s.UpdateAccountUltraTier(acc.ID, *tier); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	return accountSummaryByID(s, acc.ID)
}

// ApplyHUDModel 只改提示词优化模型，不改变 HUD 开关。
func ApplyHUDModel(s *Service, modelID string) (model.ComposerHUDConfig, error) {
	cfg, err := s.GetComposerConfig()
	if err != nil {
		return model.ComposerHUDConfig{}, err
	}
	cfg.OptimizeModel = strings.TrimSpace(modelID)
	if err := s.SaveComposerConfig(cfg); err != nil {
		return model.ComposerHUDConfig{}, err
	}
	return s.GetComposerConfig()
}

// ToggleOfficialModels 启用或停用一组官方模型。
func ToggleOfficialModels(s *Service, modelIDs []string, enable bool) error {
	return s.ToggleOfficialModelGroup(modelIDs, enable)
}

// FindAccount 按账号 ID 或邮箱查找账号，供控制面刷新额度使用。
func FindAccount(s *Service, target string) (model.AccountInfo, error) {
	return findControlAccount(s, target)
}

func findControlAccount(s *Service, target string) (model.AccountInfo, error) {
	needle := strings.TrimSpace(target)
	if needle == "" || s == nil {
		return model.AccountInfo{}, fmt.Errorf("请指定账号 ID 或邮箱")
	}
	for _, acc := range s.GetAccounts() {
		if acc.ID == needle || strings.EqualFold(strings.TrimSpace(acc.Profile.Email), needle) {
			return acc, nil
		}
	}
	return model.AccountInfo{}, fmt.Errorf("找不到账号 %q", target)
}

func accountSummaryByID(s *Service, id string) (model.ControlAccountSummary, error) {
	for _, item := range BuildControlAccounts(s) {
		if item.ID == id {
			return item, nil
		}
	}
	return model.ControlAccountSummary{}, fmt.Errorf("账号已更新，但读取摘要失败")
}

func findCompression(cfg model.AppConfig, targetType, targetID string) *model.ModelCompressionPolicy {
	for _, item := range cfg.CompressionPolicyAssignments {
		if string(item.TargetType) == targetType && item.TargetID == targetID {
			policy := item.Policy
			return &policy
		}
	}
	return nil
}
