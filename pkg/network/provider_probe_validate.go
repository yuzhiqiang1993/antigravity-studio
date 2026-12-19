package network

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const maxModelProbeResponseBytes = 1 << 20

type modelProbeParsed struct {
	serviceTier string
}

func readModelProbeBody(resp *http.Response) ([]byte, error) {
	reader := resp.Body
	encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values(model.HeaderContentEncoding), ",")))
	switch encoding {
	case "", "identity":
	case "gzip", "x-gzip":
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("上游响应解压失败: %w", err)
		}
		defer gz.Close()
		reader = gz
	default:
		return nil, fmt.Errorf("不支持的上游 Content-Encoding: %s", encoding)
	}
	raw, exceeded, err := limitio.Read(reader, maxModelProbeResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("读取上游响应失败: %w", err)
	}
	if exceeded {
		return nil, fmt.Errorf("上游响应体超过 %d 字节上限", maxModelProbeResponseBytes)
	}
	return raw, nil
}

func validateModelProbeResponse(protocol string, contentType string, raw []byte) (*modelProbeParsed, error) {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("上游返回空响应体")
	}
	if strings.EqualFold(mediaType, "text/html") || trimmed[0] == '<' {
		return nil, fmt.Errorf("端点返回了 HTML 页面而非模型响应，请检查 Base URL 或生成端点")
	}
	var root jsonwire.Object
	if err := json.Unmarshal(trimmed, &root); err != nil || root == nil {
		return nil, fmt.Errorf("上游返回的不是有效 JSON 对象")
	}
	if errMsg := extractProbeJSONError(root); errMsg != "" {
		return nil, fmt.Errorf("上游在 HTTP 200 响应中返回错误: %s", errMsg)
	}

	var hasAnswer bool
	switch protocol {
	case model.ProtocolOpenAIResponses:
		if status, _ := root.String("status"); status != "" && status != "completed" {
			return nil, fmt.Errorf("Responses 响应未完成 (status=%s)", status)
		}
		hasAnswer = hasResponsesProbeAnswer(root)
	case model.ProtocolAnthropicMessages:
		if t, _ := root.String("type"); t == "error" {
			return nil, fmt.Errorf("Anthropic 上游返回错误响应")
		}
		hasAnswer = hasAnthropicProbeAnswer(root)
	case model.ProtocolGeminiGenerateContent:
		hasAnswer = hasGeminiProbeAnswer(root)
	default:
		hasAnswer = hasOpenAIChatProbeAnswer(root)
	}
	if !hasAnswer {
		return nil, fmt.Errorf("上游返回 HTTP 200 但未包含有效回答内容")
	}
	tier, _ := root.String("service_tier")
	return &modelProbeParsed{serviceTier: strings.ToLower(strings.TrimSpace(tier))}, nil
}

func extractProbeJSONError(root jsonwire.Object) string {
	if !root.Present("error") {
		return ""
	}
	if message, ok := root.String("error"); ok {
		return strings.TrimSpace(message)
	}
	if message := root.Object("error").FirstString("message", "code"); message != "" {
		return message
	}
	return "error"
}

func hasOpenAIChatProbeAnswer(root jsonwire.Object) bool {
	for _, item := range root.Array("choices") {
		choice := jsonwire.ViewObject(item)
		msg := choice.Object("message")
		if msg == nil {
			msg = choice.Object("delta")
		}
		if hasProbeText(msg, "content") || hasProbeText(msg, "refusal") ||
			len(msg.Array("tool_calls")) > 0 || len(msg.Array("toolCalls")) > 0 {
			return true
		}
	}
	return false
}

func hasResponsesProbeAnswer(root jsonwire.Object) bool {
	if root.FirstString("output_text") != "" {
		return true
	}
	for _, raw := range root.Array("output") {
		item := jsonwire.ViewObject(raw)
		switch kind, _ := item.String("type"); kind {
		case "function_call":
			if item.FirstString("name") != "" {
				return true
			}
		case "message":
			for _, partRaw := range item.Array("content") {
				part := jsonwire.ViewObject(partRaw)
				if hasProbeText(part, "text") || hasProbeText(part, "refusal") {
					return true
				}
			}
		}
	}
	return false
}

func hasAnthropicProbeAnswer(root jsonwire.Object) bool {
	for _, raw := range root.Array("content") {
		part := jsonwire.ViewObject(raw)
		switch kind, _ := part.String("type"); kind {
		case "text":
			if hasProbeText(part, "text") {
				return true
			}
		case "tool_use":
			if part.FirstString("name") != "" {
				return true
			}
		}
	}
	return false
}

func hasGeminiProbeAnswer(root jsonwire.Object) bool {
	if inner := root.Object("response"); inner != nil {
		root = inner
	}
	for _, candidate := range root.Array("candidates") {
		content := jsonwire.ViewObject(candidate).Object("content")
		for _, raw := range content.Array("parts") {
			part := jsonwire.ViewObject(raw)
			if thought, _ := part.Bool("thought"); thought {
				continue
			}
			if hasProbeText(part, "text") || part.Present("functionCall") || part.Present("inlineData") {
				return true
			}
		}
	}
	return false
}

func hasProbeText(obj jsonwire.Object, key string) bool {
	if obj.FirstString(key) != "" {
		return true
	}
	for _, raw := range obj.Array(key) {
		if hasProbeText(jsonwire.ViewObject(raw), "text") {
			return true
		}
	}
	return false
}

func classifyFastTierStatus(responseTier string) (status string, message string) {
	switch responseTier {
	case model.OpenAIFastTier, model.OpenAILegacyFastTier:
		return "confirmed", fmt.Sprintf("Fast 已确认 (%s)", responseTier)
	case "default":
		return "default", "已返回有效回答，但服务商回显 default（未走 Fast）"
	case "":
		return "unreported", "已返回有效回答，但服务商未回报服务档位（Fast 未确认）"
	default:
		return "other", fmt.Sprintf("已返回有效回答，服务商回报档位: %s", responseTier)
	}
}
