package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"strings"
	"sync"
)

const (
	maxResponsesEncryptedBytes    = 256 << 10
	maxResponsesObservationBytes  = 1 << 20
	maxResponsesPendingPrefix     = 8
	maxResponsesTrackedSessions   = 512
	maxResponsesBundlesPerSession = 128
)

// ResponsesReasoningBundle 保存 Responses 工具轮次前导的原始加密推理/消息项，供后续轮次无损回放。
type ResponsesReasoningBundle struct {
	CallID        string
	ToolName      string
	CanonicalArgs string
	PrefixItems   []map[string]any
}

// ResponsesReasoningObserver 在解码 Responses 响应期间聚合前导推理状态与首个工具调用的绑定关系。
type ResponsesReasoningObserver struct {
	pendingPrefix []map[string]any
	firstTool     *ResponsesReasoningBundle
	toolOrder     int
	observedBytes int
	toolArgs      strings.Builder
	disabled      bool
	bundles       []ResponsesReasoningBundle
}

// NewResponsesReasoningObserver 创建 Responses 推理状态观测器。
func NewResponsesReasoningObserver() *ResponsesReasoningObserver {
	return &ResponsesReasoningObserver{}
}

// Observe 记录 Responses 原始状态分片与工具调用分片。
func (o *ResponsesReasoningObserver) Observe(chunk NeutralChunk) {
	if o == nil || o.disabled {
		return
	}
	switch chunk.Kind {
	case NeutralChunkReasoningState:
		if len(chunk.RawItem) == 0 {
			return
		}
		encrypted, _ := chunk.RawItem["encrypted_content"].(string)
		if len(encrypted) > maxResponsesEncryptedBytes || len(o.pendingPrefix) >= maxResponsesPendingPrefix || len(o.bundles) >= maxResponsesBundlesPerSession {
			*o = ResponsesReasoningObserver{disabled: true}
			return
		}
		raw, err := json.Marshal(chunk.RawItem)
		if err != nil {
			*o = ResponsesReasoningObserver{disabled: true}
			return
		}
		if !o.reserve(len(raw)) {
			return
		}
		o.pendingPrefix = append(o.pendingPrefix, chunk.RawItem)

	case NeutralChunkToolCall:
		if len(o.pendingPrefix) == 0 && o.firstTool == nil {
			return
		}
		if o.firstTool == nil {
			o.firstTool = &ResponsesReasoningBundle{
				CallID:      chunk.ToolID,
				ToolName:    chunk.ToolName,
				PrefixItems: o.pendingPrefix,
			}
			o.pendingPrefix = nil
			o.toolOrder = chunk.ToolIndex
		}
		if chunk.ToolIndex == o.toolOrder {
			if !o.reserve(len(chunk.ArgsText) + len(chunk.ToolID) + len(chunk.ToolName)) {
				return
			}
			if chunk.ToolID != "" {
				o.firstTool.CallID = chunk.ToolID
			}
			if chunk.ToolName != "" {
				o.firstTool.ToolName = chunk.ToolName
			}
			o.toolArgs.WriteString(chunk.ArgsText)
			if chunk.IsComplete {
				o.flushPending()
			}
		}

	case NeutralChunkCompleted:
		o.flushPending()
	}
}

func (o *ResponsesReasoningObserver) reserve(size int) bool {
	if size > maxResponsesObservationBytes-o.observedBytes {
		*o = ResponsesReasoningObserver{disabled: true}
		return false
	}
	o.observedBytes += size
	return true
}

func (o *ResponsesReasoningObserver) flushPending() {
	if o.firstTool == nil || len(o.firstTool.PrefixItems) == 0 {
		o.firstTool = nil
		return
	}
	bundle := *o.firstTool
	bundle.CanonicalArgs = CanonicalJSONString(o.toolArgs.String())
	o.toolArgs.Reset()
	o.bundles = append(o.bundles, bundle)
	o.firstTool = nil
}

// Bundles 返回本轮响应提取出的所有加密推理束。
func (o *ResponsesReasoningObserver) Bundles() []ResponsesReasoningBundle {
	if o == nil || o.disabled {
		return nil
	}
	o.flushPending()
	if len(o.bundles) == 0 {
		return nil
	}
	out := make([]ResponsesReasoningBundle, len(o.bundles))
	for i, b := range o.bundles {
		out[i] = b
		out[i].PrefixItems = cloneJSONObjectSlice(b.PrefixItems)
	}
	return out
}

type responsesReasoningEntry struct {
	scope    [32]byte
	byCallID map[string]*ResponsesReasoningBundle
	byHash   map[string]*ResponsesReasoningBundle
	order    uint64
}

// ResponsesReasoningCache 有界保存同会话、同目标模型作用域的 Responses 加密推理项。
type ResponsesReasoningCache struct {
	mu         sync.Mutex
	entries    map[string]*responsesReasoningEntry
	order      uint64
	generation uint64
}

// Clear 清空缓存并递增代际，防止停服前在途请求回写脏状态。
func (c *ResponsesReasoningCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
	c.generation++
}

// Begin 在会话串行锁内切换作用域，并为本次请求取得缓存自身的代际。
func (c *ResponsesReasoningCache) Begin(sessionID string, scope [32]byte, convertedResponses bool) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry := c.entries[sessionID]; entry != nil && (!convertedResponses || entry.scope != scope) {
		delete(c.entries, sessionID)
	}
	return c.generation
}

