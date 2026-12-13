package proxy

import (
	"encoding/json"
	"net/http"
	"strings"
)

type modelSelectorFields struct {
	Model               string `json:"model"`
	ModelID             string `json:"model_id"`
	RequestedModel      string `json:"requestedModel"`
	RequestedModelUnder string `json:"requested_model"`
	PlanModel           string `json:"planModel"`
	PlanModelUnder      string `json:"plan_model"`
}

func (f *modelSelectorFields) candidates() []string {
	if f == nil {
		return nil
	}
	return []string{
		f.Model,
		f.RequestedModel,
		f.RequestedModelUnder,
		f.PlanModel,
		f.PlanModelUnder,
		f.ModelID,
	}
}

type modelSelectorEnvelope struct {
	modelSelectorFields
	Request *modelSelectorFields `json:"request"`
}

func parseModelSelectorEnvelope(body []byte) (modelSelectorEnvelope, bool) {
	var env modelSelectorEnvelope
	if len(body) == 0 {
		return env, false
	}
	if json.Unmarshal(body, &env) != nil {
		return modelSelectorEnvelope{}, false
	}
	return env, true
}

// outgoingModelID 检查真正发出的请求，不将默认模型或配置别名当作 wire selector。
// 多个已知 selector 不一致时保留未知，避免在 URL 与 body 之间擅自选择。
// 使用轻量结构体解析顶层与 request 标量字段，避免将几十 MB 的 contents 反序列化为 map[string]any。
func outgoingModelID(body []byte, path string) string {
	env, ok := parseModelSelectorEnvelope(body)
	return outgoingModelIDFromEnvelope(env, ok, path)
}

func outgoingModelIDFromEnvelope(env modelSelectorEnvelope, hasEnv bool, path string) string {
	selected := ""
	conflict := false
	add := func(value string) {
		value = strings.TrimPrefix(strings.TrimSpace(value), "models/")
		if value == "" {
			return
		}
		if selected != "" && selected != value {
			conflict = true
		}
		selected = value
	}
	if hasEnv {
		for _, candidate := range env.candidates() {
			add(candidate)
		}
		for _, candidate := range env.Request.candidates() {
			add(candidate)
		}
	}
	if seg := extractPathModelSegment(path); seg != "" && !strings.Contains(seg, "/") {
		add(seg)
	}
	if conflict {
		return ""
	}
	return selected
}

func extractPathModelSegment(path string) string {
	index := strings.Index(path, "/models/")
	if index < 0 {
		return ""
	}
	value := path[index+len("/models/"):]
	if colon := strings.IndexByte(value, ':'); colon >= 0 {
		value = value[:colon]
	}
	return value
}

func sniffModelFromHeaders(header http.Header) string {
	candidates := []string{
		"x-goog-model",
		"x-goog-model-id",
		"openai-model",
		"x-model-id",
		"anthropic-model",
		"model",
	}
	for _, key := range candidates {
		if val := strings.TrimSpace(header.Get(key)); val != "" {
			return strings.TrimPrefix(val, "models/")
		}
	}
	return ""
}

func extractExplicitModelID(bodyBytes []byte, path string) string {
	env, _ := parseModelSelectorEnvelope(bodyBytes)
	return extractExplicitModelIDFromEnvelope(env, path)
}

func extractExplicitModelIDFromEnvelope(m modelSelectorEnvelope, path string) string {
	for _, candidate := range m.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	for _, candidate := range m.Request.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	if seg := extractPathModelSegment(path); seg != "" {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(seg), "models/"); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
