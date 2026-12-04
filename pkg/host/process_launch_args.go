package host

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// SetCustomLaunchArgs 注入桌面宿主自定义附加启动参数映射。
func (p *ProcessManager) SetCustomLaunchArgs(args map[string]string) {
	p.customLaunchArgsMu.Lock()
	defer p.customLaunchArgsMu.Unlock()
	p.customLaunchArgs = make(map[string]string, len(args))
	for key, value := range args {
		p.customLaunchArgs[key] = value
	}
}

// CustomLaunchArgsCopy 返回当前生效的自定义宿主启动参数浅拷贝。
func (p *ProcessManager) CustomLaunchArgsCopy() map[string]string {
	p.customLaunchArgsMu.RLock()
	defer p.customLaunchArgsMu.RUnlock()
	out := make(map[string]string, len(p.customLaunchArgs))
	for key, value := range p.customLaunchArgs {
		out[key] = value
	}
	return out
}

func hostSettingWithExtensionAlias(hostType model.HostType, values map[string]string) string {
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	value := strings.TrimSpace(values[string(hostType)])
	if value == "" && hostType == model.HostTypeExtension {
		value = strings.TrimSpace(values[string(model.HostTypeVSCode)])
	}
	return value
}

func (p *ProcessManager) customHostLaunchArgs(hostType model.HostType) string {
	p.customLaunchArgsMu.RLock()
	defer p.customLaunchArgsMu.RUnlock()
	return hostSettingWithExtensionAlias(hostType, p.customLaunchArgs)
}

func (p *ProcessManager) resolveHostLaunchArgs(hostType model.HostType, extraArgs []string) ([]string, error) {
	customArgs, err := model.ParseHostLaunchArgs(p.customHostLaunchArgs(hostType))
	if err != nil {
		return nil, fmt.Errorf("parse %s launch arguments: %w", hostType, err)
	}
	args := make([]string, 0, len(customArgs)+len(extraArgs)+1)
	args = append(args, customArgs...)
	args = append(args, extraArgs...)
	if p.shouldLaunchWithRemoteDebug(hostType) && !containsArgPrefix(args, "--remote-debugging-port") {
		args = append(args, "--remote-debugging-port=0")
	}
	return args, nil
}
