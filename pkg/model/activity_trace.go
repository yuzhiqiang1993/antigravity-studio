package model

// ActivityTrace 附在活动日志元数据里。所有起点均相对同一条请求，时间单位为毫秒。
type ActivityTrace struct {
	SelectionAtMs int64             `json:"selection_at_ms,omitempty"`
	SelectionMs   *int64            `json:"selection_ms,omitempty"`
	Attempts      []ActivityAttempt `json:"attempts,omitempty"`
	Omitted       int               `json:"omitted,omitempty"`
}

// ActivityAttempt 是一次实际发送或失败的项目预检。只引用本地账号 ID，绝不保存请求、响应或错误原文。
type ActivityAttempt struct {
	StartMs   int64               `json:"start_ms"`
	WaitMs    int64               `json:"wait_ms"` // 至收到响应头或发送失败，不含响应体与重试等待。
	Status    int                 `json:"status,omitempty"`
	AccountID string              `json:"account_id,omitempty"`
	Decision  SelectionReasonCode `json:"decision,omitempty"`
	Failure   string              `json:"failure,omitempty"`
	Retry     string              `json:"retry,omitempty"`
	Project   bool                `json:"project,omitempty"`
}
