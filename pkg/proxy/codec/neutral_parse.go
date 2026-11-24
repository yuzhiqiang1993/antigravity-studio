package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 入站请求归一化解析。
//
// 支持 Antigravity/Gemini 原生体（含 /v1internal 的 request 信封）与
// OpenAI Chat Completions 体，统一产出 NeutralRequest。

// ParseInboundRequest 解析客户端请求体为中立请求。
//
// streamHint 来自路径判定（streamGenerateContent 等），当请求体未显式声明 stream 时作为兜底。
func ParseInboundRequest(body []byte, streamHint bool) (*NeutralRequest, error) {
	return ParseInboundRequestWithDiagnostics(body, streamHint, nil)
}

// ParseInboundRequestWithDiagnostics 解析请求并记录有损转换诊断。
func ParseInboundRequestWithDiagnostics(body []byte, streamHint bool, diag *model.DiagnosticCollector, downstream ...DownstreamProtocol) (*NeutralRequest, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("请求体不是合法 JSON 对象: %w", err)
	}
	if root == nil {
		return nil, fmt.Errorf("请求体为空对象")
	}

	payload := root
	if req, ok := root["request"].(map[string]any); ok {
		payload = req
	}

	if len(downstream) > 0 {
		switch downstream[0] {
		case DownstreamAnthropic:
			if payload["messages"] == nil && root["messages"] == nil {
				return nil, fmt.Errorf("Anthropic 请求缺少 messages")
			}
			return parseAnthropicNeutral(root, payload, streamHint, diag)
		case DownstreamOpenAIChat:
			if payload["messages"] == nil && root["messages"] == nil {
				return nil, fmt.Errorf("Chat 请求缺少 messages")
			}
			return parseOpenAIChatNeutral(root, payload, streamHint, diag)
		case DownstreamOpenAIResponses:
			if payload["input"] == nil && root["input"] == nil {
				return nil, fmt.Errorf("Responses 请求缺少 input")
			}
			return parseResponsesNeutral(root, payload, streamHint, diag)
		case DownstreamGemini:
			if payload["contents"] != nil || root["contents"] != nil {
				return parseGeminiNeutral(root, payload, streamHint, diag)
			}
			// 兼容既有 /v1internal 入口承载 Chat/Responses 请求体的调用方。
			if payload["messages"] != nil || root["messages"] != nil {
				return parseOpenAIChatNeutral(root, payload, streamHint, diag)
			}
			if payload["input"] != nil || root["input"] != nil {
				return parseResponsesNeutral(root, payload, streamHint, diag)
			}
			return nil, fmt.Errorf("Gemini 请求缺少 contents")
		}
	}

	switch {
	case payload["contents"] != nil || root["contents"] != nil:
		return parseGeminiNeutral(root, payload, streamHint, diag)
	case payload["messages"] != nil || root["messages"] != nil:
		if isAnthropicMessages(payload, root) {
			return parseAnthropicNeutral(root, payload, streamHint, diag)
		}
		return parseOpenAIChatNeutral(root, payload, streamHint, diag)
	case payload["input"] != nil || root["input"] != nil:
		return parseResponsesNeutral(root, payload, streamHint, diag)
	default:
		return nil, fmt.Errorf("无法识别的入站请求格式：既无 contents 也无 messages")
	}
}

// ---------------------------------------------------------------------------
// Gemini / Antigravity 原生体
// ---------------------------------------------------------------------------

func newBaseNeutralRequest(root, payload map[string]any, streamHint bool, modelKeys, streamKeys []string) *NeutralRequest {
	modelID := firstStringValue(modelKeys, root, payload)
	return &NeutralRequest{
		OriginalModelID: strings.TrimPrefix(modelID, "models/"),
		Stream:          firstBoolValue(streamKeys, payload, root) || streamHint,
	}
}

func recordPrivateHistoryStripped(diag *model.DiagnosticCollector) {
	diag.Record(model.ConversionDiagnostic{
		Code:     model.DiagnosticHistoryReasoningStripped,
		Message:  "跨协议续聊未重放旧模型的私有思考状态，正文和工具历史已保留",
		Severity: model.DiagnosticSeverityWarning,
	})
}

// ---------------------------------------------------------------------------
// 工具调用 ID 追踪
// ---------------------------------------------------------------------------

// pendingToolCalls 维护工具调用 ID 的生成与回填。
//
// Gemini 原生请求的 functionCall 经常不带 id，而 functionResponse 只能靠 name 关联，
// 这里按 name 维护队列，保证「调用 → 结果」能稳定配对。
type pendingToolCalls struct {
	byName map[string][]string
	seq    int
}

func newPendingToolCalls() *pendingToolCalls {
	return &pendingToolCalls{byName: make(map[string][]string)}
}

func (p *pendingToolCalls) next(name string, msgIdx, partIdx int) string {
	p.seq++
	return fmt.Sprintf("call_%d_%d_%d", msgIdx, partIdx, p.seq)
}

func (p *pendingToolCalls) add(name, id string) {
	if name == "" || id == "" {
		return
	}
	p.byName[name] = append(p.byName[name], id)
}

