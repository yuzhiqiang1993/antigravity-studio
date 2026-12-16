package model

// 网络体检单项状态。
const (
	NetworkCheckOK   = "ok"
	NetworkCheckWarn = "warn"
	NetworkCheckFail = "fail"
	NetworkCheckSkip = "skip"
)

// 当前全局节点快速探测的综合状态与细分枚举。
const (
	CurrentNetworkAvailable      = "available"
	CurrentNetworkRestricted     = "restricted"
	CurrentNetworkRegionMismatch = "region_mismatch"
	CurrentNetworkDegraded       = "degraded"
	CurrentNetworkUnavailable    = "unavailable"

	AntigravityReachable   = "reachable"
	AntigravityRateLimited = "rate_limited"
	AntigravityCertificate = "certificate"
	AntigravityBlocked     = "blocked"
	AntigravityUnreachable = "unreachable"

	RegionStatusListed   = "listed"
	RegionStatusUnlisted = "unlisted"
	RegionStatusUnknown  = "unknown"
)

// NetworkCheck 是体检中的一个分层探测项。
// 用户可见文案由前端按 ID 本地化，这里只承载状态与证据。
type NetworkCheck struct {
	ID string `json:"id"`
	// Status 取 ok / warn / fail / skip。
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	// Detail 是可核对的原始证据（错误摘要），不参与本地化。
	Detail string `json:"detail,omitempty"`
}

// NetworkDiagnosis 是一次网络体检的结果。
//
// 判定在 后端完成，只返回命中的规则 ID：前端据此选择本地化结论与建议，
// 避免把中文文案写死在 Go 里，也避免前后端各维护一份。
type NetworkDiagnosis struct {
	// Status 取 ok / warn / fail。
	Status string `json:"status"`
	// Issue 是命中的规则 ID；为空表示未发现异常。
	Issue string `json:"issue,omitempty"`
	// Checks 是全部探测项，供「查看详情」展开。
	Checks []NetworkCheck `json:"checks"`
	// AIAdvice 是可选的模型润色建议，为空表示未启用或调用失败。
	AIAdvice  string `json:"ai_advice,omitempty"`
	CheckedAt int64  `json:"checked_at"`
}

// CurrentNetworkStatus 是当前全局出站链路与 Antigravity 可用性的匿名快速探测结果。
// 全程不携带任何 Google 账号凭据。
type CurrentNetworkStatus struct {
	// Status 综合状态：available / restricted / region_mismatch / degraded / unavailable。
	Status string `json:"status"`
	// AntigravityStatus 官方服务端点可达性：reachable / rate_limited / certificate / blocked / unreachable。
	AntigravityStatus string `json:"antigravity_status"`
	// AntigravityLatencyMs 到官方端点的探测耗时（毫秒）。
	AntigravityLatencyMs int64 `json:"antigravity_latency_ms"`
	// AntigravityError 官方端点探测失败时的简短摘要。
	AntigravityError string `json:"antigravity_error,omitempty"`
	// PublicRegionCode 是 Cloudflare 识别的公网 IP 地区，只保留两位地区码。
	PublicRegionCode string `json:"public_region_code,omitempty"`
	// Egress 保留 Google 条款页的国家版本，可能与公网 IP 地区不同。
	Egress *EgressRegionResult `json:"egress,omitempty"`
	// RegionStatus 对照 Google 条款地区和 Antigravity 支持名单，取 listed / unlisted / unknown。
	RegionStatus string `json:"region_status"`
	// OutboundEndpoint 当前生效的出站路由标签（代理地址、direct 或 blocked）。
	OutboundEndpoint string `json:"outbound_endpoint,omitempty"`
	// ProxyMode 当前配置的出站代理模式。
	ProxyMode OutboundProxyMode `json:"proxy_mode,omitempty"`
	// GatewayOK 本地网关健康检查是否通过。
	GatewayOK bool `json:"gateway_ok"`
	// GatewayDetail 本地网关异常时的简短说明。
	GatewayDetail string `json:"gateway_detail,omitempty"`
	// CheckedAt 本次探测完成时间（Unix 毫秒）。
	CheckedAt int64 `json:"checked_at"`
}
