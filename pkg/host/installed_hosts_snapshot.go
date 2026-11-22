package host

import (
	"context"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// DetectInstalledHostsLocal 仅从本地安装目录与扩展目录探测 4 大宿主的安装态与真实版本号，
// 不扫描系统进程表、也不发起任何网络请求，专用于冷启动或请求前的真实宿主 UA 同步引导。
func DetectInstalledHostsLocal(ctx context.Context, customPaths map[string]string) []model.HostDetailedStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	hostTypes := []model.HostType{
		model.HostTypeApp,
		model.HostTypeCLI,
		model.HostTypeExtension,
		model.HostTypeIDE,
	}
	out := make([]model.HostDetailedStatus, 0, len(hostTypes))
	for _, hostType := range hostTypes {
		if ctx.Err() != nil {
			break
		}
		custom := strings.TrimSpace(customPaths[hostType])
		if custom == "" && hostType == model.HostTypeExtension {
			custom = strings.TrimSpace(customPaths[model.HostTypeVSCode])
		}
		status := model.HostDetailedStatus{Type: hostType}
		installation, installErr := resolveHostInstallation(ctx, hostType, custom)
		if installErr == nil {
			status.IsInstalled = true
			status.InstallPath = installation.Executable
			if runtime.GOOS == "darwin" && hostType != model.HostTypeCLI {
				status.InstallPath = installation.Root
			}
		}
		switch hostType {
		case model.HostTypeCLI:
			if status.IsInstalled {
				status.Version = readCliVersionContext(ctx, status.InstallPath)
			}
		case model.HostTypeExtension:
			setExtensionInstallation(&status, custom)
		default:
			if status.IsInstalled {
				status.Version = readInstalledAppVersion(status.InstallPath)
			}
		}
		out = append(out, status)
	}
	return out
}
