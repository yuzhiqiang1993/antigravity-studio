package model

// 网络体检单项状态。
const (
	NetworkCheckOK   = "ok"
	NetworkCheckWarn = "warn"
	NetworkCheckFail = "fail"
	NetworkCheckSkip = "skip"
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
