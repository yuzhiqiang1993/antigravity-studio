package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type envPair struct {
	key   string
	value string
}

// requiredHostNoProxyEntries 强制写入 NO_PROXY 的本地回环排除项，确保 OAuth 回调、
// Studio 本地网关与宿主内部 sidecar 永远直连，不经过出站代理。
var requiredHostNoProxyEntries = []string{
	"localhost",
	"127.0.0.1",
	"::1",
	"*.local",
}

// SetLaunchProxyEnvResolver 注入启动宿主时的 HTTP / HTTPS 代理 URL 解析器；传入 nil 或均返回空串时跳过注入。
func (p *ProcessManager) SetLaunchProxyEnvResolver(resolver func(context.Context) (httpProxyURL string, httpsProxyURL string)) {
	if p == nil {
		return
	}
	p.launchProxyEnvMu.Lock()
	defer p.launchProxyEnvMu.Unlock()
	p.launchProxyEnvResolver = resolver
}

func (p *ProcessManager) resolveHostLaunchProxyEnv(ctx context.Context, hostType model.HostType, inherited []string) []envPair {
	if p == nil {
		return nil
	}
	p.launchProxyEnvMu.RLock()
	resolver := p.launchProxyEnvResolver
	p.launchProxyEnvMu.RUnlock()
	if resolver == nil {
		return nil
	}
	httpURL, httpsURL := resolver(ctx)
	if p.isLaunchInjectionExcluded(hostType, model.HostLaunchInjectionEnvHTTPProxy) {
		httpURL = ""
	}
	if p.isLaunchInjectionExcluded(hostType, model.HostLaunchInjectionEnvHTTPSProxy) {
		httpsURL = ""
	}
	return buildHostLaunchProxyEnv(runtime.GOOS, inherited, httpURL, httpsURL)
}

func buildHostLaunchProxyEnv(goos string, inherited []string, httpProxyURL, httpsProxyURL string) []envPair {
	httpURL := strings.TrimSpace(httpProxyURL)
	httpsURL := strings.TrimSpace(httpsProxyURL)
	if httpURL == "" && httpsURL == "" {
		return nil
	}
	noProxy := mergeHostNoProxy(inherited)
	pairs := make([]envPair, 0, 6)
	if httpURL != "" {
		pairs = append(pairs, envPair{key: "HTTP_PROXY", value: httpURL})
	}
	if httpsURL != "" {
		pairs = append(pairs, envPair{key: "HTTPS_PROXY", value: httpsURL})
	}
	pairs = append(pairs, envPair{key: "NO_PROXY", value: noProxy})
	if goos == "windows" {
		// Windows 环境变量大小写不敏感，只写标准大写键避免 CreateProcess 键名冲突。
		return pairs
	}
	if httpURL != "" {
		pairs = append(pairs, envPair{key: "http_proxy", value: httpURL})
	}
	if httpsURL != "" {
		pairs = append(pairs, envPair{key: "https_proxy", value: httpsURL})
	}
	pairs = append(pairs, envPair{key: "no_proxy", value: noProxy})
	return pairs
}

// mergeHostNoProxy 合并必保本地回环排除项与父进程已有的 NO_PROXY / no_proxy，按不区分大小写去重。
func mergeHostNoProxy(inherited []string) string {
	seen := make(map[string]struct{}, len(requiredHostNoProxyEntries)+4)
	entries := make([]string, 0, len(requiredHostNoProxyEntries)+4)
	addEntry := func(raw string) {
		item := strings.TrimSpace(raw)
		if item == "" {
			return
		}
		lower := strings.ToLower(item)
		if _, exists := seen[lower]; exists {
			return
		}
		seen[lower] = struct{}{}
		entries = append(entries, item)
	}
	for _, required := range requiredHostNoProxyEntries {
		addEntry(required)
	}
	for _, kv := range inherited {
		key, value, ok := strings.Cut(kv, "=")
		if !ok || !strings.EqualFold(key, "NO_PROXY") {
			continue
		}
		for _, part := range strings.Split(value, ",") {
			addEntry(part)
		}
	}
	return strings.Join(entries, ",")
}

