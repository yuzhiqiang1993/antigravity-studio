package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// InjectProxy 注入代理配置到对应宿主（严格按已注册能力路由）。
func (m *HostManager) InjectProxy(hostType model.HostType, port int) error {
	return m.InjectProxyContext(context.Background(), hostType, port)
}

func (m *HostManager) lockIntegrationContext(ctx context.Context) error {
	return m.integrationMu.LockContext(ctx)
}

func (m *HostManager) InjectProxyContext(ctx context.Context, hostType model.HostType, port int) error {
	_, err := m.InjectProxyWithDeliveryContext(ctx, hostType, port)
	return err
}

// InjectProxyWithDeliveryContext 注入宿主代理配置，并返回本次 ConnectRPC 热推送是否已在运行中宿主得到确认。
func (m *HostManager) InjectProxyWithDeliveryContext(ctx context.Context, hostType model.HostType, port int) (bool, error) {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.inject == nil {
		return false, unsupportedHostAction("proxy injection", hostType, registered)
	}
	if err := m.lockIntegrationContext(ctx); err != nil {
		return false, err
	}
	defer m.integrationMu.Unlock()
	if adapter.hostType == model.HostTypeApp {
		_ = GetDefaultShimManager().RestoreLegacyShimContext(ctx, m.customPath("app"))
	}
	defer m.InvalidateDetectCache()
	return adapter.inject(m, ctx, port)
}

func (m *HostManager) injectProxyByTypeContext(ctx context.Context, hostType model.HostType, port int) error {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.inject == nil {
		return unsupportedHostAction("proxy injection", hostType, registered)
	}
	_, err := adapter.inject(m, ctx, port)
	return err
}

func (m *HostManager) prepareProxyInjectionContext(ctx context.Context, port int) (context.Context, context.CancelFunc, *HostOwnershipStore, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	if err := ctx.Err(); err != nil {
		cancel()
		return nil, nil, nil, err
	}
	if port < 1 || port > 65535 {
		cancel()
		return nil, nil, nil, fmt.Errorf("invalid proxy port %d", port)
	}
	return ctx, cancel, m.ownership(), nil
}

func (m *HostManager) injectAppProxyContext(ctx context.Context, port int) (bool, error) {
	ctx, cancel, store, err := m.prepareProxyInjectionContext(ctx, port)
	if err != nil {
		return false, err
	}
	defer cancel()
	if err := store.EnableLaunchIntegration(model.HostTypeApp, port); err != nil {
		return false, err
	}
	if err := store.DisableEnvironment(model.HostTypeApp); err != nil {
		return false, err
	}
	delivered, _ := m.applyEndpointWithDeliveryIfTarget(ctx, model.HostTypeApp, port, false)
	return delivered, nil
}

func (m *HostManager) injectExtensionProxyContext(ctx context.Context, port int) (bool, error) {
	return m.injectSettingsProxy(ctx, model.HostTypeExtension, port, func(store *HostOwnershipStore, settingsFile string) error {
		return store.EnableExtension(port, settingsFile)
	})
}

func (m *HostManager) injectCLIProxyContext(ctx context.Context, port int) (bool, error) {
	_, cancel, store, err := m.prepareProxyInjectionContext(ctx, port)
	if err != nil {
		return false, err
	}
	defer cancel()
	return false, enableCliLauncher(store, port, m.customPath("cli"))
}

func (m *HostManager) injectIDEProxyContext(ctx context.Context, port int) (bool, error) {
	return m.injectSettingsProxy(ctx, model.HostTypeIDE, port, func(store *HostOwnershipStore, settingsFile string) error {
		if err := store.EnableIde(port, settingsFile); err != nil {
			return err
		}
		return store.EnableLaunchIntegration(model.HostTypeIDE, port)
	})
}

