package host

import (
	"runtime"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (m *HostManager) detectIDEDetail(p hostDetectDetailParams) string {
	p.status.Version = readInstalledAppVersion(p.status.InstallPath)
	settingsFile, _ := hostSettingsPath(model.HostTypeIDE)
	store := m.ownershipStore
	envReceipt, _ := p.scan.readEnvironmentReceipt(store)
	launchReceipt, _ := p.scan.readLaunchReceipt(store)
	ideReceipt, _ := store.ReadIdeReceipt()
	if (envReceipt != nil && envReceipt.IdeOwner) ||
		(launchReceipt != nil && launchReceipt.IdeEndpoint != "") ||
		ideReceipt != nil ||
		checkProxyInSettings(settingsFile, p.actualPort) {
		p.status.IntegrationState = "MANAGED"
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
		return firstNonEmptyEndpoint(p.targetEndpoint, ideEP, launchEP, envEP)
	}
	return ""
}

func (m *HostManager) detectExtensionDetail(p hostDetectDetailParams) string {
	settingsFile, _ := hostSettingsPath(model.HostTypeExtension)
	store := m.ownershipStore
	extReceipt, _ := store.ReadExtensionReceipt()
	if extReceipt != nil {
		p.status.IntegrationState = "MANAGED"
		return extReceipt.ManagedEndpoint
	}
	if checkProxyInSettings(settingsFile, p.actualPort) {
		p.status.IntegrationState = "MANAGED"
		return p.targetEndpoint
	}
	return ""
}

func (m *HostManager) detectCLIDetail(p hostDetectDetailParams) string {
	if p.status.IsInstalled {
		// 真实执行 `agy --version` 读取版本；读不到即留空（前端隐藏版本徽章）
		p.status.Version = m.readCliVersionContext(p.ctx, p.status.InstallPath)
	}
	store := m.ownershipStore
	envReceipt, _ := p.scan.readEnvironmentReceipt(store)
	launchReceipt, _ := p.scan.readLaunchReceipt(store)
	if (envReceipt != nil && envReceipt.CliOwner) || (launchReceipt != nil && launchReceipt.CliEndpoint != "") {
		p.status.IntegrationState = "MANAGED"
		var launchEP, envEP string
		if launchReceipt != nil {
			launchEP = launchReceipt.CliEndpoint
		}
		if envReceipt != nil && envReceipt.CliOwner {
			envEP = envReceipt.ManagedEndpoint
		}
		return firstNonEmptyEndpoint(p.targetEndpoint, launchEP, envEP)
	}
	return ""
}

func (m *HostManager) detectAppDetail(p hostDetectDetailParams) string {
	p.status.Version = readInstalledAppVersion(p.status.InstallPath)
	if p.status.Version != "" && m.versionChecker != nil {
		m.versionChecker.NotifyResolvedVersion("app", p.status.Version)
	}
	shimInstalled := false
	if p.installation.Root != "" && (runtime.GOOS == "windows" || runtime.GOOS == "darwin") {
		bin, _ := appLanguageServerPaths(appLanguageServerRoot(p.installation), runtime.GOOS)
		isShim := isLegacyWindowsShim
		if runtime.GOOS == "darwin" {
			isShim = isLegacyMacShim
		}
		marked, _ := isShim(bin)
		shimInstalled = marked
	}
	store := m.ownershipStore
	envReceipt, _ := p.scan.readEnvironmentReceipt(store)
	launchReceipt, _ := p.scan.readLaunchReceipt(store)
	if shimInstalled || (envReceipt != nil && envReceipt.AppOwner) || (launchReceipt != nil && launchReceipt.AppEndpoint != "") {
		p.status.IntegrationState = "MANAGED"
		var launchEP, envEP string
		if launchReceipt != nil {
			launchEP = launchReceipt.AppEndpoint
		}
		if envReceipt != nil && envReceipt.AppOwner {
			envEP = envReceipt.ManagedEndpoint
		}
		return firstNonEmptyEndpoint(p.targetEndpoint, launchEP, envEP)
	}
	return ""
}
