package wire

import "encoding/json"

// 旧版本会忽略新的写入条件，不能只按产品版本判断是否支持。
const Version = 3

const MaxBodyBytes = 2 << 20

type PingResponse struct {
	Protocol  int    `json:"control_protocol"`
	Product   string `json:"product"`
	Version   string `json:"version"`
	ProxyPort int    `json:"proxy_port"`
	Running   bool   `json:"is_proxy_running"`
}

// Envelope 是控制面 HTTP API 与 studioctl --json 共用的统一返回契约。
type Envelope struct {
	OK          bool            `json:"ok"`
	Data        json.RawMessage `json:"data,omitempty"`
	Warnings    []string        `json:"warnings,omitempty"`
	NextActions []string        `json:"next_actions,omitempty"`
	Error       string          `json:"error,omitempty"`
	ErrorCode   string          `json:"error_code,omitempty"`
}
