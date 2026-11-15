package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

// DetectHost 探测指定宿主；硬错误转换为 UNAVAILABLE，账号探测失败保留已确认的接管状态。
// 需要取得原始错误时使用 DetectHostChecked。
func (m *HostManager) DetectHost(hostType model.HostType, actualPort int) model.HostDetailedStatus {
	status, err := m.DetectHostChecked(hostType, actualPort)
	if err != nil && status.Type == "" {
		return unavailableHostStatus(hostType, actualPort, err)
	}
	return status
}

// DetectHostChecked 探测已注册且支持检测的宿主。
func (m *HostManager) DetectHostChecked(hostType model.HostType, actualPort int) (model.HostDetailedStatus, error) {
	return m.DetectHostContext(context.Background(), hostType, actualPort)
}

func (m *HostManager) DetectHostContext(ctx context.Context, hostType model.HostType, actualPort int) (model.HostDetailedStatus, error) {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.detect == nil {
		return model.HostDetailedStatus{}, unsupportedHostAction("detection", hostType, registered)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := m.detectMu.LockContext(ctx); err != nil {
		return model.HostDetailedStatus{}, err
	}
	defer m.detectMu.Unlock()
	if err := ctx.Err(); err != nil {
		return model.HostDetailedStatus{}, err
	}

	scan, scanErr := m.scanHostsContext(ctx)
	if scanErr != nil {
		// 与 DetectAll 口径一致：进程表不可用只降级运行态，仍返回安装态结论。
		scan = degradedHostScan(ctx)
	}
	status := adapter.detect(m, actualPort, scan)
	return status, errors.Join(scanErr, scan.err, ctx.Err())
}

type hostAccountProbeError struct{ error }

func (e *hostAccountProbeError) Unwrap() error { return e.error }

func onlyHostAccountProbeErrors(err error) bool {
	if err == nil {
		return true
	}
	if _, ok := err.(*hostAccountProbeError); ok {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if !onlyHostAccountProbeErrors(cause) {
				return false
			}
		}
		return true
	}
	return false
}

func firstNonEmptyEndpoint(fallback string, candidates ...string) string {
	for _, candidate := range candidates {
		if candidate != "" {
			return candidate
		}
	}
	return fallback
}

// detectHostWithPIDs 在给定的进程快照上探测指定宿主。
// scan 为 nil 时执行一次 checked 扫描；扫描失败不降级为未运行。
func (m *HostManager) detectHostWithPIDs(hostType model.HostType, actualPort int, scan *hostScan) model.HostDetailedStatus {
	ctx := context.Background()
	if scan != nil && scan.ctx != nil {
		ctx = scan.ctx
	}
	status, err := m.detectHostWithPIDsContext(ctx, hostType, actualPort, scan)
	if err != nil {
		var accountErr *hostAccountProbeError
		if !errors.As(err, &accountErr) {
			status.ConfigurationState = model.ConfigStateUnavailable
			status.IntegrationState = model.IntegrationUnavailable
			status.CanEnable, status.CanDisable, status.CanLaunch = false, false, false
		}
		status.Name += ": " + err.Error()
		if scan != nil {
			scan.err = errors.Join(scan.err, err)
		} else {
			logProbeError("detect host", err)
		}
	}
	return status
}

