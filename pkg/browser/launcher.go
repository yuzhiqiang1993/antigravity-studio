package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// OpenOptions 定义一次外链打开的完整上下文（优先级：ExplicitTarget > AccountBinding > DefaultTarget > 系统默认）。
type OpenOptions struct {
	Config         model.ExternalBrowserConfig
	ProfilesRoot   string
	AccountID      string
	AccountProxy   *model.AccountProxyConfig
	GlobalOutbound model.OutboundProxyConfig
	ExplicitTarget *model.BrowserLaunchTarget
	DisableFallbk  bool
	// launchProcess 仅供单元测试注入，生产代码始终直接拉起浏览器子进程。
	launchProcess func(exePath string, args []string) error
	// openSystemURL 仅供单元测试注入，生产代码复用 auth.OpenBrowserURL。
	openSystemURL func(context.Context, string) error
}

// ValidateExternalURL 严格仅放行无控制字符的 http/https 链接，防止命令注入。
func ValidateExternalURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("external URL is empty")
	}
	if strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", fmt.Errorf("external URL contains control characters")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	return trimmed, nil
}

// ResolveEffectiveTarget 按「显式覆盖 > 账号绑定 > 全局默认 > 系统默认」顺序解析实际打开目标。
func ResolveEffectiveTarget(cfg model.ExternalBrowserConfig, accountID string, override *model.BrowserLaunchTarget) model.BrowserLaunchTarget {
	if override != nil {
		if norm, err := model.NormalizeBrowserLaunchTarget(*override); err == nil {
			return norm
		}
	}
	if trimmedID := strings.TrimSpace(accountID); trimmedID != "" && cfg.AccountBindings != nil {
		if bound, ok := cfg.AccountBindings[trimmedID]; ok {
			if norm, err := model.NormalizeBrowserLaunchTarget(bound); err == nil {
				return norm
			}
		}
	}
	return cfg.EffectiveDefaultTarget()
}

// OpenURL 统一按配置目标拉起浏览器打开外部链接，失败时按需明确回退系统默认浏览器。
func OpenURL(ctx context.Context, rawURL string, opts OpenOptions) (model.ExternalURLOpenResult, error) {
	targetURL, err := ValidateExternalURL(rawURL)
	if err != nil {
		return model.ExternalURLOpenResult{}, err
	}
	systemOpener := opts.openSystemURL
	if systemOpener == nil {
		systemOpener = auth.OpenBrowserURL
	}
	target := ResolveEffectiveTarget(opts.Config, opts.AccountID, opts.ExplicitTarget)
	if target.Mode == model.BrowserTargetSystemDefault {
		if err := systemOpener(ctx, targetURL); err != nil {
			return model.ExternalURLOpenResult{}, err
		}
		return model.ExternalURLOpenResult{Opened: true, ResolvedLabel: "system_default"}, nil
	}

	plan, planErr := buildLaunchPlan(target, targetURL, opts)
	if planErr == nil {
		launcher := opts.launchProcess
		if launcher == nil {
			launcher = startDetachedBrowserProcess
		}
		planErr = launcher(plan.exePath, plan.args)
	}
	if planErr == nil {
		return model.ExternalURLOpenResult{
			Opened:             true,
			ResolvedLabel:      plan.label,
			ProxyApplied:       plan.proxyApplied,
			ProxySkippedReason: plan.proxySkippedReason,
		}, nil
	}
	if opts.DisableFallbk {
		return model.ExternalURLOpenResult{}, planErr
	}
	if fbErr := systemOpener(ctx, targetURL); fbErr != nil {
		return model.ExternalURLOpenResult{}, fmt.Errorf("browser launch failed (%v) and fallback failed: %w", planErr, fbErr)
	}
	return model.ExternalURLOpenResult{
		Opened:         true,
		UsedFallback:   true,
		FallbackReason: planErr.Error(),
		ResolvedLabel:  "system_default",
	}, nil
}

type launchPlan struct {
	exePath            string
	args               []string
	label              string
	proxyApplied       string
	proxySkippedReason string
}

func buildLaunchPlan(target model.BrowserLaunchTarget, targetURL string, opts OpenOptions) (launchPlan, error) {
	switch target.Mode {
	case model.BrowserTargetManagedProfile:
		return buildManagedLaunchPlan(target.ProfileID, targetURL, opts)
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		return buildDirectBrowserLaunchPlan(target, targetURL, opts)
	default:
		return launchPlan{}, fmt.Errorf("unsupported browser target mode: %s", target.Mode)
	}
}

func buildManagedLaunchPlan(profileID, targetURL string, opts OpenOptions) (launchPlan, error) {
	var profile *model.ManagedBrowserProfile
	for i := range opts.Config.ManagedProfiles {
		if opts.Config.ManagedProfiles[i].ID == profileID {
			profile = &opts.Config.ManagedProfiles[i]
			break
		}
	}
	if profile == nil {
		return launchPlan{}, fmt.Errorf("managed browser profile %q not found", profileID)
	}
	cand, ok := findBrowserCandidate(profile.BrowserID, opts.Config.CustomBrowsers)
	if !ok || !cand.Available {
		return launchPlan{}, fmt.Errorf("browser %q is not installed or unavailable", profile.BrowserID)
	}
	exePath := resolveLaunchExecutable(cand.ExecutablePath)
	if exePath == "" {
		return launchPlan{}, fmt.Errorf("browser executable not found: %s", cand.ExecutablePath)
	}
	profileDir, err := EnsureManagedProfileDir(opts.ProfilesRoot, profile.ID)
	if err != nil {
		return launchPlan{}, err
	}
	extraArgs, err := model.ParseHostLaunchArgs(cand.ExtraArgs)
	if err != nil {
		return launchPlan{}, err
	}
	args, proxyApplied, proxySkipped := assembleManagedArgs(cand.Engine, profileDir, profile.ProxyMode, extraArgs, targetURL, opts)
	return launchPlan{
		exePath:            exePath,
		args:               args,
		label:              fmt.Sprintf("%s · %s", cand.Name, profile.Name),
		proxyApplied:       proxyApplied,
		proxySkippedReason: proxySkipped,
	}, nil
}

