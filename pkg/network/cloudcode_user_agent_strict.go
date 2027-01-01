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
	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, host := range model.OfficialCatalogHostPriority() {
		if !matchesHostSubclient(host, subclient, true) {
			continue
		}
		next, ok := h.mergeNextHostBuildProfileLocked(host, subclient, obsVer, obsCL, candVer, true)
		if ok && next != h.profiles[host] {
			return subclient, true
		}
	}
	return "", false
}

// ObserveEditorHub 仅用于已确认编辑器进程归属的目录请求。保留整组运行时版本和 CL，
// 不把 Hub 构建号套到扩展安装版本上，并返回当前编辑器安装版本供持久化绑定。
func (h *HostProfiles) ObserveEditorHub(host, ua string) (CloudCodeHostBuildProfile, string, bool) {
	host = model.NormalizeOfficialCatalogHostType(host)
	if h == nil || host != model.HostTypeExtension && host != model.HostTypeIDE {
		return CloudCodeHostBuildProfile{}, "", false
	}
	sub, version, cl, ok := parseOfficialHostUserAgent(ua)
	candVer, valid := parseCloudCodeHostVersion(version)
	if !ok || !valid || sub != "hub" || cl == "" {
		return CloudCodeHostBuildProfile{}, "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.installed[host]
	if _, instValid := parseCloudCodeHostVersion(entry.version); !entry.installed || !instValid || version == entry.version {
		return CloudCodeHostBuildProfile{}, "", false
	}
	if !isNewerHubBuild(entry.hub, candVer, cl) {
		return entry.hub, entry.version, false
	}
	prevEffective := h.effectiveHostProfileLocked(host, "")
	entry.hub = CloudCodeHostBuildProfile{Subclient: sub, Version: version, BuildCL: cl}
	h.installed[host] = entry
	nextEffective := h.effectiveHostProfileLocked(host, "")
	return entry.hub, entry.version, nextEffective != prevEffective
}

// RestoreEditorHub 仅用于冷启动从持久化缓存恢复与当前编辑器安装版本匹配的独立 Hub 构建。
func (h *HostProfiles) RestoreEditorHub(host, installedVersion, subclient, version, buildCL string) bool {
	host = model.NormalizeOfficialCatalogHostType(host)
	if h == nil || host != model.HostTypeExtension && host != model.HostTypeIDE {
		return false
	}
	installedVersion = strings.TrimSpace(installedVersion)
	subclient = strings.ToLower(strings.TrimSpace(subclient))
	version = strings.TrimSpace(version)
	cleanCL := parseCloudCodeBuildCL(buildCL)
	candVer, valid := parseCloudCodeHostVersion(version)
	if subclient != "hub" || !valid || cleanCL == "" || installedVersion == "" || version == installedVersion {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.installed[host]
	if !entry.installed || entry.version != installedVersion || !isNewerHubBuild(entry.hub, candVer, cleanCL) {
		return false
	}
	entry.hub = CloudCodeHostBuildProfile{Subclient: subclient, Version: version, BuildCL: cleanCL}
	h.installed[host] = entry
	return true
}

func isNewerHubBuild(current CloudCodeHostBuildProfile, candVer parsedCloudCodeVersion, candCL string) bool {
	if current.Version == "" {
		return true
	}
	if curVer, ok := parseCloudCodeHostVersion(current.Version); ok {
		if cmp := compareCloudCodeHostVersion(candVer, curVer); cmp != 0 {
			return cmp > 0
		}
	}
	return compareCloudCodeBuildCL(current.BuildCL, candCL) < 0
}

func sanitizeLocalHostBuild(hostKey, installedVersion string, raw model.HostCloudCodeBuild) CloudCodeHostBuildProfile {
	version := strings.TrimSpace(raw.Version)
	cleanCL := parseCloudCodeBuildCL(raw.BuildCL)
	subclient := strings.ToLower(strings.TrimSpace(raw.Subclient))
	if version == "" || cleanCL == "" {
		return CloudCodeHostBuildProfile{}
	}
	if _, ok := parseCloudCodeHostVersion(version); !ok {
		return CloudCodeHostBuildProfile{}
	}
	if !matchesHostSubclient(hostKey, subclient, false) {
		return CloudCodeHostBuildProfile{}
	}
	switch hostKey {
	case model.HostTypeApp:
		if installedVersion != "" && version != installedVersion {
			return CloudCodeHostBuildProfile{}
		}
		subclient = DefaultCloudCodeHostSubclient
	case model.HostTypeCLI:
		if installedVersion != "" && version != installedVersion {
			return CloudCodeHostBuildProfile{}
		}
		subclient = "cli"
	case model.HostTypeIDE, model.HostTypeExtension:
		if subclient != "hub" && installedVersion != "" && version != installedVersion {
			return CloudCodeHostBuildProfile{}
		}
	}
	return CloudCodeHostBuildProfile{Subclient: subclient, Version: version, BuildCL: cleanCL}
}

func normalizeHostBuildProfile(hostKey string, p CloudCodeHostBuildProfile) CloudCodeHostBuildProfile {
	if p.Version == "" {
		return CloudCodeHostBuildProfile{}
	}
	if hostKey == model.HostTypeApp {
		p.Subclient = DefaultCloudCodeHostSubclient
	} else if hostKey == model.HostTypeCLI && p.Subclient == "" {
		p.Subclient = "cli"
	}
	return p
}

// preferBuildProfile 在同宿主的两个构建档案间择优（版本号优先，其次 CL 更高，平局保留 primary）。
func preferBuildProfile(primary, secondary CloudCodeHostBuildProfile) CloudCodeHostBuildProfile {
	if primary.Version == "" {
		return secondary
	}
	if secondary.Version == "" {
		return primary
	}
	pVer, pOK := parseCloudCodeHostVersion(primary.Version)
	sVer, sOK := parseCloudCodeHostVersion(secondary.Version)
	if pOK && sOK {
		if cmp := compareCloudCodeHostVersion(pVer, sVer); cmp > 0 {
			return primary
		} else if cmp < 0 {
			return secondary
		}
	}
	if primary.BuildCL == "" && secondary.BuildCL != "" {
		return secondary
	}
	if primary.BuildCL != "" && secondary.BuildCL == "" {
		return primary
	}
	if primary.BuildCL != "" && secondary.BuildCL != "" {
		if cmp := compareCloudCodeBuildCL(primary.BuildCL, secondary.BuildCL); cmp < 0 {
			return secondary
		} else if cmp > 0 {
			return primary
		}
	}
	if primary.Subclient == "" && secondary.Subclient != "" {
		return secondary
	}
	return primary
}

// Hub 流量可能来自编辑器。其余有明确标识的客户端不能跨宿主写入。
func matchesHostSubclient(host, subclient string, fromRequest bool) bool {
	switch subclient {
	case "":
		return !fromRequest || host == model.HostTypeExtension || host == model.HostTypeIDE
	case "hub":
		return host != model.HostTypeCLI
	case "cli", "ide", "vscode", "extension":
		return model.NormalizeCoreHostType(subclient) == host
	}
	return false
}

func parseOfficialHostUserAgent(ua string) (subclient, version, buildCL string, ok bool) {
	if strings.ContainsAny(ua, "\r\n\x00") || strings.Contains(ua, "google-api-nodejs-client") {
		return "", "", "", false
	}
	product, meta, _ := strings.Cut(strings.TrimSpace(ua), "(")
	name, rest, found := strings.Cut(strings.TrimSpace(product), "/")
	if !found || !strings.EqualFold(name, "antigravity") {
		return "", "", "", false
	}
	subclient, version, found = strings.Cut(rest, "/")
	if !found {
		subclient, version = "", rest
	} else if subclient == "" {
		return "", "", "", false
	}
	subclient = strings.ToLower(subclient)
	meta, _, closed := strings.Cut(meta, ")")
	client, fields, _ := strings.Cut(meta, ";")
	// 旧版 Node 客户端也使用 antigravity/<版本>，不能据此更新语言服务的档案。
	if subclient != "hub" && subclient != "cli" && (!closed || !strings.EqualFold(strings.TrimSpace(client), "aidev_client")) {
		return "", "", "", false
	}
	if closed {
		for part := range strings.SplitSeq(fields, ";") {
			if k, v, found := strings.Cut(part, "="); found && strings.EqualFold(strings.TrimSpace(k), "cl") {
				buildCL = parseCloudCodeBuildCL(v)
			}
		}
	}
	return subclient, version, buildCL, subclient != "" || buildCL != ""
}