func buildDarwinOpenArgs(root, endpoint string, proxyEnv []envPair, args []string) []string {
	openArgs := make([]string, 0, 4+len(proxyEnv)*2+len(args))
	openArgs = append(openArgs, "-n")
	if endpoint != "" {
		openArgs = append(openArgs, "--env", "CLOUD_CODE_URL="+endpoint)
	}
	for _, pair := range proxyEnv {
		openArgs = append(openArgs, "--env", pair.key+"="+pair.value)
	}
	openArgs = append(openArgs, root)
	if len(args) > 0 {
		openArgs = append(openArgs, "--args")
		openArgs = append(openArgs, args...)
	}
	return openArgs
}

func sanitizedHostLaunchEnvWithExtra(inherited []string, endpoint string, extra []envPair) []string {
	env := make([]string, 0, len(inherited)+len(extra)+1)
	for _, value := range inherited {
		key, _, _ := strings.Cut(value, "=")
		if launchEnvBlocked(key) || envPairsContainFold(extra, key) {
			continue
		}
		env = append(env, value)
	}
	if endpoint != "" {
		env = append(env, "CLOUD_CODE_URL="+endpoint)
	}
	for _, pair := range extra {
		env = append(env, pair.key+"="+pair.value)
	}
	return env
}

func envPairsContainFold(pairs []envPair, key string) bool {
	for _, pair := range pairs {
		if strings.EqualFold(pair.key, key) {
			return true
		}
	}
	return false
}

func hostLaunchCommandWithEnv(executable, endpoint string, inherited []string, extra []envPair, extraArgs ...string) *exec.Cmd {
	cmd := exec.Command(executable, extraArgs...)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = sanitizedHostLaunchEnvWithExtra(inherited, endpoint, extra)
	return cmd
}

func normalizePreviewHostType(hostType model.HostType) model.HostType {
	if hostType == model.HostTypeVSCode {
		return model.HostTypeExtension
	}
	return hostType
}

// managedLaunchEndpoint 返回该宿主在当前接管收据下应注入的 CLOUD_CODE_URL。
func (p *ProcessManager) managedLaunchEndpoint(hostType model.HostType) string {
	norm := normalizePreviewHostType(hostType)
	store := p.ownership()
	receipt, _ := store.ReadLaunchReceipt()
	if receipt != nil {
		switch norm {
		case model.HostTypeApp:
			return receipt.AppEndpoint
		case model.HostTypeIDE:
			return receipt.IdeEndpoint
		case model.HostTypeCLI:
			return receipt.CliEndpoint
		}
	}
	if norm == model.HostTypeExtension {
		if ext, _ := store.ReadExtensionReceipt(); ext != nil {
			return ext.ManagedEndpoint
		}
	}
	return ""
}

