package sse

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

// responseFields 只引用当前帧；嵌套的 response / message 在观测身份和用量之间复用。
type responseFields struct {
	root, response, message jsonwire.Object
}

func responseOf(root jsonwire.Object) responseFields {
	return responseFields{root: root, response: root.Object("response"), message: root.Object("message")}
}

func (f responseFields) responseID() string {
	root := f.root
	if id := codec.SafeResponseID(root.Text("responseId")); id != "" {
		return id
	}
	for _, nested := range []jsonwire.Object{f.response, f.message} {
		if id := codec.SafeResponseID(nested.SelectedString("responseId", "id")); id != "" {
			return id
		}
	}
	object := root.Text("object")
	if root.Present("choices") || root.Present("output") || object == "response" || object == "chat.completion" || object == "chat.completion.chunk" || root.Text("type") == "message" {
		return codec.SafeResponseID(root.Text("id"))
	}
	return ""
}

func (f responseFields) modelID() string {
	for _, nested := range []jsonwire.Object{f.response, f.message} {
		if nested != nil {
			if id := responseOf(nested).modelID(); id != "" {
				return id
			}
		}
	}
	for _, key := range []string{"model", "modelVersion"} {
		if id := f.root.Text(key); strings.TrimSpace(id) != "" {
			return id
		}
	}
	return ""
}

func (f responseFields) failed() bool {
	root := f.root
	if root.Object("promptFeedback").Text("blockReason") != "" {
		return true
	}
	if codec.ResponsesIncompleteFinishReason(root) != "" {
		return false
	}
	kind, status := root.Text("type"), root.Text("status")
	if root.Present("error") || root.Present("incomplete_details") || kind == "error" || kind == "response.failed" || kind == "response.incomplete" || status == "failed" || status == "incomplete" {
		return true
	}
	for _, nested := range []jsonwire.Object{f.response, f.message} {
		if nested != nil && responseOf(nested).failed() {
			return true
		}
	}
	return false
}

// 原生响应可包含多层数组。上层已验证 JSON，按顺序处理，避免展开整个响应树。
func visitResponseValues(raw []byte, visit func([]byte)) {
	if len(raw) > 0 && raw[0] == '[' {
		jsonwire.ScanArray(raw, 0, func(_, _ int, value []byte) { visitResponseValues(value, visit) })
		return
	}
	visit(raw)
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
	if !json.Valid(payload) || jsonwire.CheckFloatRange(payload) != nil {
		return false
	}
	var id string
	failed := false
	visitResponseValues(bytes.TrimSpace(payload), func(raw []byte) {
		frame := responseOf(jsonwire.ViewObject(raw))
		if id == "" {
			id = frame.modelID()
		}
		failed = failed || frame.failed()
	})
	NotifyResponseModel(id, callbacks)
	return failed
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
