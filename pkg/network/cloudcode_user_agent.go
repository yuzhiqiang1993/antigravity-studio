package network

import (
	"maps"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// EnvCloudCodeURL 是覆盖官方 CloudCode 上游基地址的环境变量名。
const EnvCloudCodeURL = "ANTIGRAVITY_CLOUD_CODE_URL"

// DefaultCloudCodeHost 是官方 CloudCode 默认主机名。
const DefaultCloudCodeHost = "daily-cloudcode-pa.googleapis.com"

// DefaultCloudCodeBaseURL 是官方 CloudCode 默认基地址。
const DefaultCloudCodeBaseURL = "https://" + DefaultCloudCodeHost

// 官方 CloudCode 公共路径与外部探测端点常量。
const (
	CloudCodeAPIPath                  = "/v1internal:"
	CloudCodeQuotaSummaryPath         = CloudCodeAPIPath + "retrieveUserQuotaSummary"
	CloudCodeClaimResetPath           = CloudCodeAPIPath + "claimBankedQuotaReset"
	CloudCodeOnboardPath              = CloudCodeAPIPath + "onboardUser"
	MaxCatalogResponseBytes           = 8 << 20
	NetworkCheckUserAgent             = "Mozilla/5.0 AntigravityStudio-NetworkCheck"
	CloudCodeStreamGeneratePath       = CloudCodeAPIPath + "streamGenerateContent?alt=sse"
	CloudCodeLoadCodeAssistPath       = CloudCodeAPIPath + "loadCodeAssist"
	CloudCodeFetchAvailableModelsPath = CloudCodeAPIPath + "fetchAvailableModels"

	GoogleOAuthTokenURL      = "https://oauth2.googleapis.com/token"
	GoogleOAuthRevokeURL     = "https://oauth2.googleapis.com/revoke"
	GoogleCloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"
	AntigravityRegionsFAQURL = "https://antigravity.google/docs/faq/"
	GoogleTermsRegionURL     = "https://policies.google.com/terms?hl=en"
)

// EffectiveCloudCodeBaseURL 返回生效的 CloudCode 基地址（环境变量优先，回退默认地址）。
func EffectiveCloudCodeBaseURL() string {
	if envURL := CloudCodeEnvBaseURL(); envURL != "" {
		return envURL
	}
	return DefaultCloudCodeBaseURL
}

// DefaultCloudCodeHostSubclient 是 App 宿主的 subclient 标识；CLI 宿主不使用。
const DefaultCloudCodeHostSubclient = "hub"

// DefaultCloudCodeHosts 返回官方 CloudCode 默认主机列表（保持单一权威 daily 端点）。
func DefaultCloudCodeHosts() []string {
	return []string{
		DefaultCloudCodeBaseURL,
	}
}

// CloudCodeEnvBaseURL 返回环境变量配置的自定义 CloudCode 基地址（已去除首尾空白与末尾斜杠）。
func CloudCodeEnvBaseURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv(EnvCloudCodeURL)), "/")
}

// CloudCodeHostBuildProfile 描述单个宿主的 CloudCode 客户端标识（subclient/version/cl）。
type CloudCodeHostBuildProfile struct {
	Subclient string `json:"subclient,omitempty"`
	Version   string `json:"version"`
	BuildCL   string `json:"build_cl,omitempty"`
}

type installedHostEntry struct {
	installed bool
	version   string
	hub       CloudCodeHostBuildProfile // 编辑器捆绑的 Hub 可能独立版本化，仅限本次安装。
	local     CloudCodeHostBuildProfile // 从本地已安装官方二进制提取的真实构建（CL 与可选 Hub 版本）。
}

type parsedCloudCodeVersion struct {
	nums       [4]uint64
	prerelease string
}

// HostProfiles 把本机安装证据与线上观测按宿主分开，避免独立网关互相覆盖构建号。
type HostProfiles struct {
	mu        sync.RWMutex
	profiles  map[string]CloudCodeHostBuildProfile
	installed map[string]installedHostEntry
	observed  map[string]bool
}

func newHostProfiles() *HostProfiles {
	return &HostProfiles{
		profiles:  make(map[string]CloudCodeHostBuildProfile),
		installed: make(map[string]installedHostEntry),
		observed:  make(map[string]bool),
	}
}

