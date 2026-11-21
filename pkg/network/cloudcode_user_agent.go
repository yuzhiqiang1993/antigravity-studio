package network

import (
	"encoding/json"
	"maps"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// EnvCloudCodeURL 是覆盖官方 CloudCode 上游基地址的环境变量名。
const EnvCloudCodeURL = "ANTIGRAVITY_CLOUD_CODE_URL"

// DefaultCloudCodeProjectID 是官方 CloudCode 默认项目标识。
const DefaultCloudCodeProjectID = "cloudaicompanion-enterprise"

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

// DefaultCloudCodeHostVersion 是官方 CloudCode 请求声明版本的内置下限。
// 冷启动或远端版本检查失败时使用该值；后台取得更高的 App 正式版本后只升不降。
const DefaultCloudCodeHostVersion = "2.28.0"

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

type cloudCodeHostBuildState struct {
	version string
	buildCL string
}

// CloudCodeHostBuildProfile 描述单个宿主的 CloudCode 客户端标识（subclient/version/cl）。
type CloudCodeHostBuildProfile struct {
	Subclient string
	Version   string
	BuildCL   string
}

var (
	cloudCodeHostState     atomic.Value
	cloudCodeHostVersionMu sync.Mutex
	cloudCodeHostProfiles  = make(map[string]CloudCodeHostBuildProfile)
)

func init() {
	cloudCodeHostState.Store(cloudCodeHostBuildState{version: DefaultCloudCodeHostVersion})
}

func currentCloudCodeHostState() cloudCodeHostBuildState {
	state, _ := cloudCodeHostState.Load().(cloudCodeHostBuildState)
	if state.version == "" {
		state.version = DefaultCloudCodeHostVersion
	}
	return state
}

// CloudCodeHostVersion 返回当前进程用于官方请求的宿主版本。
func CloudCodeHostVersion() string {
	return currentCloudCodeHostState().version
}

// CloudCodeHostBuild 返回当前进程用于官方请求的宿主版本与构建 CL。
func CloudCodeHostBuild() (version, buildCL string) {
	state := currentCloudCodeHostState()
	return state.version, state.buildCL
}

// SetCloudCodeHostVersion 更新当前进程使用的宿主版本。
// 仅接受完整的三段数字正式版本；生产代码应优先使用 AdvanceCloudCodeHostVersion。
func SetCloudCodeHostVersion(version string) bool {
	version = strings.TrimSpace(version)
	if _, ok := parseCloudCodeHostVersion(version); !ok {
		return false
	}
	cloudCodeHostVersionMu.Lock()
	cloudCodeHostState.Store(cloudCodeHostBuildState{version: version})
	cloudCodeHostProfiles[model.HostTypeApp] = CloudCodeHostBuildProfile{
		Subclient: DefaultCloudCodeHostSubclient,
		Version:   version,
	}
	cloudCodeHostVersionMu.Unlock()
	return true
}

// AdvanceCloudCodeHostVersion 以原子“比较并更新”语义前移版本，绝不降级。
func AdvanceCloudCodeHostVersion(version string) bool {
	return AdvanceCloudCodeHostBuild(version, "")
}

// AdvanceCloudCodeHostBuild 以原子“比较并更新”语义前移宿主版本与构建 CL。
// 同主次版本保留或升级更高 CL，避免远程版本号先于本地应用更新时误清空可用 CL。
func AdvanceCloudCodeHostBuild(version, buildCL string) bool {
	version = strings.TrimSpace(version)
	candidate, ok := parseCloudCodeHostVersion(version)
	if !ok {
		return false
	}
	cleanCL := parseCloudCodeBuildCL(buildCL)

	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()

	changed := advanceGlobalHostStateLocked(version, candidate, cleanCL)
	state := currentCloudCodeHostState()
	syncAppProfileFromGlobalLocked(state)
	return changed
}

func syncAppProfileFromGlobalLocked(state cloudCodeHostBuildState) {
	cloudCodeHostProfiles[model.HostTypeApp] = CloudCodeHostBuildProfile{
		Subclient: DefaultCloudCodeHostSubclient,
		Version:   state.version,
		BuildCL:   state.buildCL,
	}
}

func advanceGlobalHostStateLocked(version string, candidate [3]uint64, cleanCL string) bool {
	cur := currentCloudCodeHostState()
	curVer, curOK := parseCloudCodeHostVersion(cur.version)
	if !curOK {
		cloudCodeHostState.Store(cloudCodeHostBuildState{version: version, buildCL: cleanCL})
		return true
	}

	switch compareCloudCodeHostVersion(candidate, curVer) {
	case 1:
		nextCL := cleanCL
		if nextCL == "" && sameCloudCodeMajorMinor(candidate, curVer) {
			nextCL = cur.buildCL
		}
		cloudCodeHostState.Store(cloudCodeHostBuildState{version: version, buildCL: nextCL})
		return true
	case 0:
		if cleanCL != "" && (cur.buildCL == "" || compareCloudCodeBuildCL(cleanCL, cur.buildCL) > 0) {
			cloudCodeHostState.Store(cloudCodeHostBuildState{version: cur.version, buildCL: cleanCL})
			return true
		}
		return false
	default:
		if cur.buildCL == "" && cleanCL != "" && sameCloudCodeMajorMinor(candidate, curVer) {
			cloudCodeHostState.Store(cloudCodeHostBuildState{version: cur.version, buildCL: cleanCL})
			return true
		}
		return false
	}
}

// AdvanceHostBuildProfile 更新指定宿主的构建参数（app/cli/extension/ide），绝不让无 CL 的本地探针覆盖已观测到的 wire cl。
func AdvanceHostBuildProfile(hostType, subclient, version, buildCL string) (CloudCodeHostBuildProfile, bool) {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" {
		return CloudCodeHostBuildProfile{}, false
	}
	version = strings.TrimSpace(version)
	cleanCL := parseCloudCodeBuildCL(buildCL)
	subclient = strings.ToLower(strings.TrimSpace(cloudCodeUserAgentToken(subclient)))
	if subclient != "hub" && subclient != "cli" {
		subclient = ""
	}
	if hostKey == model.HostTypeApp && subclient == "" {
		subclient = DefaultCloudCodeHostSubclient
	}

	candVer, verOK := parseCloudCodeHostVersion(version)
	if !verOK && cleanCL == "" {
		return CloudCodeHostBuildProfile{}, false
	}

	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()

	if hostKey == model.HostTypeApp && subclient == DefaultCloudCodeHostSubclient && verOK {
		changed := advanceGlobalHostStateLocked(version, candVer, cleanCL)
		state := currentCloudCodeHostState()
		syncAppProfileFromGlobalLocked(state)
		return cloudCodeHostProfiles[model.HostTypeApp], changed
	}

	cur := cloudCodeHostProfiles[hostKey]
	next := cur
	changed := false

	if cleanCL != "" {
		// 来自真实代理流量的构建信息：仅当更高（同子客户端更高版本/CL，或无 CL 升级到有 CL）时推进
		shouldUpdate := cur.BuildCL == "" || compareCloudCodeBuildCL(cleanCL, cur.BuildCL) > 0
		if !shouldUpdate && cur.Subclient == subclient && verOK {
			if curVer, ok := parseCloudCodeHostVersion(cur.Version); ok && compareCloudCodeHostVersion(candVer, curVer) > 0 {
				shouldUpdate = true
			}
		}
		if shouldUpdate {
			if subclient != "" {
				next.Subclient = subclient
			}
			if verOK {
				next.Version = version
			}
			next.BuildCL = cleanCL
			changed = next != cur
		}
	} else if verOK {
		// 本地磁盘探测版本号：不得覆盖已观测到的真实 wire (subclient/cl)
		if cur.BuildCL == "" {
			if curVer, ok := parseCloudCodeHostVersion(cur.Version); !ok || compareCloudCodeHostVersion(candVer, curVer) > 0 {
				next.Version = version
				if next.Subclient == "" && subclient != "" {
					next.Subclient = subclient
				}
				changed = next != cur
			}
		}
	}

	if changed {
		cloudCodeHostProfiles[hostKey] = next
	}
	return cloudCodeHostProfiles[hostKey], changed
}

