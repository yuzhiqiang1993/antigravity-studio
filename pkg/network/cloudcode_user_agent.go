package network

import (
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// DefaultCloudCodeHostVersion 是官方 CloudCode 请求声明版本的内置下限。
// 冷启动或远端版本检查失败时使用该值；后台取得更高的 App 正式版本后只升不降。
const DefaultCloudCodeHostVersion = "2.28.0"

// DefaultCloudCodeHostSubclient 是 App 宿主的 subclient 标识；CLI 宿主不使用。
const DefaultCloudCodeHostSubclient = "hub"

var (
	cloudCodeHostVersion   atomic.Value
	cloudCodeHostVersionMu sync.Mutex
)

func init() {
	cloudCodeHostVersion.Store(DefaultCloudCodeHostVersion)
}

// CloudCodeHostVersion 返回当前进程用于官方请求的宿主版本。
func CloudCodeHostVersion() string {
	version, _ := cloudCodeHostVersion.Load().(string)
	if version == "" {
		return DefaultCloudCodeHostVersion
	}
	return version
}

// SetCloudCodeHostVersion 更新当前进程使用的宿主版本。
// 仅接受完整的三段数字正式版本；生产代码应优先使用 AdvanceCloudCodeHostVersion。
func SetCloudCodeHostVersion(version string) bool {
	version = strings.TrimSpace(version)
	if _, ok := parseCloudCodeHostVersion(version); !ok {
		return false
	}
	cloudCodeHostVersionMu.Lock()
	cloudCodeHostVersion.Store(version)
	cloudCodeHostVersionMu.Unlock()
	return true
}

// AdvanceCloudCodeHostVersion 以原子“比较并更新”语义前移版本，绝不降级。
func AdvanceCloudCodeHostVersion(version string) bool {
	version = strings.TrimSpace(version)
	candidate, ok := parseCloudCodeHostVersion(version)
	if !ok {
		return false
	}
	cloudCodeHostVersionMu.Lock()
	defer cloudCodeHostVersionMu.Unlock()
	current, ok := parseCloudCodeHostVersion(CloudCodeHostVersion())
	if !ok || compareCloudCodeHostVersion(candidate, current) <= 0 {
		return false
	}
	cloudCodeHostVersion.Store(version)
	return true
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
// is omitted. 官方 App 还会附带构建 CL，但远端更新接口只提供版本号；这里宁可省略，
// 也不把旧二进制的 CL 错配给后台取得的新版本。
func CloudCodeUserAgent(version, subclient string) string {
	product := "antigravity"
	if subclient = cloudCodeUserAgentToken(subclient); subclient != "" {
		product += "/" + subclient
	}
	if version = cloudCodeUserAgentToken(version); version != "" {
		product += "/" + version
	}
	return product + " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + ")"
}

// DefaultCloudCodeHostUserAgent 返回按当前进程宿主版本构造的标准 UA。
// 这是全仓库唯一的官方宿主 UA 来源，调用方不要再自行拼版本号。
func DefaultCloudCodeHostUserAgent() string {
	return CloudCodeUserAgent(CloudCodeHostVersion(), DefaultCloudCodeHostSubclient)
}

// FallbackCloudCodeUserAgent 保留旧名以兼容既有调用方，语义与默认 UA 相同。
func FallbackCloudCodeUserAgent() string {
	return DefaultCloudCodeHostUserAgent()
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
