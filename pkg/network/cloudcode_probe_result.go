package network

import (
	"encoding/json"
	"strings"
)

type probeChunk struct {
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
			probeChunk
			Response *probeChunk `json:"response"`
		}
		if json.Unmarshal([]byte(payload), &envelope) != nil || envelope.Error != nil {
			return false
		}
		chunk := &envelope.probeChunk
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