func (m *HostManager) detectHostWithPIDsContext(ctx context.Context, hostType model.HostType, actualPort int, scan *hostScan) (model.HostDetailedStatus, error) {
	if scan == nil {
		var err error
		scan, err = m.scanHostsContext(ctx)
		if err != nil {
			return unavailableHostStatus(hostType, actualPort, err), err
		}
	}
	// 扩展宿主的运行态由 VS Code 编辑器进程承载，PID 口径与显示类型不同。
	pidHostType := hostType
	if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
		pidHostType = model.HostTypeVSCode
	}
	var pids []int
	if scan != nil {
		pids = scan.pidsFor(pidHostType)
	} else {
		pids = m.findHostPIDs(pidHostType)
	}

	targetEndpoint := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	status := model.HostDetailedStatus{
		Type:             hostType,
		LastCheckedAt:    time.Now().UnixMilli(),
		IntegrationState: "DIRECT",
		TargetEndpoint:   targetEndpoint,
		ProxyEndpoint:    targetEndpoint,
	}
	if cp := m.customPath(string(hostType)); cp != "" {
		status.CustomPath = &cp
	}
	var configuredEndpoint string
	installation, installErr := resolveHostInstallation(ctx, hostType, m.customPath(string(hostType)))
	if installErr == nil {
		status.IsInstalled = true
		status.InstallPath = installation.Executable
		if runtime.GOOS == "darwin" && hostType != model.HostTypeCLI {
			status.InstallPath = installation.Root
		}
	} else if m.customPath(string(hostType)) != "" || !errors.Is(installErr, os.ErrNotExist) {
		return status, installErr
	}

	switch hostType {
	case model.HostTypeIDE:
		status.Name = "Antigravity IDE"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		settingsFile, _ := hostSettingsPath(model.HostTypeIDE)
		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
		ideReceipt, _ := store.ReadIdeReceipt()
		if (envReceipt != nil && envReceipt.IdeOwner) || (launchReceipt != nil && launchReceipt.IdeEndpoint != "") || ideReceipt != nil || checkProxyInSettings(settingsFile, actualPort) {
			status.IntegrationState = "MANAGED"
			var ideEP, launchEP, envEP string
			if ideReceipt != nil {
				ideEP = ideReceipt.ManagedEndpoint
			}
			if launchReceipt != nil {
				launchEP = launchReceipt.IdeEndpoint
			}
			if envReceipt != nil && envReceipt.IdeOwner {
				envEP = envReceipt.ManagedEndpoint
			}
			configuredEndpoint = firstNonEmptyEndpoint(targetEndpoint, ideEP, launchEP, envEP)
		}

	case model.HostTypeExtension, model.HostTypeVSCode:
		status.Type = model.HostTypeExtension
		status.Name = "Antigravity for VS Code"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0

		// 优先读取 Antigravity VS Code 插件自身版本（package.json / 目录名），而非 VS Code 编辑器版本
		extVer := readVsCodeExtensionVersion(m.customPath("extension"))
		if extVer != "" {
			status.Version = extVer
			status.IsInstalled = true
		} else {
			// 未安装插件时若安装了 VS Code，回退到主程序版本
			status.Version = readInstalledAppVersion(status.InstallPath)
		}
		settingsFile, _ := hostSettingsPath(model.HostTypeExtension)
		store := GetDefaultOwnershipStore()
		extReceipt, _ := store.ReadExtensionReceipt()
		if extReceipt != nil {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = extReceipt.ManagedEndpoint
		} else if checkProxyInSettings(settingsFile, actualPort) {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = targetEndpoint
		}

	case model.HostTypeCLI:
		status.Name = "Antigravity CLI"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		if status.IsInstalled {
			// 真实执行 `agy --version` 读取版本；读不到即留空（前端隐藏版本徽章）
			status.Version = readCliVersionContext(ctx, status.InstallPath)
		}

		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
		if (envReceipt != nil && envReceipt.CliOwner) || (launchReceipt != nil && launchReceipt.CliEndpoint != "") {
			status.IntegrationState = "MANAGED"
			var launchEP, envEP string
			if launchReceipt != nil {
				launchEP = launchReceipt.CliEndpoint
			}
			if envReceipt != nil && envReceipt.CliOwner {
				envEP = envReceipt.ManagedEndpoint
			}
			configuredEndpoint = firstNonEmptyEndpoint(targetEndpoint, launchEP, envEP)
		}

	case model.HostTypeApp:
		status.Name = "Antigravity App"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		if status.Version != "" && m.versionChecker != nil {
			m.versionChecker.NotifyResolvedVersion("app", status.Version)
		}
		// 检查 Antigravity App 是否安装了 Shim 或环境变量收据包含 AppOwner
		shimInstalled := false
		if installation.Root != "" {
			bin, _ := appLanguageServerPaths(appLanguageServerRoot(installation), runtime.GOOS)
			isShim := isLegacyWindowsShim
			if runtime.GOOS == "darwin" {
				isShim = isLegacyMacShim
			}
			marked, _ := isShim(bin)
			shimInstalled = marked
		}
		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
		if shimInstalled || (envReceipt != nil && envReceipt.AppOwner) || (launchReceipt != nil && launchReceipt.AppEndpoint != "") {
			status.IntegrationState = "MANAGED"
			var launchEP, envEP string
			if launchReceipt != nil {
				launchEP = launchReceipt.AppEndpoint
			}
			if envReceipt != nil && envReceipt.AppOwner {
				envEP = envReceipt.ManagedEndpoint
			}
			configuredEndpoint = firstNonEmptyEndpoint(targetEndpoint, launchEP, envEP)
		}
	}

	if configuredEndpoint != "" {
		status.ConfiguredEndpoint = &configuredEndpoint
	}

	// 检查系统全局环境变量残留（如 launchctl / Windows 用户环境残留旧端口）
	externalUrl, envErr := scan.readExternalSystemUrl(ctx)
	if envErr != nil && ctx.Err() != nil {
		return status, envErr
	}
	// 检查 Antigravity 2.0 外部企业网关覆盖（admin_settings.json / AGY_LLM_GATEWAY_URL / ~/.antigravity/settings.json）
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		if enterpriseUrl := detectExternalEnterpriseGateway(hostType, targetEndpoint); enterpriseUrl != "" {
			if externalUrl == "" {
				externalUrl = enterpriseUrl
			}
			if status.IntegrationState == "MANAGED" {
				configuredEndpoint = enterpriseUrl
				status.ConfiguredEndpoint = &configuredEndpoint
			}
		}
	}
	if externalUrl != "" && externalUrl != targetEndpoint {
		status.ExternalEndpoint = &externalUrl
	}

	status.CanEnable = status.IsInstalled
	status.CanDisable = status.IsInstalled && status.IntegrationState == "MANAGED"
	status.CanLaunch = status.IsInstalled && status.InstallPath != "" && hostType != model.HostTypeCLI
	switch {
	case !status.IsInstalled:
		status.ConfigurationState = model.ConfigStateUnavailable
	case status.IntegrationState != "MANAGED":
		status.ConfigurationState = model.ConfigStateNotEnabled
	case actualPort > 0 && configuredEndpoint != "" && configuredEndpoint != targetEndpoint:
		status.ConfigurationState = model.ConfigStateNeedsUpdate
	case !status.IsRunning && hostType != model.HostTypeCLI:
		status.ConfigurationState = model.ConfigStateNotRunning
	default:
		status.ConfigurationState = model.ConfigStateMatched
	}

	if scan.pidsUnavailable {
		// 进程表不可用：运行态属于未知，既不能断言「未运行」，也不能断言配置已匹配。
		// 安装态、版本、接管状态与可开启能力仍按磁盘与收据结论保留。
		status.PIDs = nil
		status.IsRunning = false
		status.ConfigurationState = model.ConfigStateUnavailable
	}

	// 真实读取宿主当前登录账号：只有宿主处于运行态且凭据库可读时才回填，
	// 读不到即保持 nil，禁止用池内主账号反推宿主登录态。
	if status.IsRunning {
		var err error
		status.ActiveEmail, err = m.readHostActiveEmailContext(ctx, hostType, scan)
		if err != nil {
			status.ActiveEmail = nil
			return status, &hostAccountProbeError{fmt.Errorf("账号状态读取失败: %w", err)}
		}
	}

	// 附加上次检测到的最新版本与更新信息
	if m.versionChecker != nil {
		if verInfo, ok := m.versionChecker.GetCached(hostVersionKey(hostType)); ok && verInfo.LatestVersion != "" {
			status.LatestVersion = verInfo.LatestVersion
			status.HasUpdate = status.Version != "" && update.IsNewer(verInfo.LatestVersion, status.Version)
			status.RolloutPercent = verInfo.RolloutPercent
			status.VersionUpdateURL = verInfo.ReleaseURL
		}
	}

	return status, ctx.Err()
}

