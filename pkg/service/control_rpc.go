package service

import (
	"errors"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/controlplane"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (s *StudioService) control() *controlplane.Service {
	if s == nil {
		return nil
	}
	if s.controlSvc != nil {
		return s.controlSvc
	}
	return s.buildControlService()
}

func (s *StudioService) buildControlService() *controlplane.Service {
	if s == nil {
		return nil
	}
	return &controlplane.Service{
		API: s, Paths: s.paths, Accounts: s.accountStore, Activity: s.activityStore, Config: s.configStore, Clients: s.clientRegistry,
		OAuth: &s.controlOAuth, Tasks: &s.lifecycle, GatewayPort: s.gatewayPort,
		DisplayWindows: pool.DisplayQuotaWindows,
		EligibleMember: EligibleRelayMember,
		GatewayRunning: func() bool { return s.proxyServer != nil && s.proxyServer.IsRunning() },
		UpdateConfig:   s.updateConfig,
		UpdateGeneral:  s.settings().UpdateDesktopSettings,
		AfterGeneralPatch: func(pricingChanged, retentionChanged, shortcutsChanged bool) {
			if pricingChanged && s.proxyServer != nil {
				_, _ = s.pricing.Reload()
			}
			if retentionChanged {
				s.usageReports().Prune()
			}
			if shortcutsChanged {
				if hook := s.desktopHostBridge().SyncGlobalShortcuts; hook != nil {
					snap := s.configStore.ReadOnlySnapshot()
					hook(snap.GlobalShowWindowShortcut, snap.GlobalToggleTrayShortcut, model.NormalizeStudioLanguage(snap.Language))
				}
			}
		},
		UpdateAccountMeta: s.accounts().UpdateMetadata,
		SaveAccountProxy: func(id string, cfg *model.AccountProxyConfig, before *model.AccountInfo) error {
			return s.accounts().UpdateAccountProxyConfigIfCurrent(id, cfg, before)
		},
		Hooks: func() controlplane.Hooks {
			b := s.desktopHostBridge()
			return controlplane.Hooks{
				LocalControlStatus:      b.LocalControlStatus,
				SetLocalControlEnabled:  b.SetLocalControlEnabled,
				RotateLocalControlToken: b.RotateLocalControlToken,
			}
		},
		EmitAction: func(action, summary, detail string) { EmitExternalControlAction(s, action, summary, detail) },
	}
}

// EmitExternalControlAction 向可见前端窗口推送一条轻量外部 AI 控制操作提示。
func EmitExternalControlAction(s *StudioService, action, summary, detail string) {
	if s == nil || s.eventBus == nil || strings.TrimSpace(summary) == "" {
		return
	}
	s.eventBus.EmitExternalControlAction(model.ExternalControlActionEvent{
		Action:    strings.TrimSpace(action),
		Summary:   strings.TrimSpace(summary),
		Detail:    strings.TrimSpace(detail),
		Timestamp: time.Now().UnixMilli(),
	})
}

// GetLocalControlInfo 返回本地 AI 控制面状态、CLI/Skill 安装状态与快捷引导语（不含访问令牌明文）。
func (s *StudioService) GetLocalControlInfo() model.LocalControlInfo {
	return s.control().GetLocalControlInfo()
}

// SetLocalControlEnabled 启用或关闭本机 AI / CLI 控制面并立即启停监听。
func (s *StudioService) SetLocalControlEnabled(enabled bool) (model.LocalControlInfo, error) {
	return s.control().SetLocalControlEnabled(enabled)
}

// RotateLocalControlToken 轮换本地控制面访问令牌并原子刷新 control.json（旧令牌立即失效）。
func (s *StudioService) RotateLocalControlToken() (model.LocalControlInfo, error) {
	return s.control().RotateLocalControlToken()
}

// InstallLocalControlCLI 将 studioctl 包装脚本安装到用户本地可执行目录。
func (s *StudioService) InstallLocalControlCLI() (model.LocalControlInfo, error) {
	return s.control().InstallLocalControlCLI()
}

// InstallLocalControlSkills 将内嵌的 antigravity-studio Skill 安装到指定（或全部已检测到）本机 AI 工具目录。
func (s *StudioService) InstallLocalControlSkills(targetIDs []string) (model.LocalControlInfo, error) {
	return s.control().InstallLocalControlSkills(targetIDs)
}

