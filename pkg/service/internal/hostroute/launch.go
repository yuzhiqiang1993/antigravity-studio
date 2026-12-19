package hostroute

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func bindHostLaunchProxyResolver(pm *host.ProcessManager, configStore *store.ConfigStore) {
	if pm == nil {
		return
	}
	if configStore == nil {
		pm.SetLaunchProxyEnvResolver(nil)
		return
	}
	pm.SetLaunchProxyEnvResolver(func(ctx context.Context) (string, string) {
		cfg := configStore.ReadOnlySnapshot()
		if !cfg.IsHostLaunchProxyEnvEnabled() {
			return "", ""
		}
		targets := network.ResolveHostLaunchProxyTargets(ctx, cfg.OutboundProxy, cfg.EffectiveGoProxyPort())
		return targets.HTTPProxyURL, targets.HTTPSProxyURL
	})
}

func SyncLaunchConfig(pm *host.ProcessManager, configStore *store.ConfigStore) {
	if pm == nil {
		return
	}
	bindHostLaunchProxyResolver(pm, configStore)
	if configStore != nil {
		cfg := configStore.ReadOnlySnapshot()
		pm.SetCustomPaths(cfg.CustomHostPaths)
		pm.SetCustomLaunchArgs(cfg.CustomHostLaunchArgs)
		pm.SetExcludedLaunchInjections(cfg.HostLaunchExcludedInjections)
		pm.SetRemoteDebugLaunch(model.HostTypeApp, model.NormalizeComposerHUDConfig(cfg.ComposerHUD).AutoInject)
	}
}