// SetInstalledCloudCodeHosts 替换当前安装快照，仅对由“已安装”转为“未安装”的宿主清理档案。
func (h *HostProfiles) SetInstalledCloudCodeHosts(hosts []model.HostDetailedStatus) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	prev := maps.Clone(h.installed)
	clear(h.installed)
	for _, host := range hosts {
		if key := model.NormalizeOfficialCatalogHostType(host.Type); key != "" {
			version := ""
			var local CloudCodeHostBuildProfile
			if host.IsInstalled {
				version = strings.TrimSpace(host.Version)
				local = sanitizeLocalHostBuild(key, version, host.CloudCodeBuild)
			}
			entry := installedHostEntry{installed: host.IsInstalled, version: version, local: local}
			if old := prev[key]; old.installed && entry.installed && old.version == version {
				entry.hub = old.hub
			}
			h.installed[key] = entry
		}
	}
	for key, prevEntry := range prev {
		if prevEntry.installed && !h.installed[key].installed {
			delete(h.profiles, key)
			delete(h.observed, key)
		}
	}
}

func (h *HostProfiles) anyInstalledHostLocked() bool {
	for _, entry := range h.installed {
		if entry.installed {
			return true
		}
	}
	return false
}

// AdvanceCloudCodeHostBuild 以原子“比较并更新”语义前移宿主版本与构建 CL。
// CL 只属于同一宿主的同一完整版本。
func (h *HostProfiles) AdvanceCloudCodeHostBuild(version, buildCL string) bool {
	_, changed := h.AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, version, buildCL)
	return changed
}

// AdvanceHostBuildProfile 更新指定宿主的构建参数（app/cli/extension/ide）；仅同版本绑定真实 wire cl，更高版本清理旧 cl。
func (h *HostProfiles) AdvanceHostBuildProfile(hostType, subclient, version, buildCL string) (CloudCodeHostBuildProfile, bool) {
	return h.advanceHostBuildProfile(hostType, subclient, version, buildCL, false)
}

func (h *HostProfiles) advanceHostBuildProfile(hostType, subclient, version, buildCL string, wireObserved bool) (CloudCodeHostBuildProfile, bool) {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		return CloudCodeHostBuildProfile{}, false
	}
	version = strings.TrimSpace(version)
	cleanCL := parseCloudCodeBuildCL(buildCL)
	subclient = strings.ToLower(strings.TrimSpace(subclient))
	if !matchesHostSubclient(hostKey, subclient, wireObserved) {
		return CloudCodeHostBuildProfile{}, false
	}
	if hostKey == model.HostTypeApp && subclient == "" {
		subclient = DefaultCloudCodeHostSubclient
	}

	candVer, verOK := parseCloudCodeHostVersion(version)
	if !verOK {
		return CloudCodeHostBuildProfile{}, false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	cur := h.profiles[hostKey]
	entry, known := h.installed[hostKey]
	next, ok := h.mergeNextHostBuildProfileLocked(hostKey, subclient, version, cleanCL, candVer, wireObserved)
	if !ok {
		return cur, false
	}
	if !wireObserved && h.observed[hostKey] && !(known && entry.installed && entry.version == version) {
		if old, parsedOK := parseCloudCodeHostVersion(cur.Version); parsedOK && compareCloudCodeHostVersion(candVer, old) <= 0 {
			return cur, false
		}
		if cur.Version == version && (cleanCL == "" || compareCloudCodeBuildCL(cur.BuildCL, cleanCL) >= 0) {
			return cur, false
		}
		if known && !entry.installed {
			return cur, false
		}
	}
	h.profiles[hostKey] = next
	if wireObserved {
		if entry.hub.Version != "" {
			entry.hub = CloudCodeHostBuildProfile{}
			h.installed[hostKey] = entry
		}
		h.observed[hostKey] = true
	} else if cur.Version != next.Version {
		delete(h.observed, hostKey)
	}
	return next, next != cur
}