// UninstallLocalControlSkills 移除指定本机 AI 工具目录中由 Studio 托管的 antigravity-studio Skill。
func (s *StudioService) UninstallLocalControlSkills(targetIDs []string) (model.LocalControlInfo, error) {
	return s.control().UninstallLocalControlSkills(targetIDs)
}

// SyncOutdatedLocalControlAssets 静默更新已安装且过期的 studioctl 与本机助手指南，不覆盖用户自定义文件。
func (s *StudioService) SyncOutdatedLocalControlAssets() (model.LocalControlInfo, error) {
	return s.control().SyncOutdatedLocalControlAssets()
}

// BuildControlAccounts 返回全脱敏的账号与双池配额摘要（不含任何 OAuth Token）。
func BuildControlAccounts(s *StudioService) []model.ControlAccountSummary {
	return controlplane.BuildControlAccounts(s.control())
}

// BuildControlHosts 返回四个宿主的精简状态、冲突标记与 CLI 启动命令。
func BuildControlHosts(s *StudioService, fresh bool) []model.ControlHostSummary {
	return controlplane.BuildControlHosts(s.control(), fresh)
}

func (s *StudioService) controlBYOK() *controlplane.BYOK {
	if s == nil {
		return nil
	}
	return &controlplane.BYOK{
		Config:                       s.configStore,
		FetchProviderModels:          s.FetchProviderModels,
		InspectGoogleCredentialsFile: s.InspectGoogleCredentialsFile,
		TestModelConnection:          s.TestModelConnection,
		SaveModelIfCurrent: func(protocol model.ProviderProtocol, before, binding model.ProviderModelBinding) error {
			return SaveSingleProviderModelIfCurrent(s, protocol, before, binding)
		},
		SaveProviderIfCurrent: func(p model.Provider, bindings []model.ProviderModelBinding, before *model.Provider, original []model.ProviderModelBinding) error {
			return SaveProviderWithBindingsIfCurrent(s, p, bindings, before, original)
		},
	}
}

// BuildControlBYOKProviders 返回全脱敏的 BYOK 服务商与已绑定模型列表（严禁返回明文 API Key）。
func BuildControlBYOKProviders(s *StudioService) []model.ControlBYOKProviderSummary {
	return controlplane.BuildControlBYOKProviders(s.controlBYOK())
}

// BuildControlStatus 一次性聚合面向外部 AI 的全局只读状态快照（全脱敏）。
func BuildControlStatus(s *StudioService) model.ControlStatusSnapshot {
	return controlplane.BuildControlStatus(s.control())
}

// BuildControlDoctor 运行面向外部 AI 排障的综合网络、宿主与脱敏异常日志体检。
func BuildControlDoctor(s *StudioService, hostType string) model.ControlDoctorReport {
	return controlplane.BuildControlDoctor(s.control(), hostType)
}

// MaskControlEmail 对合法账号邮箱做首字母掩码。
func MaskControlEmail(email string) string { return controlplane.MaskControlEmail(email) }

// SanitizeControlEndpoint 剥离端点 URL 敏感部分，仅保留 http/https 的 scheme://host。
func SanitizeControlEndpoint(raw string) string { return controlplane.SanitizeControlEndpoint(raw) }

// SanitizeHostCDPStatuses 清洗宿主 CDP 状态中的本机路径和底层错误。
func SanitizeHostCDPStatuses(hosts []model.HostCDPStatus) []model.HostCDPStatus {
	return controlplane.SanitizeHostCDPStatuses(hosts)
}

// SanitizeUpstreamHealth 清洗上游健康快照中的内部字段与目录账号邮箱。
func SanitizeUpstreamHealth(h model.UpstreamHealthStatus) model.UpstreamHealthStatus {
	return controlplane.SanitizeUpstreamHealth(h)
}

// SanitizeControlModelLabel 过滤模型/供应商名称与 ID 中的疑似凭据或超长文本。
func SanitizeControlModelLabel(raw string, providers ...model.Provider) string {
	return controlplane.SanitizeControlModelLabel(raw, providers...)
}