// ResetCloudCodeHostProfilesForTest 清理进程内分宿主缓存（仅测试隔离使用）。
func ResetCloudCodeHostProfilesForTest() {
	cloudCodeHostVersionMu.Lock()
	clear(cloudCodeHostProfiles)
	cloudCodeHostState.Store(cloudCodeHostBuildState{version: DefaultCloudCodeHostVersion})
	cloudCodeHostVersionMu.Unlock()
}

// HostBuildProfileSnapshot 返回当前已记录的所有宿主构建快照副本。
func HostBuildProfileSnapshot() map[string]CloudCodeHostBuildProfile {
	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()
	out := maps.Clone(cloudCodeHostProfiles)
	if out == nil {
		out = make(map[string]CloudCodeHostBuildProfile)
	}
	state := currentCloudCodeHostState()
	if _, ok := out[model.HostTypeApp]; !ok {
		out[model.HostTypeApp] = CloudCodeHostBuildProfile{
			Subclient: DefaultCloudCodeHostSubclient,
			Version:   state.version,
			BuildCL:   state.buildCL,
		}
	}
	return out
}

// ObserveCloudCodeUserAgent 从代理经过的官方宿主 User-Agent（antigravity/hub/... 与 antigravity/cli/...）中动态提取并推进版本与构建 CL。
func ObserveCloudCodeUserAgent(ua string) (version, buildCL string, changed bool) {
	subclient, obsVer, obsCL, ok := parseOfficialHostUserAgent(ua)
	if !ok {
		return "", "", false
	}
	if subclient == "cli" {
		profile, hostChanged := AdvanceHostBuildProfile(model.HostTypeCLI, subclient, obsVer, obsCL)
		globalChanged := false
		if obsCL != "" {
			cloudCodeHostVersionMu.Lock()
			cur := currentCloudCodeHostState()
			if cur.buildCL == "" {
				cloudCodeHostState.Store(cloudCodeHostBuildState{version: cur.version, buildCL: obsCL})
				syncAppProfileFromGlobalLocked(currentCloudCodeHostState())
				globalChanged = true
			}
			cloudCodeHostVersionMu.Unlock()
		}
		return profile.Version, profile.BuildCL, hostChanged || globalChanged
	}
	changed = AdvanceCloudCodeHostBuild(obsVer, obsCL)
	curVer, curCL := CloudCodeHostBuild()
	return curVer, curCL, changed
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
	profile, hostChanged := AdvanceHostBuildProfile(hostKey, subclient, obsVer, obsCL)
	// 若全局默认 hub 构建尚未拿到 cl=，也一并补齐以保障未绑定具体宿主时的兼容调用方
	globalChanged := false
	if subclient == "hub" && hostKey != model.HostTypeApp {
		globalChanged = AdvanceCloudCodeHostBuild(obsVer, obsCL)
	} else if subclient == "cli" && obsCL != "" {
		cloudCodeHostVersionMu.Lock()
		cur := currentCloudCodeHostState()
		if cur.buildCL == "" {
			cloudCodeHostState.Store(cloudCodeHostBuildState{version: cur.version, buildCL: obsCL})
			globalChanged = true
		}
		cloudCodeHostVersionMu.Unlock()
	}
	return hostKey, profile, hostChanged || globalChanged
}

