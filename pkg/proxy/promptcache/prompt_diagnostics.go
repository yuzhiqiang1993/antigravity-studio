package promptcache

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

const maxComparedMessages = 512

// PromptDiagnostics 只记录本地请求变化。上游缓存是否命中仍以 usage 为准。
type PromptDiagnostics struct {
	First                   bool   `json:"first,omitempty"`
	ModeChanged             bool   `json:"mode_changed,omitempty"`
	SystemChanged           bool   `json:"system_changed,omitempty"`
	ToolsChanged            bool   `json:"tools_changed,omitempty"`
	ToolDeclarationsChanged bool   `json:"tool_declarations_changed,omitempty"`
	ToolPermissionsChanged  bool   `json:"tool_permissions_changed,omitempty"`
	Shortened               bool   `json:"shortened,omitempty"`
	Matched                 int    `json:"matched"`
	Compared                int    `json:"compared"`
	ResetReason             string `json:"reset_reason,omitempty"`
}

// 与上次成功轮次比较，摘要只随会话草稿提交，不写入活动日志。
type promptPrefix struct {
	mode       string
	system     [32]byte
	toolDecls  [32]byte
	toolChoice [32]byte
	length     int
	messages   [][32]byte
}

func neutralPromptPrefix(req *codec.NeutralRequest, mode string, serverLimitsTools bool, allowedNames []string, hasher *messagePrefixHasher) promptPrefix {
	next := promptPrefix{
		mode:   mode,
		system: sha256.Sum256([]byte(req.SystemPrompt)),
	}
	next.length, next.messages = neutralWireMessageHashes(req, hasher)
	next.toolDecls, next.toolChoice = neutralWireToolDigests(req, serverLimitsTools, allowedNames)
	return next
}

func neutralWireMessageHashes(req *codec.NeutralRequest, hasher *messagePrefixHasher) (int, [][32]byte) {
	if len(req.HistoryUpdates) == 0 {
		// 复用稳定化的增量哈希。每会话最多保留 16 KiB，不持有整段历史的底层数组。
		n := min(len(req.Messages), maxComparedMessages)
		hasher.at(n)
		return len(req.Messages), slices.Clone(hasher.hashes[1 : n+1])
	}
	total := len(req.Messages) + len(req.HistoryUpdates)
	out := make([][32]byte, 0, min(total, maxComparedMessages))
	prev := emptyPrefixHash
	chain := func(itemDigest [32]byte) {
		if len(out) >= maxComparedMessages {
			return
		}
		var buf [64]byte
		copy(buf[:32], prev[:])
		copy(buf[32:], itemDigest[:])
		prev = sha256.Sum256(buf[:])
		out = append(out, prev)
	}
	appendUpdate := func(text string) {
		h := sha256.New()
		writeLenString(h, "history_update")
		writeLenString(h, text)
		var sum [32]byte
		h.Sum(sum[:0])
		chain(sum)
	}
	nextUpdate := 0
	for msgIdx, message := range req.Messages {
		if message.Role != codec.NeutralRoleTool {
			nextUpdate = codec.ApplyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, msgIdx, appendUpdate)
		}
		chain(hashNeutralMessage(message, hasher.normalizeToolJSON))
	}
	codec.ApplyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendUpdate)
	return total, out
}

func neutralWireToolDigests(req *codec.NeutralRequest, serverLimitsTools bool, allowedNames []string) (declsDigest, choiceDigest [32]byte) {
	selected, choice, _ := codec.ResolveToolChoice(req)
	wireDecls := selected
	if serverLimitsTools {
		wireDecls = req.Tools
	}
	hDecls := sha256.New()
	encDecls := json.NewEncoder(hDecls)
	for i := range wireDecls {
		_ = encDecls.Encode(&wireDecls[i])
	}
	hDecls.Sum(declsDigest[:0])

	hChoice := sha256.New()
	if len(wireDecls) > 0 || len(allowedNames) > 0 || choice != nil {
		encChoice := json.NewEncoder(hChoice)
		mode := codec.NeutralToolChoiceAuto
		toolName := ""
		if choice != nil {
			if choice.Mode != "" {
				mode = choice.Mode
			}
			toolName = choice.ToolName
		}
		_ = encChoice.Encode(mode)
		if mode == codec.NeutralToolChoiceTool {
			_ = encChoice.Encode(toolName)
		}
		// 仅比较允许调用的工具权限集合（忽略宿主重排顺序），使声明保序与权限收窄可被准确区分。
		sortedAllowed := slices.Clone(allowedNames)
		slices.Sort(sortedAllowed)
		_ = encChoice.Encode(sortedAllowed)
	}
	hChoice.Sum(choiceDigest[:0])
	return declsDigest, choiceDigest
}