// DisplayQuotaWindows 返回只读展示窗口，诊断仍使用包含禁用桶的 ControlQuotaWindows。
func DisplayQuotaWindows(snap *model.AccountQuotaSnapshot, family string) (weekly, fiveHour *model.ModelQuotaInfo, skipped bool) {
	return pool.DisplayQuotaWindows(snap, family)
}

// ControlQuotaWindows 复用调度侧窗口筛选，包括旧快照回退。
func ControlQuotaWindows(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	windows := pool.FamilyFiveHourQuotas(snap, family)
	if week := pool.FamilyWeeklyQuota(snap, family); week != nil {
		windows = append(windows, *week)
	}
	return windows
}

// ControlModelAccess 复用调度侧的模型身份和权限判断，凭据仅在服务内参与判定。
func ControlModelAccess(s *StudioService, accountID, modelID string) (string, bool) {
	quotas := s.accountStore.QuotasSnapshotReadOnly()
	snap, ok := quotas[accountID]
	if !ok {
		return "", false
	}
	for _, account := range s.accountStore.AccountsSnapshotReadOnly() {
		if account.ID == accountID {
			return pool.ResolveQuotaScope(s.identities, &snap, modelID, quotas), pool.AccountSupportsModel(s.identities, account, &snap, modelID, quotas)
		}
	}
	return "", false
}

// ControlRelayConfigInput 局部调整调度设置，未传字段保留原值。
type ControlRelayConfigInput = model.ControlRelayConfigInput

// ApplyControlRelayConfig 在后端自动持有最新 ConfigRevision 执行账号池调度局部更新。
func ApplyControlRelayConfig(s *StudioService, in ControlRelayConfigInput) (model.AccountPoolRelayConfig, error) {
	return controlplane.ApplyControlRelayConfig(s.control(), in)
}

// ControlOAuthStartInput 指定外部 AI 登录或补授权的选项。
type ControlOAuthStartInput = controlplane.OAuthStartInput

// StartControlOAuth 启动 Google OAuth 流程供外部 AI 使用，支持可选阻塞等待，且超时后保留后台监听不中断。
func StartControlOAuth(s *StudioService, openBrowser bool, waitSeconds int) (model.ControlOAuthStatus, error) {
	return controlplane.StartControlOAuth(s.control(), openBrowser, waitSeconds)
}

// StartControlOAuthWithOptions 支持指定浏览器环境拉起登录、自动绑定新账号，或对指定账号发起补授权。
func StartControlOAuthWithOptions(s *StudioService, in ControlOAuthStartInput) (model.ControlOAuthStatus, error) {
	return controlplane.StartControlOAuthWithOptions(s.control(), in)
}

// GetControlOAuthStatus 返回最近一次外部 AI OAuth 流程状态。
func GetControlOAuthStatus(s *StudioService) model.ControlOAuthStatus {
	return controlplane.GetControlOAuthStatus(s.control())
}

// SubmitControlOAuthCode 提交浏览器回调 URL 或授权码，完成外部 AI 发起的 OAuth 流程。
func SubmitControlOAuthCode(s *StudioService, rawInput string) (model.ControlOAuthStatus, error) {
	return controlplane.SubmitControlOAuthCode(s.control(), rawInput)
}

// CancelControlOAuth 取消当前进行中的 Google OAuth 授权流程。
func CancelControlOAuth(s *StudioService) model.ControlOAuthStatus {
	return controlplane.CancelControlOAuth(s.control())
}

// ControlAccountProxyInput 是控制面写入账号专属代理的入参。密码不进入响应。
type ControlAccountProxyInput = controlplane.AccountProxyInput

// ControlOutboundProxyInput 是控制面写入全局出站代理的入参。
type ControlOutboundProxyInput = controlplane.OutboundProxyInput

// ControlAccountSwitchInput 指定切号目标和确认过的重启范围。
type ControlAccountSwitchInput struct {
	Target        string
	ApplyIDE      bool
	ApplyAppCLI   bool
	RestartIDE    bool
	RestartApp    bool
	RestartVSCode bool
}

// ControlSubagentPolicyInput 覆盖子代理模型策略。nil 字段保持原值。
type ControlSubagentPolicyInput = controlplane.SubagentPolicyInput

