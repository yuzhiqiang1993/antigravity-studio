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

// SetExcludedLaunchInjections 注入各桌面宿主被用户显式移除的自动注入项映射。
func (p *ProcessManager) SetExcludedLaunchInjections(excluded map[string][]string) {
	if p == nil {
		return
	}
	normalized := model.NormalizeHostLaunchExcludedInjections(excluded)
	p.excludedInjectionsMu.Lock()
	defer p.excludedInjectionsMu.Unlock()
	p.excludedInjections = normalized
}

func (p *ProcessManager) isLaunchInjectionExcluded(hostType model.HostType, id string) bool {
	if p == nil {
		return false
	}
	p.excludedInjectionsMu.RLock()
	excluded := p.excludedInjections
	p.excludedInjectionsMu.RUnlock()
	return model.HostLaunchInjectionExcluded(excluded, hostType, id)
}

func (p *ProcessManager) resolveHostLaunchArgs(hostType model.HostType, extraArgs []string) ([]string, error) {
	customArgs, err := model.ParseHostLaunchArgs(p.customHostLaunchArgs(hostType))
	if err != nil {
		return nil, fmt.Errorf("parse %s launch arguments: %w", hostType, err)
	}
	args := make([]string, 0, len(customArgs)+len(extraArgs)+1)
	args = append(args, customArgs...)
	args = append(args, extraArgs...)
	if p.shouldLaunchWithRemoteDebug(hostType) &&
		!p.isLaunchInjectionExcluded(hostType, model.HostLaunchInjectionArgRemoteDebug) &&
		!containsArgPrefix(args, "--remote-debugging-port") {
		args = append(args, "--remote-debugging-port=0")
	}
	return args, nil
}