func buildDirectBrowserLaunchPlan(target model.BrowserLaunchTarget, targetURL string, opts OpenOptions) (launchPlan, error) {
	cand, ok := findBrowserCandidate(target.BrowserID, opts.Config.CustomBrowsers)
	if !ok || !cand.Available {
		return launchPlan{}, fmt.Errorf("browser %q is not installed or unavailable", target.BrowserID)
	}
	exePath := resolveLaunchExecutable(cand.ExecutablePath)
	if exePath == "" {
		return launchPlan{}, fmt.Errorf("browser executable not found: %s", cand.ExecutablePath)
	}
	extraArgs, err := model.ParseHostLaunchArgs(cand.ExtraArgs)
	if err != nil {
		return launchPlan{}, err
	}
	var args []string
	label := cand.Name
	if dir := strings.TrimSpace(target.ProfileDirectory); dir != "" {
		switch cand.Engine {
		case model.BrowserEngineChromium:
			args = append(args, "--profile-directory="+dir)
		case model.BrowserEngineGecko:
			args = append(args, "-P", dir)
		}
		label = fmt.Sprintf("%s · %s", cand.Name, dir)
	}
	args = append(args, extraArgs...)
	args = append(args, targetURL)
	return launchPlan{exePath: exePath, args: args, label: label}, nil
}

func assembleManagedArgs(
	engine model.BrowserEngine,
	profileDir string,
	proxyMode model.BrowserProxyMode,
	extraArgs []string,
	targetURL string,
	opts OpenOptions,
) (args []string, proxyApplied string, proxySkipped string) {
	switch engine {
	case model.BrowserEngineChromium:
		args = append(args,
			"--user-data-dir="+profileDir,
			"--no-first-run",
			"--no-default-browser-check",
		)
		proxyApplied, proxySkipped = resolveChromiumProxyArg(proxyMode, opts.AccountProxy, opts.GlobalOutbound)
		if proxyApplied != "" {
			// 不附加 --proxy-bypass-list=<-loopback>，保留 localhost OAuth 回调直连。
			args = append(args, "--proxy-server="+proxyApplied)
		}
	case model.BrowserEngineGecko:
		args = append(args, "--profile", profileDir)
		if model.NormalizeBrowserProxyMode(proxyMode) != model.BrowserProxyModeSystem {
			proxySkipped = "proxy_gecko_unsupported"
		}
	}
	args = append(args, extraArgs...)
	args = append(args, targetURL)
	return args, proxyApplied, proxySkipped
}

func resolveChromiumProxyArg(
	mode model.BrowserProxyMode,
	accountProxy *model.AccountProxyConfig,
	globalOutbound model.OutboundProxyConfig,
) (proxyURL string, skippedReason string) {
	switch model.NormalizeBrowserProxyMode(mode) {
	case model.BrowserProxyModeSystem:
		return "", ""
	case model.BrowserProxyModeAccount:
		return formatAccountProxyURL(accountProxy)
	case model.BrowserProxyModeGlobal:
		return formatGlobalProxyURL(globalOutbound)
	default:
		return "", ""
	}
}

func formatAccountProxyURL(cfg *model.AccountProxyConfig) (string, string) {
	if cfg == nil || !cfg.Enabled || strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
		return "", ""
	}
	hasUser := cfg.Username != nil && strings.TrimSpace(*cfg.Username) != ""
	hasPass := cfg.Password != nil && *cfg.Password != ""
	if hasUser || hasPass {
		return "", "proxy_auth_unsupported"
	}
	proto := strings.ToLower(strings.TrimSpace(string(cfg.Protocol)))
	if proto != model.OutboundProxyProtocolSOCKS5 {
		proto = model.OutboundProxyProtocolHTTP
	}
	return fmt.Sprintf("%s://%s:%d", proto, strings.TrimSpace(cfg.Host), cfg.Port), ""
}

func formatGlobalProxyURL(cfg model.OutboundProxyConfig) (string, string) {
	if cfg.Mode != model.OutboundProxyModeManual || strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
		return "", ""
	}
	if cfg.Auth != nil && (strings.TrimSpace(cfg.Auth.Username) != "" || cfg.Auth.Password != "") {
		return "", "proxy_auth_unsupported"
	}
	proto := strings.ToLower(strings.TrimSpace(string(cfg.Protocol)))
	if proto != model.OutboundProxyProtocolSOCKS5 {
		proto = model.OutboundProxyProtocolHTTP
	}
	return fmt.Sprintf("%s://%s:%d", proto, strings.TrimSpace(cfg.Host), cfg.Port), ""
}

func startDetachedBrowserProcess(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	network.HideCommandWindow(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start browser process: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
