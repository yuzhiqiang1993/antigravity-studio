package netops

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	regionTimeout        = 10 * time.Second
	regionClientTimeout  = 8 * time.Second
	accountRegionTimeout = 15 * time.Second
	maxRegionProbes      = 4
)

// DetectGlobalEgressRegion 通过 Google 条款页自动探测当前全局出站代理的实际出口国家/地区。
func (s *Service) DetectGlobalEgressRegion() (*model.EgressRegionResult, error) {
	if s.Clients == nil {
		return nil, network.ErrMissingOutboundClient
	}
	s.Clients.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), regionTimeout)
	defer cancel()
	client, cleanup := s.Clients.NewEphemeralAPIClient(regionClientTimeout)
	defer cleanup()
	return network.DetectEgressRegion(ctx, client), nil
}

// DetectAccountProxyEgressRegions 探测所有已配置有效专属代理的账号对应的出口国家/地区（按代理配置去重）。
func (s *Service) DetectAccountProxyEgressRegions(expected map[string]model.AccountProxyConfig) (map[string]model.EgressRegionResult, error) {
	out := map[string]model.EgressRegionResult{}
	if s.Accounts == nil || s.Clients == nil || len(expected) == 0 {
		return out, nil
	}

	type proxyGroup struct {
		rep     model.AccountInfo
		result  *model.EgressRegionResult
		members []string
	}
	groups := make(map[string]*proxyGroup)
	var keys []string
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		cfg, ok := expected[acc.ID]
		if !ok || acc.ProxyConfig == nil || !network.IsValidProxyConfig(*acc.ProxyConfig) {
			continue
		}
		key := network.CacheKey(*acc.ProxyConfig)
		if !network.IsValidProxyConfig(cfg) || network.CacheKey(cfg) != key {
			continue
		}
		grp, exists := groups[key]
		if !exists {
			grp = &proxyGroup{rep: acc}
			groups[key] = grp
			keys = append(keys, key)
		}
		grp.members = append(grp.members, acc.ID)
	}
	if len(keys) == 0 {
		return out, nil
	}

	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), accountRegionTimeout)
	defer cancel()

	// 每个不同代理只探测一次，在启动前限流。每个任务独占其分组的结果。
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxRegionProbes)
	for _, key := range keys {
		group := groups[key]
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			group.result = network.DetectEgressRegion(ctx, s.Clients.GetAPIClient(&group.rep))
		})
	}
	wg.Wait()

	for _, group := range groups {
		if group.result != nil {
			for _, id := range group.members {
				out[id] = *group.result
			}
		}
	}
	return out, nil
}

// GetAntigravityRegions 返回官方地区名单。force 请求立即刷新，连续点击仍会合并。
func (s *Service) GetAntigravityRegions(force bool) model.AntigravityRegions {
	if s.Clients == nil {
		return model.AntigravityRegions{Error: "出站网络尚未初始化"}
	}
	return s.Regions.Get(s.Tasks.OperationContext(), s.Clients.GetAPIClient(nil), force)
}

// ProbeCurrentNetwork 匿名探测当前全局出站路由的 Antigravity 可用性、出口地区与本地网关健康。
// 全程不携带任何 Google 账号凭据，也不复用旧连接池中的空闲隧道。
func (s *Service) ProbeCurrentNetwork() model.CurrentNetworkStatus {
	s.Clients.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), regionTimeout)
	defer cancel()

	cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
	if s.Config != nil {
		cfg = s.Config.GetOutboundProxy()
	}

	var client *http.Client
	if s.Clients != nil {
		var cleanup func()
		client, cleanup = s.Clients.NewEphemeralAPIClient(regionClientTimeout)
		defer cleanup()
	}

	return s.Clients.ProbeCurrentNetwork(ctx, network.CurrentNetworkOptions{
		Client:          client,
		OutboundConfig:  cfg,
		PublicRegionURL: network.CloudflareTraceURL,
		GatewayPort:     s.GatewayPort(),
		Regions:         s.Regions,
	})
}
