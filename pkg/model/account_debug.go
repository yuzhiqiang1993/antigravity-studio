package model

// AccountAPIDebugResult 仅包含调试请求记录，不参与账号套餐或配额更新。
type AccountAPIDebugResult struct {
	AccountID string                   `json:"accountId"`
	Endpoint  string                   `json:"endpoint"`
	Attempts  []AccountAPIDebugAttempt `json:"attempts"`
	Error     string                   `json:"error"`
}

type AccountAPIDebugAttempt struct {
	Endpoint       string `json:"endpoint"`
	URL            string `json:"url"`
	Method         string `json:"method"`
	RequestHeaders string `json:"requestHeaders"`
	RequestBody    string `json:"requestBody"`
	StatusCode     int    `json:"statusCode"`
	DurationMs     int64  `json:"durationMs"`
	Body           string `json:"body"`
	Truncated      bool   `json:"truncated"`
	Error          string `json:"error"`
}