// Store 写入本轮 Responses 响应产生的加密推理状态。
func (c *ResponsesReasoningCache) Store(sessionID string, scope [32]byte, bundles []ResponsesReasoningBundle, generation uint64) {
	if c == nil || sessionID == "" || len(sessionID) > 512 || len(bundles) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if c.entries == nil {
		c.entries = make(map[string]*responsesReasoningEntry)
	}
	entry := c.entries[sessionID]
	if entry == nil {
		if len(c.entries) >= maxResponsesTrackedSessions {
			evictOldestResponsesEntry(c.entries)
		}
		entry = &responsesReasoningEntry{
			scope:    scope,
			byCallID: make(map[string]*ResponsesReasoningBundle),
			byHash:   make(map[string]*ResponsesReasoningBundle),
		}
		c.entries[sessionID] = entry
	} else if entry.scope != scope {
		entry.scope = scope
		entry.byCallID = make(map[string]*ResponsesReasoningBundle)
		entry.byHash = make(map[string]*ResponsesReasoningBundle)
	}
	c.order++
	entry.order = c.order

	for _, bundle := range bundles {
		if len(bundle.PrefixItems) == 0 {
			continue
		}
		if len(entry.byCallID) >= maxResponsesBundlesPerSession || len(entry.byHash) >= maxResponsesBundlesPerSession {
			entry.byCallID = make(map[string]*ResponsesReasoningBundle)
			entry.byHash = make(map[string]*ResponsesReasoningBundle)
		}
		bundle.PrefixItems = cloneJSONObjectSlice(bundle.PrefixItems)
		if bundle.CallID != "" {
			if previous := entry.byCallID[bundle.CallID]; previous != nil {
				oldKey := responsesCallSignatureHash(previous.ToolName, previous.CanonicalArgs)
				if entry.byHash[oldKey] == previous {
					delete(entry.byHash, oldKey)
				}
			}
			entry.byCallID[bundle.CallID] = &bundle
		}
		if bundle.ToolName != "" {
			key := responsesCallSignatureHash(bundle.ToolName, bundle.CanonicalArgs)
			previous, exists := entry.byHash[key]
			if !exists || (previous != nil && bundle.CallID != "" && previous.CallID == bundle.CallID) {
				entry.byHash[key] = &bundle
			} else {
				entry.byHash[key] = nil // 名称和参数对应多个调用，缺失 ID 时无法确认来源。
			}
		}
	}
}

// Attach 为有明确来源的工具调用附加原始推理项。
func (c *ResponsesReasoningCache) Attach(req *NeutralRequest, sessionID string, scope [32]byte, generation uint64) {
	if c == nil || req == nil || sessionID == "" || len(req.Messages) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[sessionID]
	if entry == nil || generation != c.generation || entry.scope != scope {
		entry = nil
	} else {
		c.order++
		entry.order = c.order
	}

	for _, msg := range req.Messages {
		if msg.Role != NeutralRoleAssistant {
			continue
		}
		for i := range msg.Contents {
			block := &msg.Contents[i]
			block.responsesReplay = nil
			if entry == nil || block.Kind != NeutralContentToolCall {
				continue
			}
			args := CanonicalJSONString(block.Arguments)
			bundle := entry.byCallID[block.ToolCallID]
			if block.ToolCallID == "" || block.syntheticCallID {
				bundle = entry.byHash[responsesCallSignatureHash(block.ToolName, args)]
			}
			if bundle != nil && bundle.ToolName == block.ToolName && bundle.CanonicalArgs == args {
				block.responsesReplay = &ResponsesReasoningBundle{
					CallID: block.ToolCallID, ToolName: block.ToolName, CanonicalArgs: args,
					PrefixItems: cloneJSONObjectSlice(bundle.PrefixItems),
				}
			}
		}
	}
}

func evictOldestResponsesEntry(entries map[string]*responsesReasoningEntry) {
	var oldestKey string
	var oldestOrder uint64 = ^uint64(0)
	for key, entry := range entries {
		if entry.order < oldestOrder {
			oldestKey = key
			oldestOrder = entry.order
		}
	}
	if oldestKey != "" {
		delete(entries, oldestKey)
	}
}

func responsesCallSignatureHash(toolName, canonicalArgs string) string {
	sum := sha256.Sum256([]byte(toolName + "\x00" + canonicalArgs))
	return hex.EncodeToString(sum[:16])
}

// CanonicalJSONString 将 JSON 对象/值序列化为按字典序稳定排序的紧凑 JSON，非合法 JSON 原样返回。
func CanonicalJSONString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "{}"
	}
	var parsed any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if !json.Valid([]byte(trimmed)) || decoder.Decode(&parsed) != nil {
		return raw
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		return raw
	}
	return string(encoded)
}

func cloneJSONObject(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return maps.Clone(src)
	}
	var cloned map[string]any
	if json.Unmarshal(raw, &cloned) != nil {
		return maps.Clone(src)
	}
	return cloned
}

func cloneJSONObjectSlice(src []map[string]any) []map[string]any {
	if len(src) == 0 {
		return nil
	}
	out := make([]map[string]any, len(src))
	for i, item := range src {
		out[i] = cloneJSONObject(item)
	}
	return out
}