// ControlGuardianPolicyInput 覆盖工具审查模型策略。
type ControlGuardianPolicyInput = controlplane.GuardianPolicyInput

// ControlCompressionInput 调整压缩开关、工作上限和 token 阈值。
type ControlCompressionInput = controlplane.CompressionInput

// ControlTraySettingsInput 局部更新托盘标题配置。
type ControlTraySettingsInput = model.ControlTraySettingsInput

// ControlHostLaunchArgsInput 设置或清除宿主自定义启动参数。
type ControlHostLaunchArgsInput = model.ControlHostLaunchArgsInput

// ControlHostLaunchExclusionsInput 设置宿主启动可移除自动注入项白名单。
type ControlHostLaunchExclusionsInput = model.ControlHostLaunchExclusionsInput

// ControlGeneralSettingsInput 局部更新通用、外观、托盘、通知、日志、性能与启动设置。
type ControlGeneralSettingsInput = model.ControlGeneralSettingsInput

// ApplyControlAccountProxy 设置或清除账号专属代理，响应不含代理密码。
func ApplyControlAccountProxy(s *StudioService, in ControlAccountProxyInput) (model.ControlAccountSummary, error) {
	return controlplane.ApplyAccountProxy(s.control(), in)
}

// TestControlAccountProxy 探测账号专属代理，不保存。
func TestControlAccountProxy(s *StudioService, in ControlAccountProxyInput) (*model.OutboundProxyTestResult, error) {
	return controlplane.TestAccountProxy(s.control(), in)
}

// ApplyControlOutboundProxy 局部更新全局出站代理。
func ApplyControlOutboundProxy(s *StudioService, in ControlOutboundProxyInput) (model.OutboundProxyConfig, error) {
	return controlplane.ApplyOutboundProxy(s.control(), in)
}

// TestControlOutboundProxy 探测尚未保存的全局出站代理。
func TestControlOutboundProxy(s *StudioService, in ControlOutboundProxyInput) (*model.OutboundProxyTestResult, error) {
	return controlplane.TestOutboundProxy(s.control(), in)
}

// SwitchControlAccount 将指定账号切到选定宿主。
func SwitchControlAccount(s *StudioService, in ControlAccountSwitchInput) (*model.AccountSwitchReport, error) {
	return controlplane.SwitchControlAccount(s.control(), controlplane.AccountSwitchInput{
		Target: in.Target, ApplyIDE: in.ApplyIDE, ApplyAppCLI: in.ApplyAppCLI,
		RestartIDE: in.RestartIDE, RestartApp: in.RestartApp, RestartVSCode: in.RestartVSCode,
	})
}

// ApplyControlSubagentPolicy 局部更新子代理模型策略。
func ApplyControlSubagentPolicy(s *StudioService, in ControlSubagentPolicyInput) (model.SubagentModelPolicy, error) {
	return controlplane.ApplySubagentPolicy(s.control(), in)
}

// ApplyControlGuardianPolicy 局部更新工具审查模型策略。
func ApplyControlGuardianPolicy(s *StudioService, in ControlGuardianPolicyInput) (model.PolicyGuardianModelPolicy, error) {
	return controlplane.ApplyGuardianPolicy(s.control(), in)
}

// ApplyControlTitleModel 设置 AI 起名模型。
func ApplyControlTitleModel(s *StudioService, modelID string) error {
	return controlplane.ApplyTitleModel(s.control(), modelID)
}

// ApplyControlLanguage 设置界面语言。
func ApplyControlLanguage(s *StudioService, lang string) error {
	return controlplane.ApplyLanguage(s.control(), lang)
}

// ApplyControlQuotaRefresh 局部更新额度自动刷新。
func ApplyControlQuotaRefresh(s *StudioService, enabled *bool, active, background *int, idle *bool) error {
	return controlplane.ApplyQuotaRefresh(s.control(), enabled, active, background, idle)
}

// ControlQuotaRefreshResult 统一单账号和全部账号的刷新结果，避免控制面响应使用 any。
type ControlQuotaRefreshResult struct {
	Account *model.QuotaRefreshResult           `json:"account,omitempty"`
	All     map[string]model.QuotaRefreshResult `json:"all,omitempty"`
}

