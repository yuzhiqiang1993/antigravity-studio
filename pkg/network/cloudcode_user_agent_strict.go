package network

import (
	"errors"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ErrCloudCodeUserAgentUnavailable 表示本机既未检测到任何已安装的 Antigravity 官方客户端，
// 也没有有效的本地构建缓存，拒绝伪造 User-Agent 向 Google 上游发包。
var ErrCloudCodeUserAgentUnavailable = errors.New("未检测到已安装的 Antigravity 官方客户端或本地构建记录，已拒绝伪造 User-Agent，请先安装或启动一次官方客户端")

var (
	defaultCloudCodeUAMu       sync.RWMutex
	defaultCloudCodeUAProvider func() string
)

// SetDefaultCloudCodeUserAgentProvider 注册进程级本机宿主 UA 提供者（传 nil 可清除）。
func SetDefaultCloudCodeUserAgentProvider(provider func() string) {
	defaultCloudCodeUAMu.Lock()
	defaultCloudCodeUAProvider = provider
	defaultCloudCodeUAMu.Unlock()
}

func currentDefaultCloudCodeUAProvider() func() string {
	defaultCloudCodeUAMu.RLock()
	fn := defaultCloudCodeUAProvider
	defaultCloudCodeUAMu.RUnlock()
	return fn
}

func normalizeUAHeaderValue(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// ResolveCloudCodeUserAgentStrict 解析发往官方 CloudCode 的真实宿主 User-Agent。
// 依次检查：显式 provider → 进程级本机宿主提供者 → 进程内已观测/探测宿主档案（app > cli > extension > ide）；
// 全部缺失时返回 ErrCloudCodeUserAgentUnavailable，绝不回退任何硬编码版本号。
func ResolveCloudCodeUserAgentStrict(provider ...func() string) (string, error) {
	if len(provider) > 0 && provider[0] != nil {
		if ua := normalizeUAHeaderValue(provider[0]()); ua != "" {
			return ua, nil
		}
	}
	if defProvider := currentDefaultCloudCodeUAProvider(); defProvider != nil {
		if ua := normalizeUAHeaderValue(defProvider()); ua != "" {
			return ua, nil
		}
	}
	for _, hostType := range []string{model.HostTypeApp, model.HostTypeCLI, model.HostTypeExtension, model.HostTypeIDE} {
		if ua := CloudCodeUserAgentForHost(hostType, ""); ua != "" {
			return ua, nil
		}
	}
	return "", ErrCloudCodeUserAgentUnavailable
}

// CanAdvanceOfficialHostUserAgent 无 I/O 预检请求 User-Agent 是否可能推进任一官方宿主的构建档案。
// 用于网关入口快速短路，避免已知版本或非官方 UA 请求触发无谓的端口进程反查（lsof/netstat）。
func CanAdvanceOfficialHostUserAgent(ua string) (subclient string, ok bool) {
	subclient, obsVer, obsCL, parsedOK := parseOfficialHostUserAgent(ua)
	if !parsedOK {
		return "", false
	}
	candVer, verOK := parseCloudCodeHostVersion(obsVer)
	if !verOK {
		return "", false
	}
	cleanCL := parseCloudCodeBuildCL(obsCL)

	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()

	if subclient == "cli" {
		if wouldAdvanceWireProfileLocked(model.HostTypeCLI, subclient, obsVer, cleanCL, candVer) {
			return subclient, true
		}
		return "", false
	}
	for _, hostKey := range []string{model.HostTypeApp, model.HostTypeExtension, model.HostTypeIDE} {
		if wouldAdvanceWireProfileLocked(hostKey, subclient, obsVer, cleanCL, candVer) {
			return subclient, true
		}
	}
	return "", false
}

func wouldAdvanceWireProfileLocked(hostKey, subclient, version, cleanCL string, candVer parsedCloudCodeVersion) bool {
	cur := cloudCodeHostProfiles[hostKey]
	exactInstalled := false
	if entry, known := installedHostVersions[hostKey]; known && entry.installed {
		if _, instValid := parseCloudCodeHostVersion(entry.version); instValid {
			if version != entry.version {
				return false
			}
			exactInstalled = true
		}
	}
	next := CloudCodeHostBuildProfile{Subclient: subclient, Version: version, BuildCL: cleanCL}
	if cur.Version == version {
		if cleanCL == "" || compareCloudCodeBuildCL(cur.BuildCL, cleanCL) > 0 {
			next.BuildCL = cur.BuildCL
		}
		if subclient == "" || (cur.Subclient != "" && next.BuildCL == cur.BuildCL) {
			next.Subclient = cur.Subclient
		}
	} else if !exactInstalled {
		if old, ok := parseCloudCodeHostVersion(cur.Version); ok && compareCloudCodeHostVersion(candVer, old) <= 0 {
			return false
		}
	}
	return next != cur
}
