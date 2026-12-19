package network

import (
	"errors"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ErrCloudCodeUserAgentUnavailable 表示本机既未检测到任何已安装的 Antigravity 官方客户端，
// 也没有有效的本地构建缓存，拒绝伪造 User-Agent 向 Google 上游发包。
var ErrCloudCodeUserAgentUnavailable = errors.New("未检测到已安装的 Antigravity 官方客户端或本地构建记录，已拒绝伪造 User-Agent，请先安装或启动一次官方客户端")

func normalizeUAHeaderValue(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// ResolveCloudCodeUserAgentStrict 按调用者指定的优先级查找真实宿主 UA。
// 没有安装或观测证据时必须拒绝发包。
func ResolveCloudCodeUserAgentStrict(providers ...func() string) (string, error) {
	for _, provider := range providers {
		if provider != nil {
			if ua := normalizeUAHeaderValue(provider()); ua != "" {
				return ua, nil
			}
		}
	}
	return "", ErrCloudCodeUserAgentUnavailable
}

// CanAdvanceOfficialHostUserAgent 无 I/O 预检请求 User-Agent 是否可能推进任一官方宿主的构建档案。
// 用于网关入口快速短路，避免已知版本或非官方 UA 请求触发无谓的端口进程反查（lsof/netstat）。
func (h *HostProfiles) CanAdvanceOfficialHostUserAgent(ua string) (subclient string, ok bool) {
	if h == nil {
		return "", false
	}
	subclient, obsVer, obsCL, parsedOK := parseOfficialHostUserAgent(ua)
	if !parsedOK {
		return "", false
	}
	candVer, verOK := parseCloudCodeHostVersion(obsVer)
	if !verOK {
		return "", false
	}
	cleanCL := parseCloudCodeBuildCL(obsCL)

	h.mu.RLock()
	defer h.mu.RUnlock()

	if subclient == "cli" {
		if h.wouldAdvanceWireProfileLocked(model.HostTypeCLI, subclient, obsVer, cleanCL, candVer) {
			return subclient, true
		}
		return "", false
	}
	for _, hostKey := range []string{model.HostTypeApp, model.HostTypeExtension, model.HostTypeIDE} {
		if h.wouldAdvanceWireProfileLocked(hostKey, subclient, obsVer, cleanCL, candVer) {
			return subclient, true
		}
	}
	return "", false
}

func (h *HostProfiles) wouldAdvanceWireProfileLocked(hostKey, subclient, version, cleanCL string, candVer parsedCloudCodeVersion) bool {
	next, ok := h.mergeNextHostBuildProfileLocked(hostKey, subclient, version, cleanCL, candVer, true)
	return ok && next != h.profiles[hostKey]
}
