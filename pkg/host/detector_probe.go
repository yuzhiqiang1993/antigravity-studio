package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

// IsOnlyHostAccountProbeError 判断错误是否全部来自非致命的宿主账号探测失败（安装态与本地密钥状态仍可用）。
func IsOnlyHostAccountProbeError(err error) bool {
	return err != nil && onlyHostAccountProbeErrors(err)
}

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
	if chosen := model.FirstNonEmpty(candidates...); chosen != "" {
		return chosen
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
		if _, ok := errors.AsType[*hostAccountProbeError](err); !ok {
			status.ConfigurationState = model.ConfigStateUnavailable
			status.IntegrationState = model.IntegrationUnavailable
			status.CanEnable, status.CanDisable, status.CanLaunch = false, false, false
		}
		status.Name += ": " + err.Error()
		if scan != nil {
			scan.err = errors.Join(scan.err, err)
		} else {
			LogProbeError("detect host", err)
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

	targetEndpoint := model.LoopbackHTTPURL(actualPort)
	status := model.HostDetailedStatus{
		Type:             hostType,
		LastCheckedAt:    time.Now().UnixMilli(),
		IntegrationState: "DIRECT",
		TargetEndpoint:   targetEndpoint,
		ProxyEndpoint:    targetEndpoint,
	}
	custom := customPathWithExtensionAlias(hostType, m.customPath(hostType), m.customPath(model.HostTypeVSCode))
	if custom != "" {
		status.CustomPath = &custom
	}
	var configuredEndpoint string
	installation, installErr := ResolveHostInstallation(ctx, hostType, custom)
	if installErr == nil {
		applyResolvedInstallation(&status, hostType, installation)
	}
	var extDir string
	if pidHostType == model.HostTypeVSCode {
		extDir = setExtensionInstallation(&status, custom)
	}
	if installErr != nil && (custom != "" || !errors.Is(installErr, os.ErrNotExist)) {
		return status, installErr
	}

	if adapter, ok := registeredHostAdapter(hostType); ok && adapter.detectDetail != nil {
		status.Type = adapter.hostType
		status.Name = adapter.displayName
		status.PIDs = pids
		status.IsRunning = len(pids) > 0
		configuredEndpoint = adapter.detectDetail(m, hostDetectDetailParams{
			ctx:            ctx,
			actualPort:     actualPort,
			targetEndpoint: targetEndpoint,
			scan:           scan,
			installation:   installation,
			pids:           pids,
			status:         &status,
		})
	}
	status.CloudCodeBuild = m.resolveHostCloudCodeBuild(hostType, &status, installation, extDir)

	if configuredEndpoint != "" {
		status.ConfiguredEndpoint = &configuredEndpoint
	}
	var envErr error
	configuredEndpoint, envErr = m.resolveHostExternalEndpoints(ctx, scan, &status, hostType, configuredEndpoint, targetEndpoint)
	if envErr != nil {
		return status, envErr
	}

	setHostConfigurationState(&status, hostType, actualPort, configuredEndpoint, targetEndpoint, scan.pidsUnavailable)

	if err := m.fillAccountStatus(ctx, hostType, scan, &status); err != nil {
		return status, err
	}

	// 附加上次检测到的最新版本与更新信息
	if m.versionChecker != nil {
		if verInfo, ok := m.versionChecker.GetCached(VersionKey(hostType)); ok && verInfo.LatestVersion != "" {
			status.LatestVersion = verInfo.LatestVersion
			status.HasUpdate = status.Version != "" && model.IsNewer(verInfo.LatestVersion, status.Version)
			status.RolloutPercent = verInfo.RolloutPercent
			status.VersionUpdateURL = verInfo.ReleaseURL
		}
	}

	return status, ctx.Err()
}

func (m *HostManager) fillAccountStatus(ctx context.Context, hostType model.HostType, scan *hostScan, status *model.HostDetailedStatus) error {
	// 真实读取宿主当前登录账号：只有宿主处于运行态且凭据库可读时才回填，
	// 读不到即保持 nil，禁止用池内主账号反推宿主登录态。
	credentialActive := status.IsInstalled && hostType == model.HostTypeApp && m.gemini.exists(ctx)
	var runtimeActive bool
	var accountErr error
	if status.IsRunning {
		if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
			status.ActiveEmail, runtimeActive, status.ActiveEmailFromFallback, accountErr = m.readHostAppOrCLIStatusContext(ctx, hostType, scan)
		} else {
			status.ActiveEmail, accountErr = m.readHostActiveEmailContext(ctx, hostType, scan)
		}
	}
	if status.IsInstalled && hostType == model.HostTypeApp {
		status.LocalGeminiApiKeyActive, status.LocalGeminiApiKeySource = mergeLocalGeminiAPIKeySource(runtimeActive, credentialActive)
	}
	if accountErr != nil {
		status.ActiveEmail = nil
		return &hostAccountProbeError{fmt.Errorf("账号状态读取失败: %w", accountErr)}
	}

	return nil
}

