package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// HTTPStatusError 保留上游响应状态和原始错误链，供鉴权重试、筛查和网络诊断判定。
type HTTPStatusError struct {
	StatusCode int
	Cause      error
}

func (e *HTTPStatusError) Error() string             { return e.Cause.Error() }
func (e *HTTPStatusError) Unwrap() error             { return e.Cause }
func (e *HTTPStatusError) HTTPStatus() int           { return e.StatusCode }
func (e *UpstreamNodeError) HTTPStatus() int         { return e.StatusCode }
func (e *CloudCodeProjectHTTPError) HTTPStatus() int { return e.StatusCode }

func HasHTTPStatus(err error, status int) bool {
	var response interface{ HTTPStatus() int }
	return errors.As(err, &response) && response.HTTPStatus() == status
}

// ErrCloudCodeInsufficientScope 表示令牌缺少当前接口的授权范围，不表示凭据撤销或节点故障。
var ErrCloudCodeInsufficientScope = errors.New("Access Token 授权范围不足 (ACCESS_TOKEN_SCOPE_INSUFFICIENT)")

// IsCloudCodeInsufficientScope 仅识别 Cloud Code 的结构化 scope reason 或标准错误消息。
func IsCloudCodeInsufficientScope(body string) bool {
	standardMessage := func(message string) bool {
		switch strings.ToLower(strings.TrimSuffix(strings.TrimSpace(message), ".")) {
		case "request had insufficient authentication scopes", "insufficient authentication scopes":
			return true
		}
		return false
	}
	body = strings.TrimSpace(body)
	if standardMessage(body) {
		return true
	}
	// 部分 Cloud Code 端点以单元素数组封装同一错误。
	if strings.HasPrefix(body, "[") {
		var items []json.RawMessage
		if json.Unmarshal([]byte(body), &items) != nil || len(items) != 1 {
			return false
		}
		body = string(items[0])
	}
	var envelope struct {
		Error struct {
			Message string
			Details []struct {
				Type   string `json:"@type"`
				Reason string
			}
		}
	}
	if json.Unmarshal([]byte(body), &envelope) != nil || model.IsAccountSuspendedMessage(body) {
		return false
	}
	scopeReason := false
	for _, detail := range envelope.Error.Details {
		if detail.Reason == "" || (detail.Type != "" && detail.Type != "type.googleapis.com/google.rpc.ErrorInfo") {
			continue
		}
		if detail.Reason != "ACCESS_TOKEN_SCOPE_INSUFFICIENT" {
			return false // 不用消息覆盖明确的其他 reason（如凭据撤销）。
		}
		scopeReason = true
	}
	return scopeReason || standardMessage(envelope.Error.Message)
}

// UpstreamNodeError 标识可明确归因于代理节点、网络出口或残缺目录响应的结构化错误。
type UpstreamNodeError struct {
	Kind          model.UpstreamHealthKind
	StatusCode    int
	Detail        string
	ExpectedCount int
	ObservedCount int
	Cause         error
}

func (e *UpstreamNodeError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Detail) != "" {
		return e.Detail
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return string(e.Kind)
}