func (h *HostProfiles) mergeNextHostBuildProfileLocked(
	hostKey, subclient, version, cleanCL string,
	candVer parsedCloudCodeVersion,
	allowInvalidInstalled bool,
) (CloudCodeHostBuildProfile, bool) {
	cur := h.profiles[hostKey]
	exactInstalled := false
	if entry, known := h.installed[hostKey]; known && entry.installed {
		if _, instValid := parseCloudCodeHostVersion(entry.version); instValid {
			if version != entry.version {
				return cur, false
			}
			exactInstalled = true
		} else if !allowInvalidInstalled {
			return cur, false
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
			return cur, false
		}
	}
	return next, true
}

// ObserveCloudCodeUserAgentForHost 只保存与请求来源一致的构建，未标示子客户端的请求须先确认编辑器归属。
func (h *HostProfiles) ObserveCloudCodeUserAgentForHost(hostType, ua string) (hostKey string, profile CloudCodeHostBuildProfile, changed bool) {
	subclient, obsVer, obsCL, ok := parseOfficialHostUserAgent(ua)
	if !ok {
		return "", CloudCodeHostBuildProfile{}, false
	}
	hostKey = model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" && strings.TrimSpace(hostType) == "" {
		if subclient == "hub" {
			hostKey = model.HostTypeApp
		} else {
			hostKey = model.NormalizeCoreHostType(subclient)
		}
	}
	profile, changed = h.advanceHostBuildProfile(hostKey, subclient, obsVer, obsCL, true)
	return hostKey, profile, changed
}

func parseCloudCodeHostVersion(version string) (parsedCloudCodeVersion, bool) {
	var parsed parsedCloudCodeVersion
	core, pre, hasPre := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > len(parsed.nums) {
		return parsed, false
	}
	for i, part := range parts {
		if part == "" {
			return parsed, false
		}
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return parsed, false
			}
		}
		value, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parsed, false
		}
		parsed.nums[i] = value
	}
	if hasPre {
		if !isValidCloudCodePrerelease(pre) {
			return parsedCloudCodeVersion{}, false
		}
		parsed.prerelease = pre
	}
	return parsed, true
}

func isValidCloudCodePrerelease(pre string) bool {
	if len(pre) == 0 || len(pre) > 32 {
		return false
	}
	isAlnum := func(b byte) bool {
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
	}
	if !isAlnum(pre[0]) || !isAlnum(pre[len(pre)-1]) {
		return false
	}
	for i := 0; i < len(pre); i++ {
		c := pre[i]
		if !isAlnum(c) && c != '.' && c != '-' {
			return false
		}
		if c == '.' && i > 0 && pre[i-1] == '.' {
			return false
		}
	}
	return true
}

func compareCloudCodeHostVersion(left, right parsedCloudCodeVersion) int {
	for i := range left.nums {
		if left.nums[i] < right.nums[i] {
			return -1
		}
		if left.nums[i] > right.nums[i] {
			return 1
		}
	}
	if left.prerelease == right.prerelease {
		return 0
	}
	if left.prerelease == "" {
		return 1
	}
	if right.prerelease == "" {
		return -1
	}
	return strings.Compare(left.prerelease, right.prerelease)
}

// CloudCodeUserAgent formats a native CloudCode UA using the supplied declared version.
// subclient is "hub" for the App and may be empty for the IDE. An unknown version
// is omitted.
func CloudCodeUserAgent(version, subclient string) string {
	return CloudCodeUserAgentWithBuild(version, subclient, "")
}

// CloudCodeUserAgentWithBuild formats a native CloudCode UA and optionally appends the observed build CL.
func CloudCodeUserAgentWithBuild(version, subclient, buildCL string) string {
	product := "antigravity"
	if subclient = cloudCodeUserAgentToken(subclient); subclient != "" {
		product += "/" + subclient
	}
	if version = cloudCodeUserAgentToken(version); version != "" {
		product += "/" + version
	}
	if cleanCL := parseCloudCodeBuildCL(buildCL); cleanCL != "" {
		return product + " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + "; cl=" + cleanCL + ")"
	}
	return product + " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + ")"
}

// UserAgent 返回有安装证据或缓存记录的首个官方宿主 UA。
func (h *HostProfiles) UserAgent() string {
	for _, hostType := range model.OfficialCatalogHostPriority() {
		if ua := h.CloudCodeUserAgentForHost(hostType, ""); ua != "" {
			return ua
		}
	}
	return ""
}