func (m *HostManager) resolveHostExternalEndpoints(
	ctx context.Context,
	scan *hostScan,
	status *model.HostDetailedStatus,
	hostType model.HostType,
	configuredEndpoint string,
	targetEndpoint string,
) (string, error) {
	// 检查系统全局环境变量残留（如 launchctl / Windows 用户环境残留旧端口）
	externalUrl, envErr := scan.readExternalSystemUrl(ctx, m.ownershipStore)
	if envErr != nil && ctx.Err() != nil {
		return configuredEndpoint, envErr
	}
	// 检查 Antigravity 2.0 外部企业网关覆盖（admin_settings.json / AGY_LLM_GATEWAY_URL / ~/.antigravity/settings.json）
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		if enterpriseUrl := detectExternalEnterpriseGateway(hostType, targetEndpoint, m.adminSettingsPath); enterpriseUrl != "" {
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
	return configuredEndpoint, nil
}

func setHostConfigurationState(status *model.HostDetailedStatus, hostType model.HostType, actualPort int, configuredEndpoint, targetEndpoint string, pidsUnavailable bool) {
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

	if pidsUnavailable {
		// 进程表不可用：运行态属于未知，既不能断言「未运行」，也不能断言配置已匹配。
		// 安装态、版本、接管状态与可开启能力仍按磁盘与收据结论保留。
		status.PIDs = nil
		status.IsRunning = false
		status.ConfigurationState = model.ConfigStateUnavailable
	}
}

func (m *HostManager) readHostAppOrCLIStatusContext(parent context.Context, hostType model.HostType, scan *hostScan) (email *string, runtimeLocalKey, fromFallback bool, err error) {
	var snapshots []ProcessSnapshot
	if scan != nil {
		snapshots = scan.processes
	}
	info, err := m.probeLanguageServerUserStatusFromSnapshotContext(parent, hostType, snapshots)
	if info != nil {
		runtimeLocalKey = info.IsUsingLocalGeminiAPIKey
		if info.Email != "" && model.IsValidAccountEmail(info.Email) {
			trimmed := strings.TrimSpace(info.Email)
			email = &trimmed
		}
	}
	if err == nil && email != nil {
		return email, runtimeLocalKey, false, nil
	}
	if observed := m.observedHostEmail(hostType); observed != "" {
		return &observed, runtimeLocalKey, true, nil
	}
	return email, runtimeLocalKey, false, err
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
		email, _, _, err := m.readHostAppOrCLIStatusContext(parent, hostType, scan)
		return email, err
	}

	if hostType == model.HostTypeIDE || hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
		dbPath, err := statedb.ResolveStateDbPath(hostType)
		if err != nil {
			return nil, err
		}
		profile, err := statedb.NewSQLiteStateDbInjector().ReadProfile(parent, dbPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if profile != nil && model.IsValidAccountEmail(profile.Email) {
			email := strings.TrimSpace(profile.Email)
			return &email, nil
		}
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			if email, lsErr := m.probeLanguageServerEmailFromSnapshotContext(parent, string(model.HostTypeExtension), snapshots); lsErr == nil && email != nil && model.IsValidAccountEmail(*email) {
				trimmed := strings.TrimSpace(*email)
				return &trimmed, nil
			}
			extEmail, extErr := statedb.NewSQLiteStateDbInjector().ReadVsCodeExtensionEmail(parent, dbPath)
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
	LogProbeError("find host processes", err)
	return pids
}

func isProcessScanPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission)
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

type detectFlightKey struct {
	port       int
	generation uint64
}

type detectAllFlight struct {
	done    chan struct{}
	results []model.HostDetailedStatus
	err     error
}

// detectAllSharedContext 合并同代并发的非强制宿主探测，避免慢扫描或超时期间多路轮询
// 挤在 detectMu 门外串行排队触发 15s 等锁超时返回 nil。
func (m *HostManager) detectAllSharedContext(ctx context.Context, actualPort int) ([]model.HostDetailedStatus, error) {
	for attempt := 0; attempt < 2; attempt++ {
		generation := m.detectCacheGeneration.Load()
		key, flight, isLeader := m.joinOrStartDetectFlight(actualPort, generation)
		if isLeader {
			return m.runDetectFlight(ctx, key, flight, actualPort)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-flight.done:
			if errors.Is(flight.err, context.Canceled) && ctx.Err() == nil && attempt == 0 {
				continue
			}
			return append([]model.HostDetailedStatus(nil), flight.results...), flight.err
		}
	}
	return m.detectAllLockedContext(ctx, actualPort, false)
}

func (m *HostManager) joinOrStartDetectFlight(actualPort int, generation uint64) (detectFlightKey, *detectAllFlight, bool) {
	m.detectFlightMu.Lock()
	defer m.detectFlightMu.Unlock()
	if m.detectFlights == nil {
		m.detectFlights = make(map[detectFlightKey]*detectAllFlight, 2)
	}
	key := detectFlightKey{port: actualPort, generation: generation}
	if existing, ok := m.detectFlights[key]; ok {
		return key, existing, false
	}
	// 端口 0 表示不关心网关端口，可以并入任意同代探测。
	// 反过来，具体端口也要并入已经起飞的端口 0 探测，否则端口 0 先启动时会再扫一遍进程表。
	if actualPort == 0 {
		for k, existing := range m.detectFlights {
			if k.generation == generation {
				return k, existing, false
			}
		}
	} else if existing, ok := m.detectFlights[detectFlightKey{port: 0, generation: generation}]; ok {
		return detectFlightKey{port: 0, generation: generation}, existing, false
	}
	flight := &detectAllFlight{done: make(chan struct{})}
	m.detectFlights[key] = flight
	return key, flight, true
}

func (m *HostManager) finishDetectFlight(key detectFlightKey, flight *detectAllFlight) {
	m.detectFlightMu.Lock()
	if m.detectFlights[key] == flight {
		delete(m.detectFlights, key)
	}
	m.detectFlightMu.Unlock()
	close(flight.done)
}

func (m *HostManager) runDetectFlight(ctx context.Context, key detectFlightKey, flight *detectAllFlight, actualPort int) ([]model.HostDetailedStatus, error) {
	var (
		results []model.HostDetailedStatus
		err     error
	)
	defer func() {
		flight.results = append([]model.HostDetailedStatus(nil), results...)
		flight.err = err
		m.finishDetectFlight(key, flight)
	}()
	results, err = m.detectAllLockedContext(ctx, actualPort, false)
	return results, err
}
