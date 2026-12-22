package controlplane

import (
	"fmt"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountProxyInput 是控制面写入账号专属代理的入参。密码不进入响应。
type AccountProxyInput struct {
	Target      string
	Enabled     bool
	Protocol    string
	Host        string
	Port        int
	Username    string
	Password    string
	PasswordEnv string
}

// OutboundProxyInput 是控制面写入全局出站代理的入参。
type OutboundProxyInput struct {
	Mode        string
	Protocol    string
	Host        string
	Port        int
	Fallback    *bool
	Username    string
	Password    string
	PasswordEnv string
	ClearAuth   bool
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
	Mode      *string
	ModelID   *string
	RoleRules *[]model.SubagentRoleRule
}

// GuardianPolicyInput 覆盖工具审查模型策略。
type GuardianPolicyInput struct {
	Mode    *string
	ModelID *string
}

// CompressionInput 只改压缩阈值，其余策略字段保持原值。
type CompressionInput struct {
	TargetType     string
	TargetID       string
	Enabled        *bool
	TokenThreshold *int64
	Clear          bool
}

// ApplyAccountProxy 设置或清除账号专属代理，并返回脱敏后的账号摘要。
func ApplyAccountProxy(s *Service, in AccountProxyInput) (model.ControlAccountSummary, error) {
	acc, err := findControlAccount(s, in.Target)
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	var cfg *model.AccountProxyConfig
	if in.Enabled {
		pass, err := resolveSecret(in.Password, in.PasswordEnv)
		if err != nil {
			return model.ControlAccountSummary{}, err
		}
		cfg = &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocol(in.Protocol),
			Host:     in.Host,
			Port:     in.Port,
		}
		if user := strings.TrimSpace(in.Username); user != "" {
			cfg.Username = &user
			if pass != "" {
				cfg.Password = &pass
			}
		}
	}
	if err := s.UpdateAccountProxyConfig(acc.ID, cfg); err != nil {
		return model.ControlAccountSummary{}, err
	}
	return accountSummaryByID(s, acc.ID)
}

// TestAccountProxy 探测账号专属代理，不保存。
func TestAccountProxy(s *Service, in AccountProxyInput) (*model.OutboundProxyTestResult, error) {
	acc, err := findControlAccount(s, in.Target)
	if err != nil {
		return nil, err
	}
	pass, err := resolveSecret(in.Password, in.PasswordEnv)
	if err != nil {
		return nil, err
	}
	cfg := model.AccountProxyConfig{
		Enabled:  true,
		Protocol: model.OutboundProxyProtocol(in.Protocol),
		Host:     in.Host,
		Port:     in.Port,
	}
	if user := strings.TrimSpace(in.Username); user != "" {
		cfg.Username = &user
		if pass != "" {
			cfg.Password = &pass
		}
	}
	return s.TestAccountProxy(acc.ID, cfg)
}

// ApplyOutboundProxy 局部更新全局出站代理。
func ApplyOutboundProxy(s *Service, in OutboundProxyInput) (model.OutboundProxyConfig, error) {
	cfg := s.GetConfig()
	next := cfg.OutboundProxy
	if mode := strings.TrimSpace(in.Mode); mode != "" {
		next.Mode = model.OutboundProxyMode(strings.ToLower(mode))
	}
	if proto := strings.TrimSpace(in.Protocol); proto != "" {
		next.Protocol = model.OutboundProxyProtocol(strings.ToLower(proto))
	}
	if strings.TrimSpace(in.Host) != "" {
		next.Host = strings.TrimSpace(in.Host)
	}
	if in.Port > 0 {
		next.Port = in.Port
	}
	if in.Fallback != nil {
		next.FallbackToDirect = *in.Fallback
	}
	if in.ClearAuth {
		next.Auth = nil
	}
	pass, err := resolveSecret(in.Password, in.PasswordEnv)
	if err != nil {
		return model.OutboundProxyConfig{}, err
	}
	if user := strings.TrimSpace(in.Username); user != "" {
		next.Auth = &model.ProxyAuth{Username: user, Password: pass}
	}
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		c.OutboundProxy = next
		return nil
	})
	if err != nil {
		return model.OutboundProxyConfig{}, err
	}
	return saved.OutboundProxy, nil
}

// TestOutboundProxy 探测一份尚未保存的全局出站代理配置。
func TestOutboundProxy(s *Service, in OutboundProxyInput) (*model.OutboundProxyTestResult, error) {
	cfg, err := draftOutbound(s, in)
	if err != nil {
		return nil, err
	}
	return s.TestOutboundProxy(cfg)
}