func (e *UpstreamNodeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// AsUpstreamNodeError 提取错误链中的结构化上游节点错误。
func AsUpstreamNodeError(err error) (*UpstreamNodeError, bool) {
	var target *UpstreamNodeError
	if errors.As(err, &target) && target != nil {
		return target, true
	}
	return nil, false
}

func sharedLocationMarkers() []string {
	return []string{
		"user location is not supported",
		"location is not supported for the api use",
		"unsupported_location",
		"user_location_not_supported",
		"location_not_supported",
	}
}

func containsFoldedMarker(raw string, markers []string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// HasLocationUnsupportedPhrase 用共用地区限制文案匹配文本。extra 只追加调用方自己的别名。
func HasLocationUnsupportedPhrase(raw string, extra ...string) bool {
	return containsFoldedMarker(raw, append(sharedLocationMarkers(), extra...))
}

// IsLocationUnsupportedText 判断响应体或错误信息是否指向地区不受支持。
// 另外识别 country_not_supported 与 region_not_supported。
func IsLocationUnsupportedText(raw string) bool {
	return HasLocationUnsupportedPhrase(raw, "country_not_supported", "region_not_supported")
}

// IsLikelyJSONObject 校验响应体是否为合法 JSON 对象，用于拦截门户页/机场阻断页。
func IsLikelyJSONObject(body string) bool {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var obj map[string]any
	return json.Unmarshal([]byte(trimmed), &obj) == nil && obj != nil
}

// ClassifyUpstreamError 把错误归类为上游节点/目录异常类别；
// 明确排除客户端取消、账号凭据/封禁、429 限流等非节点故障，避免误报。
func ClassifyUpstreamError(err error) (model.UpstreamHealthKind, bool) {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, ErrCloudCodeUserAgentUnavailable) || errors.Is(err, ErrCloudCodeInsufficientScope) {
		return "", false
	}
	if nodeErr, ok := AsUpstreamNodeError(err); ok && nodeErr.Kind != "" && nodeErr.Kind != model.UpstreamHealthHealthy {
		return nodeErr.Kind, true
	}
	if model.IsPermanentTokenRefreshError(err) {
		return "", false
	}

	raw := strings.TrimSpace(err.Error())
	lower := strings.ToLower(raw)
	if lower == "" {
		return "", false
	}
	// 排除账号级鉴权/封禁/限流及客户端取消
	for _, nonNode := range []string{
		"http 401", "unauthorized", "invalid_grant", "invalid grant", "revoked",
		"http 429", "too many requests", "quota_exhausted", "rate_limit",
		"account_disabled", "account_banned", "tos_violation", "suspended",
		"未登录", "尚未录入", "不存在", "暂无可用认证凭据", "暂无可用凭据",
		"账号或宿主已变更", "账号已变更", "context canceled",
	} {
		if strings.Contains(lower, nonNode) {
			return "", false
		}
	}

	if IsLocationUnsupportedText(lower) {
		return model.UpstreamHealthLocationUnsupported, true
	}
	for _, intercepted := range []string{
		"非 json", "不是有效 json", "proxy authentication required", "http 407",
		"certificate", "x509", "中间人", "代理网关拦截",
	} {
		if strings.Contains(lower, intercepted) {
			return model.UpstreamHealthProxyIntercepted, true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return model.UpstreamHealthNetworkUnreachable, true
	}
	for _, netMarker := range []string{
		"timeout", "deadline exceeded", "proxyconnect", "socks",
		"no such host", "lookup ", "connection refused", "connection reset",
		"broken pipe", "unexpected eof", "eof", "tls", "handshake",
		"network is unreachable", "host is unreachable", "no route to host",
		"未检测到可用的系统代理", "手动代理", "bad gateway", "http 502", "http 503", "http 504",
	} {
		if strings.Contains(lower, netMarker) {
			return model.UpstreamHealthNetworkUnreachable, true
		}
	}
	return "", false
}

// IsAccountAuthOrPermissionError 区分凭据/账号配置问题，供拉起预检弹窗避免误导成网络问题。
func IsAccountAuthOrPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if model.IsPermanentTokenRefreshError(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	for _, marker := range []string{
		"http 401", "unauthorized", "invalid_grant", "invalid grant", "revoked",
		"access token", "凭据", "未登录", "尚未录入", "账号不存在", "suspended", "tos_violation",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// DescribeUpstreamHTTPFailure 把非 2xx 官方接口响应归类为结构化节点错误（若属于节点/地区/拦截问题）。
func DescribeUpstreamHTTPFailure(endpoint string, status int, body string) error {
	if status == http.StatusProxyAuthRequired {
		return &UpstreamNodeError{
			Kind:       model.UpstreamHealthProxyIntercepted,
			StatusCode: status,
			Detail:     fmt.Sprintf("%s 返回 HTTP 407：代理需要身份认证", endpoint),
		}
	}
	if status == http.StatusBadRequest || status == http.StatusForbidden {
		if status == http.StatusForbidden && IsCloudCodeInsufficientScope(body) {
			return nil
		}
		if strings.TrimSpace(body) != "" && !IsLikelyJSONObject(body) {
			return &UpstreamNodeError{
				Kind:       model.UpstreamHealthProxyIntercepted,
				StatusCode: status,
				Detail:     fmt.Sprintf("%s 返回非 JSON 响应（HTTP %d），链路可能被代理节点或网关拦截", endpoint, status),
			}
		}
		if IsLocationUnsupportedText(body) {
			return &UpstreamNodeError{
				Kind:       model.UpstreamHealthLocationUnsupported,
				StatusCode: status,
				Detail:     fmt.Sprintf("当前代理节点所在地区不支持 Antigravity 服务（HTTP %d）", status),
			}
		}
	}
	if status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout {
		return &UpstreamNodeError{
			Kind:       model.UpstreamHealthNetworkUnreachable,
			StatusCode: status,
			Detail:     fmt.Sprintf("%s 返回 HTTP %d，当前代理节点或上游暂不可用", endpoint, status),
		}
	}
	return nil
}

// EffectiveOutboundEndpointLabel 纯本地解析当前生效的出站代理出口摘要，不发网络请求。
func EffectiveOutboundEndpointLabel(cfg model.OutboundProxyConfig, gatewayPort int) string {
	inspection := InspectOutboundProxy(cfg, environmentMapForProxy(), gatewayPort)
	if len(inspection.EffectiveProxies) > 0 {
		ep := inspection.EffectiveProxies[0]
		return fmt.Sprintf("%s://%s:%d", ep.Protocol, ep.Host, ep.Port)
	}
	if cfg.Mode == model.OutboundProxyModeDirect {
		return "direct"
	}
	if reason := strictRouteBlockedReason(cfg); reason != "" {
		return "blocked"
	}
	return "direct"
}
