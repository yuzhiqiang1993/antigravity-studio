package service

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/controlplane"
)

func (s *StudioService) control() *controlplane.Service {
	if s == nil {
		return nil
	}
	return &controlplane.Service{
		API: s, Paths: s.paths, Accounts: s.accountStore, Activity: s.activityStore, Config: s.configStore, Clients: s.clientRegistry,
		OAuth: &s.controlOAuth, Tasks: &s.lifecycle, GatewayPort: s.gatewayPort,
		GatewayRunning: func() bool { return s.proxyServer != nil && s.proxyServer.IsRunning() },
		UpdateConfig:   s.updateConfig,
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

// BuildControlAccounts 返回全脱敏的账号与双池配额摘要（不含任何 OAuth Token）。
func BuildControlAccounts(s *StudioService) []model.ControlAccountSummary {
	return controlplane.BuildControlAccounts(s.control())
}

// BuildControlHosts 返回四个宿主的精简状态、冲突标记与 CLI 启动命令。
func BuildControlHosts(s *StudioService, fresh bool) []model.ControlHostSummary {
	return controlplane.BuildControlHosts(s.control(), fresh)
}

// BuildControlBYOKProviders 返回全脱敏的 BYOK 服务商与已绑定模型列表（严禁返回明文 API Key）。
func BuildControlBYOKProviders(s *StudioService) []model.ControlBYOKProviderSummary {
	return controlplane.BuildControlBYOKProviders(s.control())
}

// BuildControlStatus 一次性聚合面向外部 AI 的全局只读状态快照（全脱敏）。
func BuildControlStatus(s *StudioService) model.ControlStatusSnapshot {
	return controlplane.BuildControlStatus(s.control())
}

// BuildControlDoctor 运行面向外部 AI 排障的综合网络、宿主与脱敏异常日志体检。
func BuildControlDoctor(s *StudioService, hostType string) model.ControlDoctorReport {
	return controlplane.BuildControlDoctor(s.control(), hostType)
}

// ApplyControlRelayConfig 在后端自动持有最新 ConfigRevision 执行账号池调度局部更新。
func ApplyControlRelayConfig(
	s *StudioService,
	enabled *bool,
	strategy *string,
	minPercent *int,
	cooldownSec *int,
	excludeIDs *[]string,
) (model.AccountPoolRelayConfig, error) {
	return controlplane.ApplyControlRelayConfig(s.control(), enabled, strategy, minPercent, cooldownSec, excludeIDs)
}

// StartControlOAuth 启动 Google OAuth 流程供外部 AI 使用，支持可选阻塞等待，且超时后保留后台监听不中断。
func StartControlOAuth(s *StudioService, openBrowser bool, waitSeconds int) (model.ControlOAuthStatus, error) {
	return controlplane.StartControlOAuth(s.control(), openBrowser, waitSeconds)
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

// QuickUpsertBYOKProvider 为外部 AI 提供一键添加/更新 BYOK 服务商与模型的复合能力。
// 内部完整复用 SaveProviderWithBindings 管线，自动生成绑定、路由变体、运行期槽位与默认压缩策略。
func QuickUpsertBYOKProvider(s *StudioService, req model.ControlBYOKUpsertRequest) (*model.ControlBYOKUpsertResult, error) {
	return controlplane.QuickUpsertBYOKProvider(s.control(), req)
}