func draftOutbound(s *Service, in OutboundProxyInput) (model.OutboundProxyConfig, error) {
	next := s.GetConfig().OutboundProxy
	if mode := strings.TrimSpace(in.Mode); mode != "" {
		next.Mode = model.OutboundProxyMode(strings.ToLower(mode))
	}
	if proto := strings.TrimSpace(in.Protocol); proto != "" {
		next.Protocol = model.OutboundProxyProtocol(strings.ToLower(proto))
	}
	if strings.TrimSpace(in.Host) != "" {
		next.Host = strings.TrimSpace(in.Host)
	}
	if in.Port > 0 {
		next.Port = in.Port
	}
	pass, err := resolveSecret(in.Password, in.PasswordEnv)
	if err != nil {
		return model.OutboundProxyConfig{}, err
	}
	if user := strings.TrimSpace(in.Username); user != "" {
		next.Auth = &model.ProxyAuth{Username: user, Password: pass}
	}
	return next, nil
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

// ApplySubagentPolicy 局部更新子代理模型策略。
func ApplySubagentPolicy(s *Service, in SubagentPolicyInput) (model.SubagentModelPolicy, error) {
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		next := c.SubagentModelPolicy
		if in.Mode != nil {
			next.Mode = model.SubagentModelMode(strings.TrimSpace(*in.Mode))
		}
		if in.ModelID != nil {
			id := strings.TrimSpace(*in.ModelID)
			if id == "" {
				next.ModelID = nil
			} else {
				next.ModelID = &id
			}
		}
		if in.RoleRules != nil {
			next.RoleRules = *in.RoleRules
		}
		c.SubagentModelPolicy = next
		return nil
	})
	if err != nil {
		return model.SubagentModelPolicy{}, err
	}
	return saved.SubagentModelPolicy, nil
}

// ApplyGuardianPolicy 局部更新工具审查模型策略。
func ApplyGuardianPolicy(s *Service, in GuardianPolicyInput) (model.PolicyGuardianModelPolicy, error) {
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		next := c.PolicyGuardianModelPolicy
		if in.Mode != nil {
			next.Mode = model.SubagentModelMode(strings.TrimSpace(*in.Mode))
		}
		if in.ModelID != nil {
			id := strings.TrimSpace(*in.ModelID)
			if id == "" {
				next.ModelID = nil
			} else {
				next.ModelID = &id
			}
		}
		c.PolicyGuardianModelPolicy = next
		return nil
	})
	if err != nil {
		return model.PolicyGuardianModelPolicy{}, err
	}
	return saved.PolicyGuardianModelPolicy, nil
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
	if key == "extension" {
		key = "vscode"
	}
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		if c.CustomHostPaths == nil {
			c.CustomHostPaths = map[string]string{}
		}
		if clear || strings.TrimSpace(path) == "" {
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

// ApplyCompressionThreshold 只调整压缩开关和 token 阈值，找不到现有策略时拒绝从零创建。
func ApplyCompressionThreshold(s *Service, in CompressionInput) error {
	if in.Clear {
		return s.SaveCompressionPolicy(in.TargetType, in.TargetID, nil)
	}
	current := findCompression(s.GetConfig(), in.TargetType, in.TargetID)
	if current == nil {
		return fmt.Errorf("该目标还没有压缩策略，请先在模型页创建后再调整阈值")
	}
	next := *current
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
	}
	if in.TokenThreshold != nil {
		next.TokenThreshold = *in.TokenThreshold
	}
	return s.SaveCompressionPolicy(in.TargetType, in.TargetID, &next)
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

// ApplyAccountMeta 更新主号、置顶、标签、备注或 Ultra 档位。
func ApplyAccountMeta(s *Service, target string, primary, pin *bool, tags *[]string, note *string, tier *string) (model.ControlAccountSummary, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	if primary != nil && *primary {
		if err := s.SetPrimaryAccount(acc.ID); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	if pin != nil {
		current := accountByID(s, acc.ID)
		if current.IsPinned != *pin {
			if err := s.TogglePinAccount(acc.ID); err != nil {
				return model.ControlAccountSummary{}, err
			}
		}
	}
	if tags != nil {
		existing := controlAccountNote(accountByID(s, acc.ID).CustomNote)
		if err := s.UpdateAccountTags(acc.ID, *tags, existing); err != nil {
			return model.ControlAccountSummary{}, err
		}
	}
	if note != nil {
		if err := s.UpdateAccountNote(acc.ID, *note); err != nil {
			return model.ControlAccountSummary{}, err
		}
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

func accountByID(s *Service, id string) model.AccountInfo {
	for _, acc := range s.GetAccounts() {
		if acc.ID == id {
			return acc
		}
	}
	return model.AccountInfo{}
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

func resolveSecret(direct, envName string) (string, error) {
	if strings.TrimSpace(direct) != "" && strings.TrimSpace(envName) != "" {
		return "", fmt.Errorf("密码只能通过明文参数或环境变量其中一种传入")
	}
	if name := strings.TrimSpace(envName); name != "" {
		value, ok := os.LookupEnv(name)
		if !ok {
			return "", fmt.Errorf("环境变量 %s 不存在", name)
		}
		return value, nil
	}
	return direct, nil
}
