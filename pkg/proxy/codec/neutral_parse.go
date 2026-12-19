package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	root, err := unmarshalJSONObject(body, "请求体不是合法 JSON 对象")
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("请求体为空对象")
	}

	payload := root
	if req, ok := root.LookupObject("request"); ok {
		payload = req
	}

	if len(downstream) > 0 {
		switch downstream[0] {
		case DownstreamAnthropic:
			if !payload.Present("messages") && !root.Present("messages") {
				return nil, fmt.Errorf("Anthropic 请求缺少 messages")
			}
			return parseAnthropicNeutral(root, payload, streamHint, diag)
		case DownstreamOpenAIChat:
			if !payload.Present("messages") && !root.Present("messages") {
				return nil, fmt.Errorf("Chat 请求缺少 messages")
			}
			return parseOpenAIChatNeutral(root, payload, streamHint, diag)
		case DownstreamOpenAIResponses:
			if !payload.Present("input") && !root.Present("input") {
				return nil, fmt.Errorf("Responses 请求缺少 input")
			}
			return parseResponsesNeutral(root, payload, streamHint, diag)
		case DownstreamGemini:
			if payload.Present("contents") || root.Present("contents") {
				return parseGeminiNeutral(root, payload, streamHint, diag)
			}
			// 兼容既有 /v1internal 入口承载 Chat/Responses 请求体的调用方。
			if payload.Present("messages") || root.Present("messages") {
				return parseOpenAIChatNeutral(root, payload, streamHint, diag)
			}
			if payload.Present("input") || root.Present("input") {
				return parseResponsesNeutral(root, payload, streamHint, diag)
			}
			return nil, fmt.Errorf("Gemini 请求缺少 contents")
		}
	}

	switch {
	case payload.Present("contents") || root.Present("contents"):
		return parseGeminiNeutral(root, payload, streamHint, diag)
	case payload.Present("messages") || root.Present("messages"):
		if isAnthropicMessages(payload, root) {
			return parseAnthropicNeutral(root, payload, streamHint, diag)
		}
		return parseOpenAIChatNeutral(root, payload, streamHint, diag)
	case payload.Present("input") || root.Present("input"):
		return parseResponsesNeutral(root, payload, streamHint, diag)
	default:
		return nil, fmt.Errorf("无法识别的入站请求格式：既无 contents 也无 messages")
	}
}

func newBaseNeutralRequest(root, payload jsonwire.Object, streamHint bool, modelKeys, streamKeys []string) *NeutralRequest {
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
		mimeType = model.ContentTypeBinary
	}
	return mimeType, payload, true
}

// firstElementValue 先按键再按容器匹配。首个非 null 值即使类型错误也遮蔽后面的别名。
func firstElementValue(keys []string, containers ...jsonwire.Object) (json.RawMessage, bool) {
	for _, key := range keys {
		for _, src := range containers {
			if src.Present(key) {
				return src[key], true
			}
		}
	}
	return nil, false
}

func firstStringValue(keys []string, containers ...jsonwire.Object) string {
	raw, _ := firstElementValue(keys, containers...)
	text, _ := jsonwire.String(raw)
	return strings.TrimSpace(text)
}

func firstBoolValue(keys []string, containers ...jsonwire.Object) bool {
	v := firstBoolPtrValue(keys, containers...)
	return v != nil && *v
}

func firstBoolPtrValue(keys []string, containers ...jsonwire.Object) *bool {
	raw, _ := firstElementValue(keys, containers...)
	switch string(raw) {
	case "true":
		return new(true)
	case "false":
		return new(false)
	}
	return nil
}

func firstFloatValue(keys []string, containers ...jsonwire.Object) *float64 {
	raw, _ := firstElementValue(keys, containers...)
	if n, ok := jsonwire.Number(raw); ok {
		if v, err := n.Float64(); err == nil {
			return &v
		}
	}
	return nil
}

func firstIntValue(keys []string, containers ...jsonwire.Object) *int {
	if value := firstFloatValue(keys, containers...); value != nil {
		return new(int(*value))
	}
	return nil
}

func firstArrayValue(keys []string, containers ...jsonwire.Object) []json.RawMessage {
	raw, _ := firstElementValue(keys, containers...)
	return jsonwire.Array(raw)
}

func firstMapValue(keys []string, containers ...jsonwire.Object) jsonwire.Object {
	raw, _ := firstElementValue(keys, containers...)
	return jsonwire.ViewObject(raw)
}

// jsonTextValue 按原样读取字符串，其余工具调用参数按标准 JSON 紧凑编码。
func jsonTextValue(m jsonwire.Object, keys ...string) string {
	raw, ok := firstElementValue(keys, m)
	if !ok {
		return ""
	}
	if text, ok := jsonwire.String(raw); ok {
		return text
	}
	return jsonwire.CompactValue(raw)
}

func readOutputModalities(generation, payload, root jsonwire.Object) []string {
	for _, key := range []string{"responseModalities", "response_modalities", "outputModalities", "output_modalities"} {
		for _, src := range []jsonwire.Object{generation, payload, root} {
			var out []string
			if list, ok := src.String(key); ok {
				for part := range strings.SplitSeq(list, ",") {
					if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
						out = append(out, part)
					}
				}
			} else {
				for _, item := range src.Array(key) {
					if text, ok := jsonwire.String(item); ok {
						out = append(out, strings.ToLower(strings.TrimSpace(text)))
					}
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}
