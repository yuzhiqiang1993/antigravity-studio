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

const MaxResponseIdentityBytes = 64 * 1024

// ObserveResponseModel 从有界非流式响应中探测真实模型 ID 与错误状态。
func ObserveResponseModel(body []byte, callbacks ...func(string)) bool {
	if len(body) > MaxResponseIdentityBytes {
		return false
	}
	var value any
	if json.Unmarshal(body, &value) == nil {
		NotifyResponseModel(rawResponseModelID(value), callbacks)
		return rawResponseFailed(value)
	}
	return false
}

type responseIdentityCapture struct {
	bytes.Buffer
	overflow bool
}

func (c *responseIdentityCapture) Write(p []byte) (int, error) {
	n := len(p)
	remaining := MaxResponseIdentityBytes - c.Len()
	if n > remaining {
		c.overflow = true
		p = p[:remaining]
	}
	_, _ = c.Buffer.Write(p)
	return n, nil
}

// CopyResponseWithUsageObservation 流式拷贝非流式响应并在缓冲上限内观测用量与模型 ID。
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
