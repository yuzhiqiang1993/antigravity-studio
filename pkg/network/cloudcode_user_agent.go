package network

import (
	"encoding/json"
	"maps"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// EnvCloudCodeURL 是覆盖官方 CloudCode 上游基地址的环境变量名。
const EnvCloudCodeURL = "ANTIGRAVITY_CLOUD_CODE_URL"

// DefaultCloudCodeHost 是官方 CloudCode 默认主机名。
const DefaultCloudCodeHost = "daily-cloudcode-pa.googleapis.com"

// DefaultCloudCodeBaseURL 是官方 CloudCode 默认基地址。
const DefaultCloudCodeBaseURL = "https://" + DefaultCloudCodeHost

// EffectiveCloudCodeBaseURL 返回生效的 CloudCode 基地址（环境变量优先，回退默认地址）。
func EffectiveCloudCodeBaseURL() string {
	if envURL := CloudCodeEnvBaseURL(); envURL != "" {
		return envURL
	}
	return DefaultCloudCodeBaseURL
}

// DefaultCloudCodeHostSubclient 是 App 宿主的 subclient 标识；CLI 宿主不使用。
const DefaultCloudCodeHostSubclient = "hub"

// DefaultCloudCodeHosts 返回官方 CloudCode 默认主机列表。
func DefaultCloudCodeHosts() []string {
	return []string{
		DefaultCloudCodeBaseURL,
		"https://cloudcode-pa.googleapis.com",
	}
}

// CloudCodeEnvBaseURL 返回环境变量配置的自定义 CloudCode 基地址（已去除首尾空白与末尾斜杠）。
func CloudCodeEnvBaseURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv(EnvCloudCodeURL)), "/")
}

