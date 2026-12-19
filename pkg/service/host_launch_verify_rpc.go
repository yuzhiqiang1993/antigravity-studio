package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
)

const hostLaunchVerifyTimeout = 15 * time.Second

// GetHostLaunchPreview 返回通过 Studio 启动指定宿主时将自动附加的命令行参数与环境变量预览。
func (s *StudioService) GetHostLaunchPreview(hostType string) (*model.HostLaunchPreview, error) {
	pm := s.processManager
	hostroute.SyncLaunchConfig(pm, s.configStore)
	ctx := s.operationContext()
	cfg := model.AppConfig{}
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	proxyEnabled := cfg.IsHostLaunchProxyEnvEnabled()
	targets := network.HostLaunchProxyTargets{Status: network.HostLaunchProxyStatusDisabled}
	if proxyEnabled {
		targets = network.ResolveHostLaunchProxyTargets(ctx, cfg.OutboundProxy, cfg.EffectiveGoProxyPort())
	}
	preview := pm.PreviewHostLaunchContext(ctx, model.HostType(hostType), proxyEnabled, targets.HTTPProxyURL, targets.HTTPSProxyURL, targets.Status)
	return &preview, nil
}

// VerifyHostLaunchConfig 对通过 Studio 启动宿主时的路径、参数、回环放行、透传代理和 Google OAuth 认证链路执行一键真实探测。
// hostType 为空时执行网络页的全局透传环境校验；非空时同时校验该宿主的安装路径和自定义参数。
func (s *StudioService) VerifyHostLaunchConfig(hostType string) (*model.HostLaunchVerificationResult, error) {
	pm := s.processManager
	hostroute.SyncLaunchConfig(pm, s.configStore)

	ctx, cancel := context.WithTimeout(s.operationContext(), hostLaunchVerifyTimeout)
	defer cancel()

	cfg := model.AppConfig{}
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

	proxyEnabled := cfg.IsHostLaunchProxyEnvEnabled()
	targets := network.HostLaunchProxyTargets{Status: network.HostLaunchProxyStatusDisabled}
	if proxyEnabled {
		s.clientRegistry.InvalidateSystemProxyCache()
		targets = network.ResolveHostLaunchProxyTargets(ctx, cfg.OutboundProxy, cfg.EffectiveGoProxyPort())
	}

	trimmedHost := strings.TrimSpace(hostType)
	previewHost := model.HostTypeApp
	if trimmedHost != "" {
		previewHost = model.HostType(trimmedHost)
	}
	preview := pm.PreviewHostLaunchContext(ctx, previewHost, proxyEnabled, targets.HTTPProxyURL, targets.HTTPSProxyURL, targets.Status)

	effectiveTargets := targets
	if trimmedHost != "" {
		effectiveTargets = network.ApplyHostLaunchProxyExclusions(
			targets,
			model.HostLaunchInjectionExcluded(cfg.HostLaunchExcludedInjections, previewHost, model.HostLaunchInjectionEnvHTTPProxy),
			model.HostLaunchInjectionExcluded(cfg.HostLaunchExcludedInjections, previewHost, model.HostLaunchInjectionEnvHTTPSProxy),
		)
	}

	checks := make([]model.HostLaunchCheckItem, 0, 4)
	if trimmedHost != "" {
		checks = append(checks, verifyHostInstallAndArgs(ctx, preview.HostType, cfg))
	}

	noProxy := extractPreviewEnv(preview.AutoEnv, "NO_PROXY")
	if noProxy == "" {
		noProxy = network.LookupHostLaunchNoProxyEnv()
	}
	gatewayEndpoint := extractPreviewEnv(preview.AutoEnv, model.CloudCodeURLEnv)
	if trimmedHost == "" && gatewayEndpoint == "" {
		if port := s.gatewayPort(); port > 0 {
			gatewayEndpoint = model.LoopbackHTTPURL(port)
		}
	}

	networkChecks := network.VerifyHostLaunchProxy(ctx, effectiveTargets, noProxy, gatewayEndpoint, outboundProbe(s))
	checks = append(checks, networkChecks...)

	overall, summary := summarizeHostLaunchVerification(checks, effectiveTargets)
	return &model.HostLaunchVerificationResult{
		HostType: trimmedHost,
		Overall:  overall,
		Summary:  summary,
		Preview:  preview,
		Checks:   checks,
	}, nil
}

func verifyHostInstallAndArgs(ctx context.Context, hostType model.HostType, cfg model.AppConfig) model.HostLaunchCheckItem {
	customPath := lookupHostConfigValue(cfg.CustomHostPaths, hostType)
	installation, err := host.ResolveHostInstallation(ctx, hostType, customPath)
	if err != nil {
		return model.HostLaunchCheckItem{
			ID:      "host_path",
			Status:  "fail",
			Summary: "找不到宿主程序",
			Detail:  err.Error(),
		}
	}
	customArgs := lookupHostConfigValue(cfg.CustomHostLaunchArgs, hostType)
	if hostType != model.HostTypeCLI && strings.TrimSpace(customArgs) != "" {
		if _, parseErr := model.ParseHostLaunchArgs(customArgs); parseErr != nil {
			return model.HostLaunchCheckItem{
				ID:      "host_path",
				Status:  "fail",
				Summary: "启动参数格式不对",
				Detail:  parseErr.Error(),
			}
		}
	}
	return model.HostLaunchCheckItem{
		ID:      "host_path",
		Status:  "ok",
		Summary: installation.Root,
		Detail:  "路径存在，启动参数格式没问题",
	}
}

func lookupHostConfigValue(values map[string]string, hostType model.HostType) string {
	if len(values) == 0 {
		return ""
	}
	if v := strings.TrimSpace(values[string(hostType)]); v != "" {
		return v
	}
	if hostType == model.HostTypeExtension {
		return strings.TrimSpace(values[string(model.HostTypeVSCode)])
	}
	if hostType == model.HostTypeVSCode {
		return strings.TrimSpace(values[string(model.HostTypeExtension)])
	}
	return ""
}

func extractPreviewEnv(items []model.HostLaunchEnvItem, key string) string {
	for _, item := range items {
		if strings.EqualFold(item.Key, key) {
			return strings.TrimSpace(item.Value)
		}
	}
	return ""
}

func summarizeHostLaunchVerification(checks []model.HostLaunchCheckItem, targets network.HostLaunchProxyTargets) (string, string) {
	var failItem *model.HostLaunchCheckItem
	var warnItem *model.HostLaunchCheckItem
	for i := range checks {
		switch checks[i].Status {
		case "fail":
			if failItem == nil {
				failItem = &checks[i]
			}
		case "warn":
			if warnItem == nil {
				warnItem = &checks[i]
			}
		}
	}
	if failItem != nil {
		return "fail", failItem.Summary
	}
	if warnItem != nil {
		return "warn", warnItem.Summary
	}
	if targets.Status == network.HostLaunchProxyStatusInjected {
		primary := targets.HTTPSProxyURL
		if primary == "" {
			primary = targets.HTTPProxyURL
		}
		return "ok", fmt.Sprintf("检测通过 · 代理 %s 可用", primary)
	}
	return "ok", "检测通过 · 回环直连与 Google 登录都正常"
}
