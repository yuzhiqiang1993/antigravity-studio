package network

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
)

type fetchAvailableModelsEntitlement struct {
	UserTier string `json:"userTier"`
}

type fetchAvailableModelsRequest struct {
	Project     string                           `json:"project"`
	RequestID   string                           `json:"requestId,omitempty"`
	Entitlement *fetchAvailableModelsEntitlement `json:"entitlement,omitempty"`
}

// BuildFetchAvailableModelsRequestBody 构造与官方宿主一致的 fetchAvailableModels 请求体。
// 当 userTier 非空时附带 entitlement.userTier；缺失时省略以保持极简/匿名接口兼容性。
func BuildFetchAvailableModelsRequestBody(projectID, userTier string) string {
	payload := fetchAvailableModelsRequest{
		Project:   strings.TrimSpace(projectID),
		RequestID: newRequestUUIDv4(),
	}
	if tier := strings.TrimSpace(userTier); tier != "" {
		payload.Entitlement = &fetchAvailableModelsEntitlement{UserTier: tier}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf(`{"project":%q}`, strings.TrimSpace(projectID))
	}
	return string(data)
}

func newRequestUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