// ObservePrefix 对不启用稳定化的协议按原始字段摘要比较，不反序列化消息正文或改写报文。
func (c *PromptStabilityCache) ObservePrefix(body []byte, opts PromptStabilityOptions) PromptStabilityResult {
	draft, commit := c.draft(opts)
	if draft == nil {
		return PromptStabilityResult{}
	}
	fields, ok := jsonwire.IndexObject(body, 0)
	if !ok {
		return PromptStabilityResult{}
	}
	next := promptPrefix{mode: "raw"}
	for _, key := range []string{"system", "instructions", "systemInstruction", "system_instruction"} {
		if raw := fields[key].Raw; len(raw) > 0 {
			next.system = sha256.Sum256(stripCacheControlForDigest(raw))
			break
		}
	}
	next.toolDecls = sha256.Sum256(stripCacheControlForDigest(fields["tools"].Raw))
	hChoice := sha256.New()
	for _, key := range []string{"tool_choice", "toolConfig", "tool_config"} {
		hChoice.Write(fields[key].Raw)
		hChoice.Write([]byte{0})
	}
	hChoice.Sum(next.toolChoice[:0])
	for _, key := range []string{"messages", "contents", "input"} {
		raw := fields[key].Raw
		if len(raw) == 0 {
			continue
		}
		if raw[0] == '"' {
			next.length = 1
			next.messages = append(next.messages, sha256.Sum256(raw))
		} else if !jsonwire.ScanArray(raw, 0, func(i, _ int, msg []byte) {
			next.length++
			if next.length > maxComparedMessages {
				return
			}
			digest := sha256.Sum256(stripCacheControlForDigest(msg))
			next.messages = append(next.messages, digest)
			if next.length == 1 && key != "contents" {
				part, _ := jsonwire.IndexObject(msg, i)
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

// stripCacheControlForDigest 在计算原始前缀摘要前剥除纯 cache_control 断点标记，
// 避免 Anthropic 多轮滑动断点或降级剥离造成本地前缀匹配诊断误报变化。
func stripCacheControlForDigest(raw []byte) []byte {
	if !bytes.Contains(raw, []byte(`"cache_control"`)) {
		return raw
	}
	if !json.Valid(raw) || jsonwire.CheckFloatRange(raw) != nil {
		return raw
	}
	without, _ := jsonwire.RewriteObjects(bytes.TrimSpace(raw), func(node jsonwire.Object) int {
		if _, found := node["cache_control"]; !found {
			return 0
		}
		delete(node, "cache_control")
		return 1
	})
	normalized, err := jsonwire.NormalizeDocument(string(without))
	if err != nil {
		return raw
	}
	return normalized
}

func (prev *promptPrefix) compare(next promptPrefix) *PromptDiagnostics {
	d := &PromptDiagnostics{First: prev.mode == ""}
	if !d.First {
		d.ModeChanged = prev.mode != next.mode
		d.SystemChanged = prev.system != next.system
		d.ToolDeclarationsChanged = prev.toolDecls != next.toolDecls
		d.ToolPermissionsChanged = prev.toolChoice != next.toolChoice
		d.ToolsChanged = d.ToolDeclarationsChanged || d.ToolPermissionsChanged
		d.Shortened = prev.length > next.length
		d.Compared = min(len(next.messages), len(prev.messages))
		for d.Matched < d.Compared && prev.messages[d.Matched] == next.messages[d.Matched] {
			d.Matched++
		}
	}
	*prev = next
	return d
}
