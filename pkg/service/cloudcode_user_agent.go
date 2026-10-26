package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func cloudCodeUserAgentProvider(manager *host.HostManager, config *store.ConfigStore) func() string {
	return func() string {
		if manager == nil {
			return network.FallbackCloudCodeUserAgent()
		}
		if config != nil {
			manager.SetCustomPaths(config.Get().CustomHostPaths)
		}
		return manager.CloudCodeUserAgent()
	}
}