func parseCloudCodeBuildCL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 16 {
		return ""
	}
	val, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || val == 0 {
		return ""
	}
	return strconv.FormatUint(val, 10)
}

func compareCloudCodeBuildCL(left, right string) int {
	lv, errL := strconv.ParseUint(left, 10, 64)
	rv, errR := strconv.ParseUint(right, 10, 64)
	if errL != nil || errR != nil {
		return 0
	}
	if lv < rv {
		return -1
	}
	if lv > rv {
		return 1
	}
	return 0
}

// CloudCodeUserAgentForHost 根据目标宿主（app/cli/extension/ide）构造官方 CloudCode User-Agent。
// 若该宿主既无真实探测版本也无缓存构建版本，返回空串（绝不输出无版本号的残缺 UA）。
func (h *HostProfiles) CloudCodeUserAgentForHost(hostType, detectedVersion string) string {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		return ""
	}
	p := normalizeHostBuildProfile(hostKey, h.effectiveHostProfile(hostKey, strings.TrimSpace(detectedVersion)))
	if p.Version == "" {
		return ""
	}
	return CloudCodeUserAgentWithBuild(p.Version, p.Subclient, p.BuildCL)
}

// HostBuild 在目录锁内只读指定宿主的规范化构建档案，不探测进程，也不回退到其他宿主。
func (h *HostProfiles) HostBuild(host string) CloudCodeHostBuildProfile {
	key := model.NormalizeOfficialCatalogHostType(host)
	if h == nil || key == "" {
		return CloudCodeHostBuildProfile{}
	}
	return normalizeHostBuildProfile(key, h.effectiveHostProfile(key, ""))
}

func (h *HostProfiles) effectiveHostProfile(hostKey, detectedVersion string) CloudCodeHostBuildProfile {
	if h == nil {
		if _, ok := parseCloudCodeHostVersion(detectedVersion); ok {
			return CloudCodeHostBuildProfile{Version: detectedVersion}
		}
		return CloudCodeHostBuildProfile{}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.effectiveHostProfileLocked(hostKey, detectedVersion)
}

func (h *HostProfiles) effectiveHostProfileLocked(hostKey, detectedVersion string) CloudCodeHostBuildProfile {
	cached := h.profiles[hostKey]
	if entry, known := h.installed[hostKey]; known {
		if !entry.installed {
			if detectedVersion == "" && cached.Version != "" && (h.observed[hostKey] || !h.anyInstalledHostLocked()) {
				return cached
			}
			return CloudCodeHostBuildProfile{}
		}
		if detectedVersion != "" && detectedVersion != entry.version {
			return CloudCodeHostBuildProfile{}
		}
		targetVer := detectedVersion
		if targetVer == "" {
			targetVer = entry.version
		}
		if _, valid := parseCloudCodeHostVersion(targetVer); !valid {
			if detectedVersion == "" && h.observed[hostKey] && cached.Version != "" {
				return cached
			}
			return CloudCodeHostBuildProfile{}
		}
		if hostKey == model.HostTypeIDE || hostKey == model.HostTypeExtension {
			hub := entry.hub
			if entry.local.Subclient == "hub" && entry.local.Version != "" {
				hub = preferBuildProfile(hub, entry.local)
			}
			if hub.Version != "" {
				return hub
			}
		}
		base := CloudCodeHostBuildProfile{Version: targetVer}
		if cached.Version == targetVer {
			base = cached
		}
		if entry.local.Version == targetVer {
			base = preferBuildProfile(base, entry.local)
		}
		return base
	}
	if detectedVersion == "" {
		return cached
	}
	if _, valid := parseCloudCodeHostVersion(detectedVersion); !valid {
		return CloudCodeHostBuildProfile{}
	}
	if cached.Version != detectedVersion {
		return CloudCodeHostBuildProfile{Version: detectedVersion}
	}
	return cached
}

// Only accept a single product token, never header lines or comment delimiters.
func cloudCodeUserAgentToken(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	token := fields[0]
	for _, c := range token {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._+-", c)) {
			return ""
		}
	}
	return token
}