// ParseCloudCodeProjectID 从 loadCodeAssist 响应中提取 cloudaicompanionProject。
// 兼容顶层与 {"response": ...} 包装，支持字符串与 {"id": "..."} 对象格式。
func ParseCloudCodeProjectID(body []byte) string {
	var root struct {
		Project  json.RawMessage `json:"cloudaicompanionProject"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}
	if len(root.Response) > 0 {
		var nested struct {
			Project json.RawMessage `json:"cloudaicompanionProject"`
		}
		if json.Unmarshal(root.Response, &nested) == nil {
			if id := parseCloudCodeProjectField(nested.Project); id != "" {
				return id
			}
		}
	}
	return parseCloudCodeProjectField(root.Project)
}

func parseCloudCodeProjectField(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var project string
	if json.Unmarshal(raw, &project) == nil {
		return strings.TrimSpace(project)
	}
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.ID)
	}
	return ""
}

// CloudCodeHostBuildProfile 描述单个宿主的 CloudCode 客户端标识（subclient/version/cl）。
type CloudCodeHostBuildProfile struct {
	Subclient string
	Version   string
	BuildCL   string
}

type installedHostEntry struct {
	installed bool
	version   string
}

type parsedCloudCodeVersion struct {
	nums       [4]uint64
	prerelease string
}

var (
	cloudCodeHostVersionMu sync.Mutex
	cloudCodeHostProfiles  = make(map[string]CloudCodeHostBuildProfile)
	installedHostVersions  = make(map[string]installedHostEntry)
	wireObservedHosts      = make(map[string]bool)
)

// SetInstalledCloudCodeHosts 替换当前安装快照，仅对由“已安装”转为“未安装”的宿主清理档案。
func SetInstalledCloudCodeHosts(hosts []model.HostDetailedStatus) {
	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()
	prev := maps.Clone(installedHostVersions)
	clear(installedHostVersions)
	for _, h := range hosts {
		if key := model.NormalizeOfficialCatalogHostType(h.Type); key != "" {
			version := ""
			if h.IsInstalled {
				version = strings.TrimSpace(h.Version)
			}
			installedHostVersions[key] = installedHostEntry{installed: h.IsInstalled, version: version}
		}
	}
	for key, prevEntry := range prev {
		if prevEntry.installed && !installedHostVersions[key].installed {
			delete(cloudCodeHostProfiles, key)
			delete(wireObservedHosts, key)
		}
	}
}

func anyInstalledHostLocked() bool {
	for _, entry := range installedHostVersions {
		if entry.installed {
			return true
		}
	}
	return false
}

// CloudCodeHostVersion 返回当前进程用于官方请求的宿主版本。
func CloudCodeHostVersion() string {
	version, _ := CloudCodeHostBuild()
	return version
}

// CloudCodeHostBuild 返回当前进程用于官方请求的宿主版本与构建 CL。
func CloudCodeHostBuild() (version, buildCL string) {
	p := effectiveHostProfile(model.HostTypeApp, "")
	return p.Version, p.BuildCL
}

// SetCloudCodeHostVersion 更新当前进程使用的宿主版本。
// 接受 2~4 段数字版本号及可选合法预发布后缀；生产代码应优先使用 AdvanceCloudCodeHostVersion。
func SetCloudCodeHostVersion(version string) bool {
	version = strings.TrimSpace(version)
	if _, ok := parseCloudCodeHostVersion(version); !ok {
		return false
	}
	cloudCodeHostVersionMu.Lock()
	if cloudCodeHostProfiles[model.HostTypeApp].Version != version {
		cloudCodeHostProfiles[model.HostTypeApp] = CloudCodeHostBuildProfile{
			Subclient: DefaultCloudCodeHostSubclient, Version: version,
		}
		delete(wireObservedHosts, model.HostTypeApp)
	}
	cloudCodeHostVersionMu.Unlock()
	return true
}

// AdvanceCloudCodeHostVersion 更新历史版本，不能覆盖当前本机安装的版本。
func AdvanceCloudCodeHostVersion(version string) bool {
	return AdvanceCloudCodeHostBuild(version, "")
}

// AdvanceCloudCodeHostBuild 以原子“比较并更新”语义前移宿主版本与构建 CL。
// CL 只属于同一宿主的同一完整版本。
func AdvanceCloudCodeHostBuild(version, buildCL string) bool {
	_, changed := AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, version, buildCL)
	return changed
}

// AdvanceHostBuildProfile 更新指定宿主的构建参数（app/cli/extension/ide）；仅同版本绑定真实 wire cl，更高版本清理旧 cl。
func AdvanceHostBuildProfile(hostType, subclient, version, buildCL string) (CloudCodeHostBuildProfile, bool) {
	return advanceHostBuildProfile(hostType, subclient, version, buildCL, false)
}

func advanceHostBuildProfile(hostType, subclient, version, buildCL string, wireObserved bool) (CloudCodeHostBuildProfile, bool) {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		return CloudCodeHostBuildProfile{}, false
	}
	version = strings.TrimSpace(version)
	cleanCL := parseCloudCodeBuildCL(buildCL)
	subclient = strings.ToLower(strings.TrimSpace(subclient))
	if subclient != "" && subclient != "hub" && subclient != "cli" {
		return CloudCodeHostBuildProfile{}, false
	}
	if (hostKey == model.HostTypeApp && subclient == "cli") || (hostKey == model.HostTypeCLI && subclient == "hub") {
		return CloudCodeHostBuildProfile{}, false
	}
	if hostKey == model.HostTypeApp && subclient == "" {
		subclient = DefaultCloudCodeHostSubclient
	}

	candVer, verOK := parseCloudCodeHostVersion(version)
	if !verOK {
		return CloudCodeHostBuildProfile{}, false
	}

	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()

	cur := cloudCodeHostProfiles[hostKey]
	entry, known := installedHostVersions[hostKey]
	exactInstalled := false
	if known && entry.installed {
		if _, instValid := parseCloudCodeHostVersion(entry.version); instValid {
			if version != entry.version {
				return cur, false
			}
			exactInstalled = true
		} else if !wireObserved {
			return cur, false
		}
	}
	if !wireObserved && wireObservedHosts[hostKey] && !exactInstalled {
		if old, ok := parseCloudCodeHostVersion(cur.Version); ok && compareCloudCodeHostVersion(candVer, old) <= 0 {
			return cur, false
		}
		if cur.Version == version && (cleanCL == "" || compareCloudCodeBuildCL(cur.BuildCL, cleanCL) >= 0) {
			return cur, false
		}
		// 若已有实时观测记录（如便携端走代理观测到的真实 1.5.9+CL），历史缓存更高但无 CL 时不能顶替掉实时观测；仅当本地明确升级（cleanCL == "" 且版本更高）时按单调规则推进。
		if known && !entry.installed {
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
	cloudCodeHostProfiles[hostKey] = next
	if wireObserved {
		wireObservedHosts[hostKey] = true
	} else if cur.Version != next.Version {
		delete(wireObservedHosts, hostKey)
	}
	return next, next != cur
}

// ResetCloudCodeHostProfilesForTest 清理进程内分宿主缓存（仅测试隔离使用）。
func ResetCloudCodeHostProfilesForTest() {
	cloudCodeHostVersionMu.Lock()
	clear(cloudCodeHostProfiles)
	clear(installedHostVersions)
	clear(wireObservedHosts)
	cloudCodeHostVersionMu.Unlock()
	SetDefaultCloudCodeUserAgentProvider(nil)
}

// HostBuildProfileSnapshot 返回当前已记录的所有宿主构建快照副本。
func HostBuildProfileSnapshot() map[string]CloudCodeHostBuildProfile {
	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()
	return maps.Clone(cloudCodeHostProfiles)
}

// ObserveCloudCodeUserAgent 从代理经过的官方宿主 User-Agent（antigravity/hub/... 与 antigravity/cli/...）中动态提取并推进版本与构建 CL。
func ObserveCloudCodeUserAgent(ua string) (version, buildCL string, changed bool) {
	subclient, obsVer, obsCL, ok := parseOfficialHostUserAgent(ua)
	if !ok {
		return "", "", false
	}
	if subclient == "cli" {
		profile, hostChanged := advanceHostBuildProfile(model.HostTypeCLI, subclient, obsVer, obsCL, true)
		return profile.Version, profile.BuildCL, hostChanged
	}
	profile, hostChanged := advanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, obsVer, obsCL, true)
	if !hostChanged {
		curVer, curCL := CloudCodeHostBuild()
		return curVer, curCL, false
	}
	return profile.Version, profile.BuildCL, true
}

// ObserveCloudCodeUserAgentForHost 按宿主维度提取官方 UA（支持 antigravity/hub/... 与 antigravity/cli/...）。
func ObserveCloudCodeUserAgentForHost(hostType, ua string) (hostKey string, profile CloudCodeHostBuildProfile, changed bool) {
	subclient, obsVer, obsCL, ok := parseOfficialHostUserAgent(ua)
	if !ok {
		return "", CloudCodeHostBuildProfile{}, false
	}
	hostKey = model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		if subclient == "cli" {
			hostKey = model.HostTypeCLI
		} else {
			hostKey = model.HostTypeApp
		}
	}
	profile, changed = advanceHostBuildProfile(hostKey, subclient, obsVer, obsCL, true)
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

// DefaultCloudCodeHostUserAgent 返回按当前进程宿主版本与动态观测到的构建 CL 构造的标准 UA；
// 若既无已安装客户端也无本地历史构建记录，则返回空串以阻止伪造 UA。
func DefaultCloudCodeHostUserAgent() string {
	ua, err := ResolveCloudCodeUserAgentStrict()
	if err != nil {
		return ""
	}
	return ua
}

// ResolveCloudCodeUserAgent 解析动态提供的 CloudCode User-Agent；不可用时返回空串。
func ResolveCloudCodeUserAgent(provider ...func() string) string {
	ua, err := ResolveCloudCodeUserAgentStrict(provider...)
	if err != nil {
		return ""
	}
	return ua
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
func CloudCodeUserAgentForHost(hostType, detectedVersion string) string {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		return ""
	}
	p := effectiveHostProfile(hostKey, strings.TrimSpace(detectedVersion))
	if p.Version == "" {
		return ""
	}
	if hostKey == model.HostTypeApp {
		p.Subclient = DefaultCloudCodeHostSubclient
	} else if hostKey == model.HostTypeCLI && p.Subclient == "" {
		p.Subclient = "cli"
	}
	return CloudCodeUserAgentWithBuild(p.Version, p.Subclient, p.BuildCL)
}

func effectiveHostProfile(hostKey, detectedVersion string) CloudCodeHostBuildProfile {
	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()
	cached := cloudCodeHostProfiles[hostKey]
	if entry, known := installedHostVersions[hostKey]; known {
		if !entry.installed {
			if detectedVersion == "" && cached.Version != "" && (wireObservedHosts[hostKey] || !anyInstalledHostLocked()) {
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
			if detectedVersion == "" && wireObservedHosts[hostKey] && cached.Version != "" {
				return cached
			}
			return CloudCodeHostBuildProfile{}
		}
		if cached.Version != targetVer {
			return CloudCodeHostBuildProfile{Version: targetVer}
		}
		return cached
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

func parseOfficialHostUserAgent(ua string) (subclient, version, buildCL string, ok bool) {
	trimmed := strings.TrimSpace(ua)
	lower := strings.ToLower(trimmed)
	var rest string
	switch {
	case strings.HasPrefix(lower, "antigravity/hub/"):
		subclient = "hub"
		rest = trimmed[len("antigravity/hub/"):]
	case strings.HasPrefix(lower, "antigravity/cli/"):
		subclient = "cli"
		rest = trimmed[len("antigravity/cli/"):]
	default:
		return "", "", "", false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", "", "", false
	}
	verToken := strings.TrimRight(fields[0], "(")
	if _, valid := parseCloudCodeHostVersion(verToken); !valid {
		return "", "", "", false
	}
	if openIdx := strings.Index(rest, "("); openIdx != -1 {
		if closeIdx := strings.Index(rest[openIdx+1:], ")"); closeIdx != -1 {
			meta := rest[openIdx+1 : openIdx+1+closeIdx]
			for _, part := range strings.Split(meta, ";") {
				kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
				if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "cl") {
					buildCL = parseCloudCodeBuildCL(kv[1])
				}
			}
		}
	}
	return subclient, verToken, buildCL, true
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
