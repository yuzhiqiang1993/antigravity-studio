package codec

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"slices"
)

const maxComparedMessages = 512

// PromptDiagnostics 只记录本地请求变化。上游缓存是否命中仍以 usage 为准。
type PromptDiagnostics struct {
	First         bool   `json:"first,omitempty"`
	ModeChanged   bool   `json:"mode_changed,omitempty"`
	SystemChanged bool   `json:"system_changed,omitempty"`
	ToolsChanged  bool   `json:"tools_changed,omitempty"`
	Shortened     bool   `json:"shortened,omitempty"`
	Matched       int    `json:"matched"`
	Compared      int    `json:"compared"`
	ResetReason   string `json:"reset_reason,omitempty"`
}

// 与上次成功轮次比较，摘要只随会话草稿提交，不写入活动日志。
type promptPrefix struct {
	mode     string
	system   [32]byte
	tools    [32]byte
	length   int
	messages [][32]byte
}

func neutralPromptPrefix(req *NeutralRequest, mode string, hasher *messagePrefixHasher) promptPrefix {
	// 复用稳定化的增量哈希。每会话最多保留 16 KiB，不持有整段历史的底层数组。
	n := min(len(req.Messages), maxComparedMessages)
	hasher.at(n)
	next := promptPrefix{
		mode:     mode,
		system:   sha256.Sum256([]byte(req.SystemPrompt)),
		length:   len(req.Messages),
		messages: slices.Clone(hasher.hashes[1 : n+1]),
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	for i := range req.Tools {
		_ = enc.Encode(&req.Tools[i])
	}
	_ = enc.Encode(req.ToolChoice)
	h.Sum(next.tools[:0])
	return next
}

// ObservePrefix 对不启用稳定化的协议按原始字段摘要比较，不反序列化消息正文或改写报文。
func (c *PromptStabilityCache) ObservePrefix(body []byte, opts PromptStabilityOptions) PromptStabilityResult {
	draft, commit := c.draft(opts)
	if draft == nil {
		return PromptStabilityResult{}
	}
	fields, ok := IndexTopObjectSpans(body, 0)
	if !ok {
		return PromptStabilityResult{}
	}
	next := promptPrefix{mode: "raw"}
	for _, key := range []string{"system", "instructions", "systemInstruction", "system_instruction"} {
		if raw := fields[key].Raw; len(raw) > 0 {
			next.system = sha256.Sum256(raw)
			break
		}
	}
	h := sha256.New()
	for _, key := range []string{"tools", "tool_choice", "toolConfig", "tool_config"} {
		h.Write(fields[key].Raw)
		h.Write([]byte{0})
	}
	h.Sum(next.tools[:0])
	for _, key := range []string{"messages", "contents", "input"} {
		raw := fields[key].Raw
		if len(raw) == 0 {
			continue
		}
		if raw[0] == '"' {
			next.length = 1
			next.messages = append(next.messages, sha256.Sum256(raw))
		} else if !ScanJSONArraySpans(raw, 0, func(i, _ int, msg []byte) {
			next.length++
			if next.length > maxComparedMessages {
				return
			}
			digest := sha256.Sum256(msg)
			next.messages = append(next.messages, digest)
			if next.length == 1 && key != "contents" {
				part, _ := IndexTopObjectSpans(msg, i)
				role := part["role"].Raw
				if bytes.Equal(role, []byte(`"system"`)) || bytes.Equal(role, []byte(`"developer"`)) {
					next.system = digest
				}
			}
		}) {
			return PromptStabilityResult{}
		}
		return PromptStabilityResult{Diagnostics: draft.prefix.compare(next), commit: commit}
	}
	return PromptStabilityResult{}
}

func (prev *promptPrefix) compare(next promptPrefix) *PromptDiagnostics {
	d := &PromptDiagnostics{First: prev.mode == ""}
	if !d.First {
		d.ModeChanged = prev.mode != next.mode
		d.SystemChanged = prev.system != next.system
		d.ToolsChanged = prev.tools != next.tools
		d.Shortened = prev.length > next.length
		d.Compared = min(len(next.messages), len(prev.messages))
		for d.Matched < d.Compared && prev.messages[d.Matched] == next.messages[d.Matched] {
			d.Matched++
		}
	}
	*prev = next
	return d
}