// RefreshControlQuota 刷新一个或全部账号额度。
func RefreshControlQuota(s *StudioService, target string) (ControlQuotaRefreshResult, error) {
	return RefreshControlQuotaWithOptions(s, target, false)
}

// RefreshControlQuotaWithOptions 刷新一个或全部账号额度，可选附带真实可用性探测。
func RefreshControlQuotaWithOptions(s *StudioService, target string, checkAvailability bool) (ControlQuotaRefreshResult, error) {
	if strings.TrimSpace(target) == "" {
		all, err := s.RefreshQuotasWithOptions(checkAvailability)
		return ControlQuotaRefreshResult{All: all}, err
	}
	acc, err := controlplane.FindAccount(s.control(), target)
	if err != nil {
		return ControlQuotaRefreshResult{}, err
	}
	one, err := s.RefreshAccountQuotaWithOptions(acc.ID, checkAvailability)
	return ControlQuotaRefreshResult{Account: one}, err
}

type (
	ControlAvailabilitySummary          = controlplane.AvailabilitySummary
	ControlWakeItemSummary              = controlplane.WakeItemSummary
	ControlWakeProgressSummary          = controlplane.WakeProgressSummary
	ControlWakeStartInput               = controlplane.WakeStartInput
	ControlClaudeScreeningStatusSummary = controlplane.ClaudeScreeningStatusSummary
	ControlClaudeScreeningStartInput    = controlplane.ClaudeScreeningStartInput
)

// CheckControlAccountAvailability 对指定账号执行真实在线可用性探测并返回脱敏结果。
func CheckControlAccountAvailability(s *StudioService, target string) (ControlAvailabilitySummary, error) {
	return controlplane.CheckAccountAvailability(s.control(), target)
}

// ClaimControlBankedQuotaReset 核销指定账号的预存配额重置券。
func ClaimControlBankedQuotaReset(s *StudioService, target, resetID string) (model.ControlAccountSummary, error) {
	return controlplane.ClaimBankedQuotaReset(s.control(), target, resetID)
}

// RevokeControlAccountToken 远程撤销指定账号的 Google 授权并清理本机凭据。
func RevokeControlAccountToken(s *StudioService, target string) (*model.RevokeRefreshTokenResult, error) {
	return controlplane.RevokeAccountToken(s.control(), target)
}

// GetControlWakeProgress 返回脱敏后的批量唤醒进度。
func GetControlWakeProgress(s *StudioService) ControlWakeProgressSummary {
	return controlplane.GetWakeProgress(s.control())
}

// QuickControlWakeAccount 对单个账号执行快捷唤醒。
func QuickControlWakeAccount(s *StudioService, target string, targets []string, prompt string) (ControlWakeItemSummary, error) {
	return controlplane.QuickWakeAccount(s.control(), target, targets, prompt)
}

// StartControlBatchWake 启动批量账号唤醒。
func StartControlBatchWake(s *StudioService, in ControlWakeStartInput) (ControlWakeProgressSummary, error) {
	return controlplane.StartBatchWake(s.control(), in)
}

// StopControlWake 停止指定单号或批量唤醒任务。
func StopControlWake(s *StudioService, target string) (ControlWakeProgressSummary, error) {
	return controlplane.StopWake(s.control(), target)
}

// GetControlClaudeScreeningStatus 返回可选模型列表与当前脱敏 Claude 筛查进度。
func GetControlClaudeScreeningStatus(s *StudioService) ControlClaudeScreeningStatusSummary {
	return controlplane.GetClaudeScreeningStatus(s.control())
}

// StartControlClaudeScreening 启动批量 Claude 可用性筛查。
func StartControlClaudeScreening(s *StudioService, in ControlClaudeScreeningStartInput) (ControlClaudeScreeningStatusSummary, error) {
	return controlplane.StartClaudeScreening(s.control(), in)
}

// StopControlClaudeScreening 停止运行中的 Claude 筛查。
func StopControlClaudeScreening(s *StudioService) ControlClaudeScreeningStatusSummary {
	return controlplane.StopClaudeScreening(s.control())
}

// ApplyControlClaudeScreening 将已完成筛查结果写回账号池。
func ApplyControlClaudeScreening(s *StudioService) (int, ControlClaudeScreeningStatusSummary, error) {
	return controlplane.ApplyClaudeScreening(s.control())
}

