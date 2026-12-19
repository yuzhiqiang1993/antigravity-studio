package network

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"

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
	var root map[string]any
	if err := json.Unmarshal(trimmed, &root); err != nil || root == nil {
		return nil, fmt.Errorf("上游返回的不是有效 JSON 对象")
	}
	if errMsg := extractProbeJSONError(root); errMsg != "" {
		return nil, fmt.Errorf("上游在 HTTP 200 响应中返回错误: %s", errMsg)
	}

	var hasAnswer bool
	switch protocol {
	case model.ProtocolOpenAIResponses:
		if status, _ := root["status"].(string); status != "" && status != "completed" {
			return nil, fmt.Errorf("Responses 响应未完成 (status=%s)", status)
		}
		hasAnswer = hasResponsesProbeAnswer(root)
	case model.ProtocolAnthropicMessages:
		if t, _ := root["type"].(string); t == "error" {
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
	tier, _ := root["service_tier"].(string)
	return &modelProbeParsed{serviceTier: strings.ToLower(strings.TrimSpace(tier))}, nil
}

func extractProbeJSONError(root map[string]any) string {
	rawErr, exists := root["error"]
	if !exists || rawErr == nil {
		return ""
	}
	switch v := rawErr.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		if msg, _ := v["message"].(string); strings.TrimSpace(msg) != "" {
			return strings.TrimSpace(msg)
		}
		if code, _ := v["code"].(string); strings.TrimSpace(code) != "" {
			return strings.TrimSpace(code)
		}
		return "error"
	default:
		return "error"
	}
}

func hasOpenAIChatProbeAnswer(root map[string]any) bool {
	choices, _ := root["choices"].([]any)
	for _, item := range choices {
		choice, _ := item.(map[string]any)
		if choice == nil {
			continue
		}
		msg, _ := choice["message"].(map[string]any)
		if msg == nil {
			msg, _ = choice["delta"].(map[string]any)
		}
		if msg == nil {
			continue
		}
		if hasNonEmptyTextValue(msg["content"]) || hasNonEmptyTextValue(msg["refusal"]) {
			return true
		}
		if calls, _ := msg["tool_calls"].([]any); len(calls) > 0 {
			return true
		}
		if calls, _ := msg["toolCalls"].([]any); len(calls) > 0 {
			return true
		}
	}
	return false
}

func hasResponsesProbeAnswer(root map[string]any) bool {
	if text, _ := root["output_text"].(string); strings.TrimSpace(text) != "" {
		return true
	}
	output, _ := root["output"].([]any)
	for _, itemVal := range output {
		item, _ := itemVal.(map[string]any)
		if item == nil {
			continue
		}
		switch item["type"] {
		case "function_call":
			if name, _ := item["name"].(string); strings.TrimSpace(name) != "" {
				return true
			}
		case "message":
			content, _ := item["content"].([]any)
			for _, partVal := range content {
				part, _ := partVal.(map[string]any)
				if part == nil {
					continue
				}
				if hasNonEmptyTextValue(part["text"]) || hasNonEmptyTextValue(part["refusal"]) {
					return true
				}
			}
		}
	}
	return false
}

func hasAnthropicProbeAnswer(root map[string]any) bool {
	content, _ := root["content"].([]any)
	for _, itemVal := range content {
		part, _ := itemVal.(map[string]any)
		if part == nil {
			continue
		}
		switch part["type"] {
		case "text":
			if hasNonEmptyTextValue(part["text"]) {
				return true
			}
		case "tool_use":
			if name, _ := part["name"].(string); strings.TrimSpace(name) != "" {
				return true
			}
		}
	}
	return false
}

func hasGeminiProbeAnswer(root map[string]any) bool {
	if inner, ok := root["response"].(map[string]any); ok && inner != nil {
		root = inner
	}
	candidates, _ := root["candidates"].([]any)
	for _, itemVal := range candidates {
		cand, _ := itemVal.(map[string]any)
		if cand == nil {
			continue
		}
		content, _ := cand["content"].(map[string]any)
		parts, _ := content["parts"].([]any)
		for _, partVal := range parts {
			part, _ := partVal.(map[string]any)
			if part == nil {
				continue
			}
			if thought, _ := part["thought"].(bool); thought {
				continue
			}
			if hasNonEmptyTextValue(part["text"]) || part["functionCall"] != nil || part["inlineData"] != nil {
				return true
			}
		}
	}
	return false
}

func hasNonEmptyTextValue(v any) bool {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val) != ""
	case []any:
		for _, elem := range val {
			part, _ := elem.(map[string]any)
			if part != nil && hasNonEmptyTextValue(part["text"]) {
				return true
			}
		}
	}
	return false
}

func classifyFastTierStatus(responseTier string) (status string, message string) {
	switch responseTier {
	case "priority", "fast":
		return "confirmed", fmt.Sprintf("Fast 已确认 (%s)", responseTier)
	case "default":
		return "default", "已返回有效回答，但服务商回显 default（未走 Fast）"
	case "":
		return "unreported", "已返回有效回答，但服务商未回报服务档位（Fast 未确认）"
	default:
		return "other", fmt.Sprintf("已返回有效回答，服务商回报档位: %s", responseTier)
	}
}