func (m *HostManager) injectSettingsProxy(
	ctx context.Context,
	hostType model.HostType,
	port int,
	enable func(store *HostOwnershipStore, settingsFile string) error,
) (bool, error) {
	ctx, cancel, store, err := m.prepareProxyInjectionContext(ctx, port)
	if err != nil {
		return false, err
	}
	defer cancel()
	settingsFile, err := hostSettingsPath(hostType)
	if err != nil {
		return false, err
	}
	if err := enable(store, settingsFile); err != nil {
		return false, err
	}
	delivered, _ := m.applyEndpointWithDeliveryIfTarget(ctx, hostType, port, false)
	return delivered, nil
}

func activeIntegrationHosts() ([]model.HostType, error) {
	return activeIntegrationHostsFrom(GetDefaultOwnershipStore())
}

func activeIntegrationHostsFrom(store *HostOwnershipStore) ([]model.HostType, error) {
	launch, _ := store.ReadLaunchReceipt()
	ext, _ := store.ReadExtensionReceipt()
	ide, _ := store.ReadIdeReceipt()
	var hosts []model.HostType
	if launch != nil && launch.AppEndpoint != "" {
		hosts = append(hosts, model.HostTypeApp)
	}
	if ext != nil && ext.ManagedEndpoint != "" {
		hosts = append(hosts, model.HostTypeExtension)
	}
	if ide != nil && ide.ManagedEndpoint != "" {
		hosts = append(hosts, model.HostTypeIDE)
	}
	if launch != nil && launch.CliEndpoint != "" {
		hosts = append(hosts, model.HostTypeCLI)
	}
	return hosts, nil
}

func (m *HostManager) ReapplyActiveIntegrationsContext(ctx context.Context, port int) error {
	if err := m.lockIntegrationContext(ctx); err != nil {
		return err
	}
	defer m.integrationMu.Unlock()
	hosts, err := activeIntegrationHostsFrom(m.ownership())
	if err != nil {
		return err
	}
	var failures []error
	for _, hostType := range hosts {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		// Background reconciliation never migrates installation binaries.
		if err := m.injectProxyByTypeContext(ctx, hostType, port); err != nil {
			failures = append(failures, err)
		}
	}
	m.InvalidateDetectCache()
	return errors.Join(failures...)
}