// readHostActiveEmailContext 读取宿主运行态账号；静态凭据不作为运行态证据。
// App / CLI 通过常驻 language_server 的 GetUserStatus 读取。
// scan 非空时复用其进程表快照，避免重复执行 ps。
func (m *HostManager) readHostActiveEmailContext(parent context.Context, hostType model.HostType, scan *hostScan) (*string, error) {
	var snapshots []ProcessSnapshot
	if scan != nil {
		snapshots = scan.processes
	}
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		return probeLanguageServerEmailFromSnapshotContext(parent, hostType, snapshots)
	}

	if hostType == model.HostTypeIDE || hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
		dbPath, err := ResolveStateDbPath(hostType)
		if err != nil {
			return nil, err
		}
		profile, err := NewSQLiteStateDbInjector().ReadProfile(parent, dbPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if profile != nil && model.IsValidAccountEmail(profile.Email) {
			email := strings.TrimSpace(profile.Email)
			return &email, nil
		}
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			if email, lsErr := probeLanguageServerEmailFromSnapshotContext(parent, string(model.HostTypeExtension), snapshots); lsErr == nil && email != nil && model.IsValidAccountEmail(*email) {
				trimmed := strings.TrimSpace(*email)
				return &trimmed, nil
			}
			extEmail, extErr := NewSQLiteStateDbInjector().ReadVsCodeExtensionEmail(parent, dbPath)
			if extErr != nil && !errors.Is(extErr, os.ErrNotExist) {
				return nil, extErr
			}
			if model.IsValidAccountEmail(extEmail) {
				trimmed := strings.TrimSpace(extEmail)
				return &trimmed, nil
			}
		}
	}

	return nil, parent.Err()
}

func (m *HostManager) findHostPIDs(hostType model.HostType) []int {
	pids, err := m.FindHostPIDsContext(context.Background(), hostType)
	logProbeError("find host processes", err)
	return pids
}

func isProcessScanPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "access is denied")
}

func (m *HostManager) FindHostPIDsContext(ctx context.Context, hostType model.HostType) ([]int, error) {
	scan, err := m.scanHostsContext(ctx)
	if err != nil {
		if isProcessScanPermissionError(err) {
			return nil, fmt.Errorf("无法读取本机进程列表，请检查安全软件或系统权限后重试: %w", err)
		}
		return nil, err
	}
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	return scan.pidsFor(hostType), nil
}