func parseCloudCodeHostVersion(version string) ([3]uint64, bool) {
	var parsed [3]uint64
	parts := strings.Split(version, ".")
	if len(parts) != len(parsed) {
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
		parsed[i] = value
	}
	return parsed, true
}

func compareCloudCodeHostVersion(left, right [3]uint64) int {
	for i := range left {
		if left[i] < right[i] {
			return -1
		}
		if left[i] > right[i] {
			return 1
		}
	}
	return 0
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

// DefaultCloudCodeHostUserAgent 返回按当前进程宿主版本与动态观测到的构建 CL 构造的标准 UA。
// 这是全仓库唯一的官方宿主 UA 来源，调用方不要再自行拼版本号。
func DefaultCloudCodeHostUserAgent() string {
	state := currentCloudCodeHostState()
	return CloudCodeUserAgentWithBuild(state.version, DefaultCloudCodeHostSubclient, state.buildCL)
}

// ResolveCloudCodeUserAgent 解析动态提供的 CloudCode User-Agent；未提供或规范化后为空时回退默认宿主 UA。
func ResolveCloudCodeUserAgent(provider ...func() string) string {
	if len(provider) > 0 && provider[0] != nil {
		if ua := strings.Join(strings.Fields(provider[0]()), " "); ua != "" {
			return ua
		}
	}
	return DefaultCloudCodeHostUserAgent()
}

func sameCloudCodeMajorMinor(left, right [3]uint64) bool {
	return left[0] == right[0] && left[1] == right[1]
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
func CloudCodeUserAgentForHost(hostType, detectedVersion string) string {
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	if hostKey == "" || hostKey == model.HostTypeApp {
		state := currentCloudCodeHostState()
		ver := state.version
		if cleanDet := strings.TrimSpace(detectedVersion); cleanDet != "" {
			if cand, ok := parseCloudCodeHostVersion(cleanDet); ok {
				if cur, curOK := parseCloudCodeHostVersion(ver); !curOK || compareCloudCodeHostVersion(cand, cur) > 0 {
					ver = cleanDet
				}
			}
		}
		return CloudCodeUserAgentWithBuild(ver, DefaultCloudCodeHostSubclient, state.buildCL)
	}

	cloudCodeHostVersionMu.Lock()
	profile := cloudCodeHostProfiles[hostKey]
	cloudCodeHostVersionMu.Unlock()

	if profile.BuildCL != "" || profile.Version != "" {
		subclient := profile.Subclient
		if subclient == "" && hostKey == model.HostTypeCLI {
			subclient = "cli"
		}
		ver := profile.Version
		if ver == "" {
			ver = strings.TrimSpace(detectedVersion)
		}
		return CloudCodeUserAgentWithBuild(ver, subclient, profile.BuildCL)
	}

	subclient := ""
	if hostKey == model.HostTypeCLI {
		subclient = "cli"
	}
	return CloudCodeUserAgentWithBuild(strings.TrimSpace(detectedVersion), subclient, "")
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