// ApplyControlHostPath 设置或清除宿主自定义安装路径。
func ApplyControlHostPath(s *StudioService, hostType, path string, clear bool) (map[string]string, error) {
	return controlplane.ApplyHostPath(s.control(), hostType, path, clear)
}

// ApplyControlCompression 调整已有压缩策略的开关和 token 阈值。
func ApplyControlCompression(s *StudioService, in ControlCompressionInput) error {
	return controlplane.ApplyCompressionThreshold(s.control(), in)
}

// ApplyControlCatalogSource 设置官方目录宿主和账号。
func ApplyControlCatalogSource(s *StudioService, host, account string, clearAccount bool) error {
	return controlplane.ApplyCatalogSource(s.control(), host, account, clearAccount)
}

// ApplyControlAccountMeta 更新主号、置顶、手动禁用、标签、备注或 Ultra 档位。
func ApplyControlAccountMeta(s *StudioService, target string, primary, pin, disabled *bool, tags *[]string, note *string, tier *string) (model.ControlAccountSummary, error) {
	return controlplane.ApplyAccountMeta(s.control(), target, primary, pin, disabled, tags, note, tier)
}

// ApplyControlGeneralSettings 局部更新通用、外观动效、托盘、通知、更新偏好、日志、性能与宿主启动配置。
func ApplyControlGeneralSettings(s *StudioService, in ControlGeneralSettingsInput) error {
	return controlplane.ApplyGeneralSettings(s.control(), in)
}

// ApplyControlSingleBYOKModel 局部更新单个已保存 BYOK 绑定的元信息、上下文上限、能力与思考档位。
func ApplyControlSingleBYOKModel(s *StudioService, req model.ControlBYOKModelUpdateRequest) (model.ControlBYOKModelSummary, error) {
	return controlplane.ApplySingleBYOKModel(s.controlBYOK(), req)
}

// ControlPoolQuota 返回脱敏的账号池双池聚合余量摘要（不含其他成员身份或凭据）。
func ControlPoolQuota(s *StudioService) *model.ComposerHUDPoolQuota {
	if s == nil {
		return nil
	}
	return DesktopPoolQuota(s)
}

// ApplyControlHUDModel 设置提示词优化模型。
func ApplyControlHUDModel(s *StudioService, modelID string) (model.ComposerHUDConfig, error) {
	return controlplane.ApplyHUDModel(s.control(), modelID)
}

// ToggleControlOfficialModels 启用或停用官方模型。
func ToggleControlOfficialModels(s *StudioService, modelIDs []string, enable bool) error {
	return controlplane.ToggleOfficialModels(s.control(), modelIDs, enable)
}

// FetchControlBYOKModels 刷新已有服务商的模型目录，不保存服务商或绑定。
func FetchControlBYOKModels(s *StudioService, providerID string) ([]model.DiscoveredModelInfo, error) {
	return controlplane.FetchBYOKModels(s.controlBYOK(), providerID)
}

// QuickUpsertBYOKProvider 为外部 AI 提供一键添加/更新 BYOK 服务商与模型的复合能力。
// 内部完整复用 SaveProviderWithBindings 管线，自动生成绑定、路由变体、运行期槽位与默认压缩策略。
func QuickUpsertBYOKProvider(s *StudioService, req model.ControlBYOKUpsertRequest) (*model.ControlBYOKUpsertResult, error) {
	return controlplane.QuickUpsertBYOKProvider(s.controlBYOK(), req)
}

// LookupControlSuccess 查询接入后的实际请求，无须发起计费测试。
func LookupControlSuccess(s *StudioService, host, modelID string, since int64) (*model.ActivityLog, error) {
	if s == nil || s.activityStore == nil {
		return nil, errors.New("活动日志未初始化")
	}
	return s.activityStore.LastChatSuccess(host, modelID, since)
}

// LookupControlFailure 复用已打开的活动日志库，不增加桌面 RPC。
func LookupControlFailure(s *StudioService, id, host, modelID string) (*store.ActivityFailure, error) {
	if s == nil || s.activityStore == nil {
		return nil, errors.New("活动日志库不可用")
	}
	return s.activityStore.LookupActivityFailure(id, host, modelID)
}
