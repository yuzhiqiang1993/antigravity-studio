package sse

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

const maxUpstreamResponseIDBytes = 256

// SafeResponseID 校验上游响应 ID 的长度与字符安全性。
func SafeResponseID(id string) string {
	if id == "" || len(id) > maxUpstreamResponseIDBytes || !utf8.ValidString(id) ||
		strings.IndexFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return id
}

func rawResponseID(root map[string]any) string {
	if id := SafeResponseID(codec.StringValue(root, "responseId")); id != "" {
		return id
	}
	for _, key := range []string{"response", "message"} {
		if nested, ok := codec.MapValue(root, key); ok {
			if id := SafeResponseID(codec.FirstStringValue([]string{"responseId", "id"}, nested)); id != "" {
				return id
			}
		}
	}
	if root["choices"] != nil || root["output"] != nil || root["object"] == "response" ||
		root["object"] == "chat.completion" || root["object"] == "chat.completion.chunk" || root["type"] == "message" {
		return SafeResponseID(codec.StringValue(root, "id"))
	}
	return ""
}

func rawResponseModelID(value any) string {
	switch root := value.(type) {
	case map[string]any:
		for _, key := range []string{"response", "message"} {
			if nested, ok := root[key].(map[string]any); ok {
				if modelID := rawResponseModelID(nested); modelID != "" {
					return modelID
				}
			}
		}
		for _, key := range []string{"model", "modelVersion"} {
			if modelID, ok := root[key].(string); ok && strings.TrimSpace(modelID) != "" {
				return modelID
			}
		}
	case []any:
		for _, item := range root {
			if modelID := rawResponseModelID(item); modelID != "" {
				return modelID
			}
		}
	}
	return ""
}

func rawResponseFailed(value any) bool {
	switch root := value.(type) {
	case map[string]any:
		if feedback, ok := codec.MapValue(root, "promptFeedback"); ok && codec.StringValue(feedback, "blockReason") != "" {
			return true
		}
		if codec.ResponsesIncompleteFinishReason(root) != "" {
			return false
		}
		if root["error"] != nil || root["incomplete_details"] != nil || root["type"] == "error" ||
			root["type"] == "response.failed" || root["type"] == "response.incomplete" || root["status"] == "failed" || root["status"] == "incomplete" {
			return true
		}
		for _, key := range []string{"response", "message"} {
			if nested, ok := root[key].(map[string]any); ok && rawResponseFailed(nested) {
				return true
			}
		}
	case []any:
		for _, item := range root {
			if rawResponseFailed(item) {
				return true
			}
		}
	}
	return false
}

// NotifyResponseModel 发布解析得到的上游响应模型 ID。
func NotifyResponseModel(modelID string, callbacks []func(string)) {
	if modelID == "" {
		return
	}
	for _, callback := range callbacks {
		if callback != nil {
			callback(modelID)
		}
	}
}

const (
	MaxResponseIdentityBytes   = 64 * 1024
	maxObservedJSONStringBytes = 8 * 1024
)

// ObserveResponseModel 从有界非流式响应中探测真实模型 ID 与错误状态。
// 超大 JSON 响应（如携带 Base64 图片）会在有界缓冲内自动裁剪超长字符串，不因体积超限丢失元数据。
func ObserveResponseModel(body []byte, callbacks ...func(string)) bool {
	payload := body
	if len(payload) > MaxResponseIdentityBytes {
		capture := &responseIdentityCapture{}
		_, _ = capture.Write(payload)
		if capture.overflow {
			return false
		}
		payload = capture.Bytes()
	}
	var value any
	if json.Unmarshal(payload, &value) == nil {
		NotifyResponseModel(rawResponseModelID(value), callbacks)
		return rawResponseFailed(value)
	}
	return false
}

// responseIdentityCapture 在严格 64KB 内存上限内流式捕获非流式响应骨架。
// 对 JSON 响应会自动将超过 8KB 的超长字符串值（如 Base64 图片）裁剪为 ""，
// 保持语法完整以观测尾部的 usageMetadata、modelVersion、responseId 与错误字段。
type responseIdentityCapture struct {
	bytes.Buffer
	overflow    bool
	decided     bool
	jsonMode    bool
	inString    bool
	escaped     bool
	strSkipping bool
	strStartIdx int
	strLen      int
}

func (c *responseIdentityCapture) Write(p []byte) (int, error) {
	n := len(p)
	if c.overflow || n == 0 {
		return n, nil
	}
	i := 0
	if !c.decided {
		for i < n {
			b := p[i]
			if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
				if c.Buffer.Len() >= MaxResponseIdentityBytes {
					c.overflow = true
					return n, nil
				}
				_ = c.Buffer.WriteByte(b)
				i++
				continue
			}
			// 跳过 UTF-8 BOM 前导字节
			if c.Buffer.Len() == 0 && (b == 0xEF || b == 0xBB || b == 0xBF) {
				i++
				continue
			}
			c.decided = true
			c.jsonMode = b == '{' || b == '['
			break
		}
		if !c.decided {
			return n, nil
		}
	}
	if !c.jsonMode {
		remaining := MaxResponseIdentityBytes - c.Buffer.Len()
		if n-i > remaining {
			c.overflow = true
			p = p[i : i+remaining]
		} else {
			p = p[i:]
		}
		_, _ = c.Buffer.Write(p)
		return n, nil
	}
	c.writeJSON(p[i:])
	return n, nil
}

func (c *responseIdentityCapture) writeJSON(p []byte) {
	for i := 0; i < len(p); i++ {
		if c.inString && c.strSkipping && !c.escaped {
			j := i
			for j < len(p) && p[j] != '"' && p[j] != '\\' {
				j++
			}
			if j > i {
				i = j - 1
				continue
			}
		}
		b := p[i]
		if !c.inString {
			if c.Buffer.Len() >= MaxResponseIdentityBytes {
				c.overflow = true
				return
			}
			_ = c.Buffer.WriteByte(b)
			if b == '"' {
				c.inString = true
				c.escaped = false
				c.strSkipping = false
				c.strStartIdx = c.Buffer.Len() - 1
				c.strLen = 0
			}
			continue
		}
		if c.escaped {
			c.escaped = false
			c.writeJSONStringByte(b)
			continue
		}
		if b == '"' {
			if c.Buffer.Len() >= MaxResponseIdentityBytes {
				c.overflow = true
				return
			}
			_ = c.Buffer.WriteByte('"')
			c.inString = false
			c.strSkipping = false
			continue
		}
		if b == '\\' {
			c.escaped = true
		}
		c.writeJSONStringByte(b)
	}
}

func (c *responseIdentityCapture) writeJSONStringByte(b byte) {
	if c.strSkipping {
		return
	}
	c.strLen++
	if c.strLen > maxObservedJSONStringBytes || c.Buffer.Len()+1 >= MaxResponseIdentityBytes {
		c.Buffer.Truncate(c.strStartIdx + 1)
		c.strSkipping = true
		return
	}
	_ = c.Buffer.WriteByte(b)
}

// CopyResponseWithUsageObservation 流式拷贝非流式响应并在有界缓冲内观测用量与模型 ID。
func CopyResponseWithUsageObservation(w io.Writer, body io.Reader, onModel func(string)) (*SSEMetrics, error) {
	capture := &responseIdentityCapture{}
	_, err := io.Copy(w, io.TeeReader(body, capture))
	if !capture.overflow {
		metrics := ObserveNonStreamUsage(capture.Bytes(), nil, onModel)
		metrics.UsageComplete = metrics.UsageComplete && err == nil
		return metrics, err
	}
	return &SSEMetrics{}, err
}
