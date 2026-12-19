package network

import (
	"encoding/json"
	"errors"
	"strings"
)

// TextChunk 描述生成响应中与唤醒、筛查和辅助文本有关的字段。
type TextChunk struct {
	Usage      json.RawMessage `json:"usageMetadata"`
	Error      json.RawMessage `json:"error"`
	Candidates []struct {
		FinishReason string `json:"finishReason"`
		Content      struct {
			Parts []struct {
				Text    string          `json:"text"`
				Thought json.RawMessage `json:"thought"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// DecodeTextChunk 兼容直接的候选列表与 CloudCode response 包裹层。
// 只消费可识别字段。额外候选或可选字段类型不符时，其他有效片段仍然可用。
func DecodeTextChunk(data []byte) TextChunk {
	var envelope struct {
		TextChunk
		Response json.RawMessage `json:"response"`
	}
	var badField *json.UnmarshalTypeError
	if err := json.Unmarshal(data, &envelope); err != nil && !errors.As(err, &badField) {
		return TextChunk{}
	}
	if len(envelope.Response) > 0 && envelope.Response[0] == '{' {
		var inner TextChunk
		if err := json.Unmarshal(envelope.Response, &inner); err != nil && !errors.As(err, &badField) {
			return TextChunk{}
		}
		return inner
	}
	return envelope.TextChunk
}

func (c *TextChunk) HasCandidateContent() bool {
	for _, candidate := range c.Candidates {
		for _, part := range candidate.Content.Parts {
			if probePartHasText(part.Text, part.Thought) {
				return true
			}
		}
	}
	var usage struct {
		Count float64 `json:"candidatesTokenCount"`
	}
	return len(c.Usage) > 0 && json.Unmarshal(c.Usage, &usage) == nil && int(usage.Count) > 0
}

func probePartHasText(text string, thought json.RawMessage) bool {
	if strings.TrimSpace(text) != "" {
		return true
	}
	if len(thought) == 0 {
		return false
	}
	var thoughtText string
	return json.Unmarshal(thought, &thoughtText) == nil && strings.TrimSpace(thoughtText) != ""
}

// CompletedCloudCodeProbe checks a fully read, bounded SSE reply to a text probe.
// Neither a 2xx header nor a terminal event without generated text proves inference succeeded.
func CompletedCloudCodeProbe(body string) bool {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var text, finished, done bool
	for body != "" {
		frame, rest, complete := strings.Cut(body, "\n\n")
		if !complete {
			return strings.TrimSpace(frame) == "" && text && (finished || done)
		}
		body = rest
		var data []string
		for line := range strings.SplitSeq(frame, "\n") {
			field, value, _ := strings.Cut(line, ":")
			switch field {
			case "data":
				data = append(data, strings.TrimSpace(value))
			case "event":
				if strings.EqualFold(strings.TrimSpace(value), "error") {
					return false
				}
			case "", "id", "retry":
			default:
				return false
			}
		}
		if len(data) == 0 {
			continue
		}
		if done {
			return false
		}
		payload := strings.Join(data, "\n")
		if payload == "[DONE]" {
			done = true
			continue
		}
		var envelope struct {
			TextChunk
			Response *TextChunk `json:"response"`
		}
		if json.Unmarshal([]byte(payload), &envelope) != nil || envelope.Error != nil {
			return false
		}
		chunk := &envelope.TextChunk
		if envelope.Response != nil {
			chunk = envelope.Response
		}
		if chunk.Error != nil {
			return false
		}
		for _, c := range chunk.Candidates {
			for _, p := range c.Content.Parts {
				text = text || probePartHasText(p.Text, p.Thought)
			}
			switch c.FinishReason {
			case "STOP", "MAX_TOKENS":
				finished = true
			case "", "FINISH_REASON_UNSPECIFIED":
			default:
				return false
			}
		}
	}
	return text && (finished || done)
}