// PreviewHostLaunchContext 返回通过 Studio 启动指定桌面宿主时将自动注入的命令行参数与环境变量预览。
// 该方法与真实启动链路共用同一套收据、调试开关与代理环境变量拼装逻辑，不启动任何进程。
func (p *ProcessManager) PreviewHostLaunchContext(
	_ context.Context,
	hostType model.HostType,
	proxyEnvEnabled bool,
	httpProxyURL string,
	httpsProxyURL string,
	proxyStatus string,
) model.HostLaunchPreview {
	norm := normalizePreviewHostType(hostType)
	resolvedDisplay := strings.TrimSpace(httpsProxyURL)
	if resolvedDisplay == "" {
		resolvedDisplay = strings.TrimSpace(httpProxyURL)
	}
	preview := model.HostLaunchPreview{
		HostType:         norm,
		AutoArgs:         []model.HostLaunchArgItem{},
		AutoEnv:          []model.HostLaunchEnvItem{},
		ProxyEnvEnabled:  proxyEnvEnabled,
		ProxyEnvStatus:   proxyStatus,
		ResolvedProxyURL: resolvedDisplay,
	}
	if norm == model.HostTypeCLI {
		return preview
	}
	if p != nil && p.shouldLaunchWithRemoteDebug(norm) {
		customArgs, _ := model.ParseHostLaunchArgs(p.customHostLaunchArgs(norm))
		if !containsArgPrefix(customArgs, "--remote-debugging-port") {
			preview.AutoArgs = append(preview.AutoArgs, model.HostLaunchArgItem{
				ID:        model.HostLaunchInjectionArgRemoteDebug,
				Arg:       "--remote-debugging-port=0",
				Source:    "composer_hud",
				Removable: true,
				Excluded:  p.isLaunchInjectionExcluded(norm, model.HostLaunchInjectionArgRemoteDebug),
			})
		}
	}
	if p != nil {
		if endpoint := strings.TrimSpace(p.managedLaunchEndpoint(norm)); endpoint != "" {
			preview.AutoEnv = append(preview.AutoEnv, model.HostLaunchEnvItem{
				ID:        model.HostLaunchInjectionEnvGateway,
				Key:       "CLOUD_CODE_URL",
				Value:     endpoint,
				Source:    "gateway",
				Removable: false,
			})
		}
	}
	if proxyEnvEnabled {
		p.appendPreviewProxyEnv(&preview, norm, httpProxyURL, httpsProxyURL)
	}
	return preview
}

func (p *ProcessManager) appendPreviewProxyEnv(preview *model.HostLaunchPreview, norm model.HostType, httpProxyURL, httpsProxyURL string) {
	httpURL := strings.TrimSpace(httpProxyURL)
	httpsURL := strings.TrimSpace(httpsProxyURL)
	if httpURL == "" && httpsURL == "" {
		return
	}
	excludeHTTP := p != nil && p.isLaunchInjectionExcluded(norm, model.HostLaunchInjectionEnvHTTPProxy)
	excludeHTTPS := p != nil && p.isLaunchInjectionExcluded(norm, model.HostLaunchInjectionEnvHTTPSProxy)
	hasActiveProxy := (httpURL != "" && !excludeHTTP) || (httpsURL != "" && !excludeHTTPS)
	for _, pair := range buildHostLaunchProxyEnv(runtime.GOOS, os.Environ(), httpURL, httpsURL) {
		id, removable, excluded := previewProxyEnvMeta(pair.key, excludeHTTP, excludeHTTPS, hasActiveProxy)
		preview.AutoEnv = append(preview.AutoEnv, model.HostLaunchEnvItem{
			ID:        id,
			Key:       pair.key,
			Value:     pair.value,
			Source:    "proxy",
			Removable: removable,
			Excluded:  excluded,
		})
	}
	if !hasActiveProxy {
		if preview.ProxyEnvStatus == "injected" {
			preview.ProxyEnvStatus = "excluded"
		}
		preview.ResolvedProxyURL = ""
		return
	}
	if httpsURL != "" && !excludeHTTPS {
		preview.ResolvedProxyURL = httpsURL
	} else if httpURL != "" && !excludeHTTP {
		preview.ResolvedProxyURL = httpURL
	}
}

func previewProxyEnvMeta(key string, excludeHTTP, excludeHTTPS, hasActiveProxy bool) (id string, removable bool, excluded bool) {
	switch strings.ToUpper(key) {
	case "HTTP_PROXY":
		return model.HostLaunchInjectionEnvHTTPProxy, true, excludeHTTP
	case "HTTPS_PROXY":
		return model.HostLaunchInjectionEnvHTTPSProxy, true, excludeHTTPS
	default:
		return model.HostLaunchInjectionEnvNoProxy, false, !hasActiveProxy
	}
}
