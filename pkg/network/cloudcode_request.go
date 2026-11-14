package network

import (
	"encoding/json"
	"fmt"
	"strings"
)

// BuildFetchAvailableModelsRequestBody 构造与官方宿主完全一致的 fetchAvailableModels 请求体。
// 官方 Antigravity App / IDE 在 CCPA 端点仅发送 {"project": ...}；附加未公开的 entitlement/requestId 会触发 HTTP 400 INVALID_ARGUMENT。
func BuildFetchAvailableModelsRequestBody(projectID string) string {
	payload := struct {
		Project string `json:"project"`
	}{
		Project: strings.TrimSpace(projectID),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf(`{"project":%q}`, strings.TrimSpace(projectID))
	}
	return string(data)
}

// SummarizeCloudCodeErrorBody 将上游错误响应压缩为单行截断摘要，便于日志排障而不刷屏。
func SummarizeCloudCodeErrorBody(body string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(body), " ")
	if maxRunes <= 0 {
		return collapsed
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	return string(runes[:maxRunes]) + "..."
}