func (p *pendingToolCalls) resolve(name, explicitID string, msgIdx, partIdx int) string {
	if explicitID != "" {
		for toolName, ids := range p.byName {
			if name != "" && toolName != name {
				continue
			}
			for i, id := range ids {
				if id == explicitID {
					p.byName[toolName] = append(ids[:i], ids[i+1:]...)
					return explicitID
				}
			}
		}
		return explicitID
	}
	if ids := p.byName[name]; len(ids) > 0 {
		id := ids[0]
		p.byName[name] = ids[1:]
		return id
	}
	return p.next(name, msgIdx, partIdx)
}

// ---------------------------------------------------------------------------
// 通用 JSON 取值助手
// ---------------------------------------------------------------------------

func neutralRoleOf(role string) NeutralRole {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "system":
		return NeutralRoleSystem
	case "assistant", "model":
		return NeutralRoleAssistant
	case "tool", "function":
		return NeutralRoleTool
	default:
		return NeutralRoleUser
	}
}

func parseDataURL(raw string) (mimeType, data string, ok bool) {
	rest, hasPrefix := strings.CutPrefix(raw, "data:")
	if !hasPrefix {
		return "", "", false
	}
	comma := strings.Index(rest, ",")
	if comma < 0 {
		return "", "", false
	}
	header := rest[:comma]
	payload := rest[comma+1:]
	if !strings.Contains(header, ";base64") {
		return "", "", false
	}
	mimeType = strings.TrimSuffix(header, ";base64")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return mimeType, payload, true
}

func mapValue(m map[string]any, keys ...string) (map[string]any, bool) {
	for _, key := range keys {
		if v, ok := m[key].(map[string]any); ok {
			return v, true
		}
	}
	return nil, false
}

func arrayValue(m map[string]any, keys ...string) []any {
	for _, key := range keys {
		if v, ok := m[key].([]any); ok {
			return v
		}
	}
	return nil
}

func stringValue(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// firstElementValue 按「key 优先、容器次之」的顺序取第一个命中的值。
func firstElementValue(keys []string, containers ...map[string]any) (any, bool) {
	for _, key := range keys {
		for _, src := range containers {
			if src == nil {
				continue
			}
			if v, ok := src[key]; ok && v != nil {
				return v, true
			}
		}
	}
	return nil, false
}

func firstStringValue(keys []string, containers ...map[string]any) string {
	if v, ok := firstElementValue(keys, containers...); ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func firstBoolValue(keys []string, containers ...map[string]any) bool {
	if v := firstBoolPtrValue(keys, containers...); v != nil {
		return *v
	}
	return false
}

func firstBoolPtrValue(keys []string, containers ...map[string]any) *bool {
	if v, ok := firstElementValue(keys, containers...); ok {
		if b, ok := v.(bool); ok {
			return &b
		}
	}
	return nil
}

func firstFloatValue(keys []string, containers ...map[string]any) *float64 {
	if v, ok := firstElementValue(keys, containers...); ok {
		switch n := v.(type) {
		case float64:
			return &n
		case int:
			f := float64(n)
			return &f
		}
	}
	return nil
}

func firstIntValue(keys []string, containers ...map[string]any) *int {
	if v, ok := firstElementValue(keys, containers...); ok {
		switch n := v.(type) {
		case float64:
			i := int(n)
			return &i
		case int:
			return &n
		}
	}
	return nil
}

func firstArrayValue(keys []string, containers ...map[string]any) []any {
	if v, ok := firstElementValue(keys, containers...); ok {
		if arr, ok := v.([]any); ok {
			return arr
		}
	}
	return nil
}

func firstMapValue(keys []string, containers ...map[string]any) map[string]any {
	if v, ok := firstElementValue(keys, containers...); ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	return nil
}

// jsonTextValue 把任意 JSON 值序列化为文本（对象/数组输出紧凑 JSON）。
func jsonTextValue(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		v, ok := m[key]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			return t
		default:
			if raw, err := json.Marshal(t); err == nil {
				return string(raw)
			}
		}
	}
	return ""
}

// readOutputModalities 读取宿主声明的输出模态。
func readOutputModalities(payload, root map[string]any) []string {
	generation := firstMapValue([]string{"generationConfig", "generation_config"}, payload, root)
	for _, key := range []string{"responseModalities", "response_modalities", "outputModalities", "output_modalities"} {
		for _, src := range []map[string]any{generation, payload, root} {
			if src == nil {
				continue
			}
			switch v := src[key].(type) {
			case []any:
				out := make([]string, 0, len(v))
				for _, item := range v {
					if s, ok := item.(string); ok {
						out = append(out, strings.ToLower(strings.TrimSpace(s)))
					}
				}
				if len(out) > 0 {
					return out
				}
			case string:
				parts := strings.Split(v, ",")
				out := make([]string, 0, len(parts))
				for _, p := range parts {
					if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
						out = append(out, p)
					}
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}
	return nil
}

// MapValue 按候选键顺序读取嵌套对象。
func MapValue(m map[string]any, keys ...string) (map[string]any, bool) {
	return mapValue(m, keys...)
}

// ArrayValue 按候选键顺序读取嵌套数组。
func ArrayValue(m map[string]any, keys ...string) []any {
	return arrayValue(m, keys...)
}

// StringValue 读取字符串字段。
func StringValue(m map[string]any, key string) string {
	return stringValue(m, key)
}

// FirstStringValue 按 key 优先顺序读取非空字符串并修剪空白。
func FirstStringValue(keys []string, containers ...map[string]any) string {
	return firstStringValue(keys, containers...)
}
