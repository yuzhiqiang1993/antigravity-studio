package codec

import (
	"encoding/json"
	"maps"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 未提供额外参数时直接编码协议结构。只在扩展字段存在时索引顶层，受保护键不允许覆盖。
func marshalProviderRequest[T chatRequest | responsesRequest | anthropicRequest | geminiRequest | imageRequest](body T, extra jsonwire.Object, protected map[string]struct{}) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil || len(extra) == 0 {
		return raw, err
	}
	fields := jsonwire.ViewObject(raw)
	for key, value := range extra {
		if _, reserved := protected[key]; !reserved {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

// OpenAI 的执行档位和本次工具白名单优先于客户端扩展字段。禁止原地修改共享请求。
func (req *NeutralRequest) openAIFields(exec *ResolvedExecution, disableSearch bool) (string, jsonwire.Object) {
	extra := req.ExtraBody
	tier := ""
	if exec != nil && exec.Variant.Fast {
		tier = model.OpenAIFastTier
	}
	_, hasTier := extra["service_tier"]
	_, hasSearch := extra["web_search_options"]
	if tier != "" && hasTier || disableSearch && hasSearch {
		extra = maps.Clone(extra)
		if tier != "" {
			delete(extra, "service_tier")
		}
		if disableSearch {
			delete(extra, "web_search_options")
		}
	}
	return tier, extra
}

type sampling struct {
	temperature, topP *float64
	maxTokens, topK   *int
}

// 有执行计划时，以解析后的采样选项为准，未指定的参数不回填客户端值。
func (req *NeutralRequest) sampling(exec *ResolvedExecution) sampling {
	if exec != nil {
		return sampling{exec.Temperature, exec.TopP, exec.MaxTokens, exec.TopK}
	}
	return sampling{req.Temperature, req.TopP, req.MaxTokens, req.TopK}
}

type functionSpec struct {
	Description string          `json:"description"`
	Name        string          `json:"name"`
	Parameters  jsonwire.Object `json:"parameters"`
}

// Gemini 与 Anthropic 共用工具对象输入，沿用空串默认值与显式 null 的差异。
func toolObject(text string) (json.RawMessage, error) {
	if text == "" {
		return json.RawMessage("{}"), nil
	}
	data := []byte(text)
	if json.Valid(data) {
		start := jsonwire.SkipSpaces(data, 0)
		if data[start] == '{' || data[start] == 'n' {
			return jsonwire.NormalizeValue(data)
		}
	}
	var value jsonwire.Object
	return nil, json.Unmarshal(data, &value)
}
