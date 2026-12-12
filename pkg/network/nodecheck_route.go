package network

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// NodeCheckDirectAllowed reports whether an anonymous direct comparison is permitted.
// A configured proxy is never bypassed because it is unavailable. The caller must
// still construct an explicitly direct client rather than reuse automatic routing.
func NodeCheckDirectAllowed(cfg model.OutboundProxyConfig, gatewayPort int) bool {
	return nodeCheckDirectAllowed(cfg, environmentMapForProxy(), gatewayPort, detectNativeSystemProxiesCached)
}

func nodeCheckDirectAllowed(
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	gatewayPort int,
	systemProxies func() []model.NetworkProxyEndpoint,
) bool {
	if cfg.Mode == model.OutboundProxyModeDirect {
		return true
	}
	if cfg.Mode != "" && cfg.Mode != model.OutboundProxyModeAuto {
		return false
	}
	// Auto ignores the manual draft. Fresh installs already have 127.0.0.1:7890
	// in that draft, even when the user has never installed a proxy.
	if len(excludeSelfProxy(systemProxies(), gatewayPort)) != 0 {
		return false
	}
	// Invalid or unsupported proxy URLs must not turn into direct-route consent.
	// NO_PROXY only describes selected destinations, while a node check uses
	// several independent services.
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if strings.TrimSpace(environment[key]) != "" {
			return false
		}
	}
	return true
}
