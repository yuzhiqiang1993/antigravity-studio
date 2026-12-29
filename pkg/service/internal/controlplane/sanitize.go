package controlplane

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
)

var (
	cdpMethodPrefixRe = regexp.MustCompile(`\b((?:Page|Runtime|Target|Browser|DOM|Network|Emulation)\.[A-Za-z][A-Za-z0-9]*)\b`)

	// 名称和 ID 可由用户填写，误粘的 URL、令牌、报文和长文本不进入控制面。
	unsafeModelLabelRe = regexp.MustCompile(`(?i)://|[?&={}"\x00-\x1f]|:[^\s/]+@|\b(bearer\s|sk-|AIza|ya29\.|1//|api[_-]?key\b|access_token\b|refresh_token\b)`)
)

// MaskControlEmail 对合法账号邮箱做首字母掩码（a***@domain），非法邮箱返回空串。
func MaskControlEmail(email string) string {
	local, domain, ok := strings.Cut(strings.TrimSpace(email), "@")
	if !ok || !model.IsValidAccountEmail(email) {
		return ""
	}
	return local[:1] + "***@" + domain
}

// SanitizeControlEndpoint 剥离端点 URL 中的用户信息、路径、查询参数与锚点，仅保留 http/https 的 scheme://host。
func SanitizeControlEndpoint(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "[已隐藏]"
	}
	return u.Scheme + "://" + u.Host
}

// SanitizeHUDHostError 将底层 CDP/系统错误收敛为白名单化的可读摘要，绝不透出本机路径或 WebSocket 令牌地址。
func SanitizeHUDHostError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	method := ""
	if match := cdpMethodPrefixRe.FindStringSubmatch(trimmed); len(match) == 2 {
		method = match[1]
	}
	lower := strings.ToLower(trimmed)
	reason := ""
	switch {
	case strings.Contains(lower, "deadline exceeded"), strings.Contains(lower, "i/o timeout"), strings.Contains(lower, "timed out"), strings.Contains(lower, "timeout"):
		reason = "context deadline exceeded"
	case strings.Contains(lower, "context canceled"), strings.Contains(lower, "context cancelled"):
		reason = "context canceled"
	case strings.Contains(lower, "connection refused"):
		reason = "connection refused"
	case strings.Contains(lower, "target closed"), strings.Contains(lower, "no such target"), strings.Contains(lower, "session closed"), strings.Contains(lower, "detached"):
		reason = "target closed"
	case strings.Contains(lower, "connection reset"), strings.Contains(lower, "broken pipe"), strings.Contains(lower, "unexpected eof"), strings.Contains(lower, "use of closed network connection"):
		reason = "connection closed"
	case strings.Contains(lower, "permission denied"), strings.Contains(lower, "access is denied"):
		reason = "permission denied"
	case strings.Contains(lower, "no such file or directory"), strings.Contains(lower, "cannot find the file"):
		reason = "file not found"
	case strings.Contains(lower, "websocket"), strings.Contains(lower, "bad handshake"):
		reason = "cdp websocket error"
	}
	switch {
	case method != "" && reason != "":
		return method + ": " + reason
	case method != "":
		return method + ": 宿主调试或注入异常"
	case reason != "":
		return "宿主调试或注入异常 (" + reason + ")"
	default:
		return "宿主调试或注入异常"
	}
}

// SanitizeHostCDPStatuses 清空宿主 CDP 状态中的本机 argv 路径并白名单化底层错误信息。
func SanitizeHostCDPStatuses(hosts []model.HostCDPStatus) []model.HostCDPStatus {
	out := make([]model.HostCDPStatus, 0, len(hosts))
	for _, st := range hosts {
		st.ArgvPath = ""
		st.LastError = SanitizeHUDHostError(st.LastError)
		out = append(out, st)
	}
	return out
}

// SanitizeUpstreamHealth 清洗上游健康快照中的内部消息、来源、账号 ID，并掩码目录账号邮箱。
func SanitizeUpstreamHealth(h model.UpstreamHealthStatus) model.UpstreamHealthStatus {
	h.Message = ""
	h.Source = ""
	h.CatalogAccountID = ""
	h.CatalogAccountEmail = MaskControlEmail(h.CatalogAccountEmail)
	return h
}

// SanitizeControlModelLabel 过滤用户可填写的模型/供应商名称或 ID，拦截超长文本、URL、疑似令牌及已配置供应商 APIKey。
func SanitizeControlModelLabel(raw string, providers ...model.Provider) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if utf8.RuneCountInString(value) > 128 || unsafeModelLabelRe.MatchString(value) || redact.ContainsCredential(value) {
		return ""
	}
	for i := range providers {
		if key := strings.TrimSpace(model.StringOrEmpty(providers[i].APIKey)); key != "" && strings.Contains(value, key) {
			return ""
		}
	}
	return value
}