func (m *HostManager) hasDeliveryTargetContext(ctx context.Context, hostType model.HostType) (bool, error) {
	scan, err := m.scanHostsContext(ctx)
	if err != nil {
		if isProcessScanPermissionError(err) {
			return false, fmt.Errorf("无法读取本机进程列表，请检查安全软件或系统权限后重试: %w", err)
		}
		return false, err
	}
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	for _, process := range scan.processes {
		if process.PID <= 0 || !isLanguageServerProcess(process) {
			continue
		}
		if owner, known := languageServerHost(process); known && owner == hostType {
			return true, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return false, nil
}

func (m *HostManager) applyEndpointIfTarget(ctx context.Context, hostType model.HostType, port int, hasTarget bool) error {
	_, err := m.applyEndpointWithDeliveryIfTarget(ctx, hostType, port, hasTarget)
	return err
}

func (m *HostManager) applyEndpointWithDeliveryIfTarget(ctx context.Context, hostType model.HostType, port int, hasTarget bool) (bool, error) {
	if !hasTarget {
		var err error
		hasTarget, err = m.hasDeliveryTargetContext(ctx, hostType)
		if err != nil {
			return false, err
		}
		if !hasTarget {
			return false, ctx.Err()
		}
	}
	count, err := m.applyEndpointContext(ctx, hostType, port, 10)
	return count > 0 && err == nil, err
}

func (m *HostManager) applyEndpointContext(ctx context.Context, hostType model.HostType, port int, attempts int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	total := 0
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		count, confirmed, authSkipped, err := m.connectRPCHandler.broadcastProxyURLForHost(ctx, port, hostType)
		total += count
		lastErr = err
		if err == nil && confirmed > 0 {
			if total == 0 {
				total = confirmed
			}
			return total, nil
		}
		if err == nil && confirmed == 0 && authSkipped > 0 {
			return total, nil
		}
		if err != nil && !retryableLSError(err) {
			return total, err
		}
		if i < attempts-1 {
			select {
			case <-ctx.Done():
				return total, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	return total, lastErr
}

// RebroadcastActiveIntegrationsContext 只重新广播已有接管端点，不改写配置与收据。
// 供宿主或运行中的 Language Server 重启后多次重试，返回成功下发的宿主数量。
func (m *HostManager) RebroadcastActiveIntegrationsContext(ctx context.Context, port int) (int, error) {
	if err := m.lockIntegrationContext(ctx); err != nil {
		return 0, err
	}
	defer m.integrationMu.Unlock()
	hosts, err := activeIntegrationHostsFrom(m.ownership())
	if err != nil {
		return 0, err
	}
	total := 0
	var failures []error
	for _, hostType := range hosts {
		if err := ctx.Err(); err != nil {
			return total, errors.Join(append(failures, err)...)
		}
		count, err := m.applyEndpointContext(ctx, hostType, port, 1)
		total += count
		if err != nil {
			failures = append(failures, err)
		}
	}
	return total, errors.Join(failures...)
}

// RestoreProxy 恢复宿主为直接连接（原子回滚收据与还原原始环境）
func (m *HostManager) RestoreProxy(hostType model.HostType) error {
	return m.RestoreProxyContext(context.Background(), hostType, 0)
}

func (m *HostManager) RestoreProxyContext(ctx context.Context, hostType model.HostType, proxyPort int) error {
	_, err := m.RestoreProxyWithDeliveryContext(ctx, hostType, proxyPort)
	return err
}

// RestoreProxyWithDeliveryContext 恢复宿主为直连，并返回本次 ConnectRPC 恢复广播是否已在运行中宿主得到确认。
func (m *HostManager) RestoreProxyWithDeliveryContext(ctx context.Context, hostType model.HostType, proxyPort int) (bool, error) {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.restore == nil {
		return false, unsupportedHostAction("proxy restore", hostType, registered)
	}
	if err := m.lockIntegrationContext(ctx); err != nil {
		return false, err
	}
	defer m.integrationMu.Unlock()
	delivered, err := adapter.restore(m, ctx, proxyPort)
	if err != nil {
		return false, err
	}
	// 接管状态已变化，丢弃探测缓存让界面立即回显。
	m.InvalidateDetectCache()
	return delivered, nil
}

func (m *HostManager) restoreProxyByTypeContext(ctx context.Context, hostType model.HostType, proxyPort int) error {
	_, err := m.restoreProxyByTypeWithDeliveryContext(ctx, hostType, proxyPort)
	return err
}

func (m *HostManager) restoreProxyByTypeWithDeliveryContext(ctx context.Context, hostType model.HostType, proxyPort int) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	store := m.ownership()

	var restoreErr error
	switch hostType {
	case model.HostTypeApp:
		_ = store.DisableEnvironment(model.HostTypeApp)
		restoreErr = store.DisableLaunchIntegration(model.HostTypeApp)

	case model.HostTypeExtension, model.HostTypeVSCode:
		settingsFile, err := hostSettingsPath(model.HostTypeExtension)
		if err != nil {
			return false, err
		}
		restoreErr = store.DisableExtension(settingsFile)
		_ = store.DisableEnvironment(model.HostTypeExtension)

	case model.HostTypeCLI:
		restoreErr = UninstallCliLauncher()
		_ = store.DisableEnvironment(model.HostTypeCLI)
		if err := store.DisableLaunchIntegration(model.HostTypeCLI); err != nil && restoreErr == nil {
			restoreErr = err
		}
		return false, restoreErr

	case model.HostTypeIDE:
		settingsFile, err := hostSettingsPath(model.HostTypeIDE)
		if err != nil {
			return false, err
		}
		if proxyPort > 0 {
			restoreErr = store.DisconnectIde(settingsFile, proxyPort)
		} else {
			restoreErr = store.DisableIde(settingsFile)
		}
		_ = store.DisableLaunchIntegration(model.HostTypeIDE)
		_ = store.DisableEnvironment(model.HostTypeIDE)

	default:
		return false, unsupportedHostAction("proxy restore", hostType, false)
	}

	// 运行时广播恢复直连与旧版 Shim 还原作为尽力而为操作，不阻塞收据清理。
	if hostType == model.HostTypeApp {
		_ = GetDefaultShimManager().RestoreLegacyShimContext(ctx, m.customPath("app"))
	}
	delivered := false
	if hostType == model.HostTypeApp || hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode || hostType == model.HostTypeIDE {
		delivered, _ = m.applyEndpointWithDeliveryIfTarget(ctx, hostType, 0, false)
	}
	return delivered, restoreErr
}

// NotifyProxyPortChanged 代理端口变更时向运行中宿主广播新端点
func (m *HostManager) NotifyProxyPortChanged(newPort int) error {
	return m.connectRPCHandler.NotifyProxyPortChanged(newPort)
}

func checkProxyInSettings(file string, port int) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	endpoint, ok := ownership.ExtractJetskiEndpoint(string(data))
	return ok && port > 0 && port <= 65535 && endpoint == fmt.Sprintf("http://127.0.0.1:%d", port)
}

var antigravityAdminSettingsPathForTest string

func antigravityAdminSettingsPath() string {
	if antigravityAdminSettingsPathForTest != "" {
		return antigravityAdminSettingsPathForTest
	}
	if !currentRuntimePolicy().enableSystemAdminProbe {
		return ""
	}
	switch runtime.GOOS {
	case "darwin":
		return "/Library/Application Support/Antigravity/admin_settings.json"
	case "windows":
		programData := strings.TrimSpace(os.Getenv("ProgramData"))
		if programData == "" {
			programData = `C:\ProgramData`
		}
		return filepath.Join(programData, "Antigravity", "admin_settings.json")
	default:
		return "/etc/antigravity/admin_settings.json"
	}
}

// detectExternalEnterpriseGateway 探测 Antigravity 2.0 外部企业网关配置覆盖。
// 优先级遵循 Antigravity 官方规则：
//  1. 系统管理策略 admin_settings.json (gateway.url)
//  2. 环境变量 AGY_LLM_GATEWAY_URL
//  3. 用户级 ~/.antigravity/settings.json (gateway.enabled == true && gateway.url != "")
func detectExternalEnterpriseGateway(hostType model.HostType, targetEndpoint string) string {
	if adminPath := antigravityAdminSettingsPath(); adminPath != "" {
		if url := readAntigravityGatewayURL(adminPath, false); url != "" && url != targetEndpoint {
			return url
		}
	}
	if envURL := strings.TrimSpace(os.Getenv("AGY_LLM_GATEWAY_URL")); envURL != "" && envURL != targetEndpoint {
		return envURL
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	if hostType == model.HostTypeCLI {
		cliSettingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
		if readCliModelProvider(cliSettingsPath) == "gemini" {
			return ""
		}
	}
	userSettingsPath := filepath.Join(home, ".antigravity", "settings.json")
	if url := readAntigravityGatewayURL(userSettingsPath, true); url != "" && url != targetEndpoint {
		return url
	}
	return ""
}

func readAntigravityGatewayURL(filePath string, requireEnabled bool) string {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	var parsed struct {
		Gateway struct {
			Enabled *bool  `json:"enabled"`
			URL     string `json:"url"`
		} `json:"gateway"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return ""
	}
	if requireEnabled && (parsed.Gateway.Enabled == nil || !*parsed.Gateway.Enabled) {
		return ""
	}
	return strings.TrimSpace(parsed.Gateway.URL)
}

func readCliModelProvider(filePath string) string {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	var parsed struct {
		ModelProvider string `json:"modelProvider"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.ModelProvider)
}
