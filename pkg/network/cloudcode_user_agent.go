package network

import (
	"runtime"
	"strings"
)

// DefaultCloudCodeHostVersion 是发往官方 CloudCode 接口时声明的宿主版本。
//
// 冒充官方宿主的请求（对话转发、配额刷新、模型目录、账号唤醒、Claude 筛查）
// 共用这一个版本号；升级 Antigravity 宿主后需同步修改并随发版发布。
//
// 历史实现会在运行时探测本机宿主版本，但 Windows 上长期不可靠：ASAR 头部
// 解析与 WMI 进程扫描都会失败，实际结果总是回落到固定值；而读到的版本又与
// 固定值一致，探测只额外产生 powershell.exe 子进程开销。现改为单一常量。
const DefaultCloudCodeHostVersion = "2.26.0"

// DefaultCloudCodeHostSubclient 是 App 宿主的 subclient 标识；CLI 宿主不使用。
const DefaultCloudCodeHostSubclient = "hub"

// CloudCodeUserAgent formats a native CloudCode UA using the local host version.
// subclient is "hub" for the App and may be empty for the IDE. An unknown version
// is omitted; neither a release version nor a build CL is invented.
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

// DefaultCloudCodeHostUserAgent 返回按默认宿主版本构造的标准 UA。
// 这是全仓库唯一的官方宿主 UA 来源，调用方不要再自行拼版本号。
func DefaultCloudCodeHostUserAgent() string {
	return CloudCodeUserAgent(DefaultCloudCodeHostVersion, DefaultCloudCodeHostSubclient)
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
