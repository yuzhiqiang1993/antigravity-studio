package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
)

const (
	maxResponsesEncryptedBytes    = 256 << 10
	maxResponsesObservationBytes  = 1 << 20
	maxResponsesPendingPrefix     = 8
	maxResponsesTrackedSessions   = 512
	maxResponsesBundlesPerSession = 128
	maxResponsesCacheTotalBytes   = 32 << 20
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
		if err != nil || len(raw) > maxResponsesEncryptedBytes {
			*o = ResponsesReasoningObserver{disabled: true}
			return
		}
		if !o.reserve(len(raw)) {
			return
		}
		o.pendingPrefix = append(o.pendingPrefix, chunk.RawItem)

	case NeutralChunkToolCall, neutralChunkReplayTool:
		if chunk.Kind == neutralChunkReplayTool && chunk.ToolID == "" {
			o.pendingPrefix = nil
			return
		}
		if len(o.pendingPrefix) == 0 && o.firstTool == nil {
			return
		}
		if len(chunk.replayOrder) > 0 && o.completeTerminalPrefix(chunk) {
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

// 同一调用的密文可能分两次到齐。按终帧顺序合并，保留终帧省略的既有前缀。
func (o *ResponsesReasoningObserver) completeTerminalPrefix(chunk NeutralChunk) bool {
	var previous *ResponsesReasoningBundle
	if chunk.Kind == neutralChunkReplayTool {
		for i := range o.bundles {
			b := &o.bundles[i]
			if b.CallID == chunk.ToolID && b.ToolName == chunk.ToolName && b.CanonicalArgs == CanonicalJSONString(chunk.ArgsText) {
				previous = b
				break
			}
		}
	}
	if previous != nil {
		if len(previous.PrefixItems)+len(o.pendingPrefix) > maxResponsesPendingPrefix {
			*o = ResponsesReasoningObserver{disabled: true}
			return true
		}
		o.pendingPrefix = append(previous.PrefixItems, o.pendingPrefix...)
	}
	slices.SortStableFunc(o.pendingPrefix, func(a, b map[string]any) int {
		return slices.Index(chunk.replayOrder, stringValue(a, "encrypted_content")) - slices.Index(chunk.replayOrder, stringValue(b, "encrypted_content"))
	})
	if previous == nil {
		return false
	}
	previous.PrefixItems, o.pendingPrefix = o.pendingPrefix, nil
	return true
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
	return o.BundlesForTools(nil)
}

// BundlesForTools 按实际允许的工具筛选已关联的回放，防止被拒工具的前缀挂到下一项。
func (o *ResponsesReasoningObserver) BundlesForTools(offered map[string]struct{}) []ResponsesReasoningBundle {
	if o == nil || o.disabled {
		return nil
	}
	o.flushPending()
	if len(o.bundles) == 0 {
		return nil
	}
	var out []ResponsesReasoningBundle
	for _, b := range o.bundles {
		if _, ok := offered[b.ToolName]; offered != nil && !ok {
			continue
		}
		b.PrefixItems = cloneJSONObjectSlice(b.PrefixItems)
		out = append(out, b)
	}
	return out
}

type responsesCachedBundle struct {
	bundle   *ResponsesReasoningBundle
	hashKey  string
	approxSz int
}

type responsesReasoningEntry struct {
	scope      [32]byte
	items      []*responsesCachedBundle
	byCallID   map[string]*responsesCachedBundle
	byHash     map[string]*ResponsesReasoningBundle
	hashCounts map[string]int
	approxSize int
	order      uint64
}

func newResponsesReasoningEntry(scope [32]byte) *responsesReasoningEntry {
	return &responsesReasoningEntry{
		scope:      scope,
		byCallID:   make(map[string]*responsesCachedBundle),
		byHash:     make(map[string]*ResponsesReasoningBundle),
		hashCounts: make(map[string]int),
	}
}

// ResponsesReasoningCache 有界保存同会话、同目标模型作用域的 Responses 加密推理项。
type ResponsesReasoningCache struct {
	mu         sync.Mutex
	entries    map[string]*responsesReasoningEntry
	totalBytes int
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
	c.totalBytes = 0
	c.generation++
}

// Begin 在会话串行锁内切换作用域，并为本次请求取得缓存自身的代际。
func (c *ResponsesReasoningCache) Begin(sessionID string, scope [32]byte, convertedResponses bool) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry := c.entries[sessionID]; entry != nil && (!convertedResponses || entry.scope != scope) {
		c.removeEntry(sessionID)
	}
	return c.generation
}

// Store 写入本轮 Responses 响应产生的加密推理状态。
func (c *ResponsesReasoningCache) Store(sessionID string, scope [32]byte, bundles []ResponsesReasoningBundle, generation uint64) {
	if c == nil || sessionID == "" || len(sessionID) > maxSessionIDBytes || len(bundles) == 0 {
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
			c.evictOldestSession("")
		}
		entry = newResponsesReasoningEntry(scope)
		c.entries[sessionID] = entry
	} else if entry.scope != scope {
		c.totalBytes -= entry.approxSize
		entry = newResponsesReasoningEntry(scope)
		c.entries[sessionID] = entry
	}
	c.order++
	entry.order = c.order

	for _, bundle := range bundles {
		if len(bundle.PrefixItems) == 0 {
			continue
		}
		stored := bundle
		var itemsBytes int
		stored.PrefixItems, itemsBytes = cloneJSONObjectSliceWithSize(bundle.PrefixItems)
		approxSz := len(stored.CallID) + len(stored.ToolName) + len(stored.CanonicalArgs) + itemsBytes + 128
		if approxSz > maxResponsesCacheTotalBytes {
			continue
		}

		if stored.CallID != "" {
			if prev := entry.byCallID[stored.CallID]; prev != nil {
				c.removeBundleNode(entry, prev)
			}
		}
		for len(entry.items) >= maxResponsesBundlesPerSession {
			c.evictOldestBundle(entry)
		}
		node := &responsesCachedBundle{bundle: &stored, approxSz: approxSz}
		if stored.ToolName != "" {
			node.hashKey = responsesCallSignatureHash(stored.ToolName, stored.CanonicalArgs)
		}
		entry.items = append(entry.items, node)
		entry.approxSize += node.approxSz
		c.totalBytes += node.approxSz
		if stored.CallID != "" {
			entry.byCallID[stored.CallID] = node
		}
		if node.hashKey != "" {
			entry.hashCounts[node.hashKey]++
			if _, exists := entry.byHash[node.hashKey]; !exists {
				entry.byHash[node.hashKey] = &stored
			} else {
				entry.byHash[node.hashKey] = nil // 名称和参数对应多个调用，缺失 ID 时无法确认来源。
			}
		}
		c.enforceTotalBytesBudget(sessionID)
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

	// 读取侧与写入侧保持双向唯一：历史中同一工具名+参数出现多次时，无 ID 调用一律跳过回放，
	// 防止同一密文重复挂载或错绑到未携带推理的同名调用。
	var sigCounts map[string]int
	var usedCallIDs map[string]bool
	if entry != nil {
		sigCounts = make(map[string]int)
		usedCallIDs = make(map[string]bool)
		for _, msg := range req.Messages {
			if msg.Role != NeutralRoleAssistant {
				continue
			}
			for i := range msg.Contents {
				block := &msg.Contents[i]
				if block.Kind != NeutralContentToolCall {
					continue
				}
				sig := responsesCallSignatureHash(block.ToolName, CanonicalJSONString(block.Arguments))
				sigCounts[sig]++
			}
		}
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
			var bundle *ResponsesReasoningBundle
			if block.ToolCallID == "" || block.syntheticCallID {
				sig := responsesCallSignatureHash(block.ToolName, args)
				if sigCounts[sig] == 1 {
					bundle = entry.byHash[sig]
				}
			} else if !usedCallIDs[block.ToolCallID] {
				if node := entry.byCallID[block.ToolCallID]; node != nil {
					bundle = node.bundle
					usedCallIDs[block.ToolCallID] = true
				}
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

func (c *ResponsesReasoningCache) removeEntry(sessionID string) {
	if entry := c.entries[sessionID]; entry != nil {
		c.totalBytes -= entry.approxSize
		delete(c.entries, sessionID)
	}
}

func (c *ResponsesReasoningCache) removeBundleNode(entry *responsesReasoningEntry, target *responsesCachedBundle) {
	for i, item := range entry.items {
		if item == target {
			copy(entry.items[i:], entry.items[i+1:])
			entry.items[len(entry.items)-1] = nil
			entry.items = entry.items[:len(entry.items)-1]
			break
		}
	}
	if target.bundle.CallID != "" && entry.byCallID[target.bundle.CallID] == target {
		delete(entry.byCallID, target.bundle.CallID)
	}
	if target.hashKey != "" {
		entry.hashCounts[target.hashKey]--
		if entry.hashCounts[target.hashKey] <= 0 {
			delete(entry.hashCounts, target.hashKey)
			delete(entry.byHash, target.hashKey)
		} else if entry.byHash[target.hashKey] == target.bundle {
			entry.byHash[target.hashKey] = nil
		}
	}
	entry.approxSize -= target.approxSz
	c.totalBytes -= target.approxSz
}

func (c *ResponsesReasoningCache) evictOldestBundle(entry *responsesReasoningEntry) {
	if len(entry.items) == 0 {
		return
	}
	c.removeBundleNode(entry, entry.items[0])
}

func (c *ResponsesReasoningCache) evictOldestSession(keepSessionID string) bool {
	var oldestKey string
	var oldestOrder uint64 = ^uint64(0)
	for key, entry := range c.entries {
		if key == keepSessionID {
			continue
		}
		if entry.order < oldestOrder {
			oldestKey = key
			oldestOrder = entry.order
		}
	}
	if oldestKey == "" {
		return false
	}
	c.removeEntry(oldestKey)
	return true
}

func (c *ResponsesReasoningCache) enforceTotalBytesBudget(activeSessionID string) {
	for c.totalBytes > maxResponsesCacheTotalBytes {
		if c.evictOldestSession(activeSessionID) {
			continue
		}
		entry := c.entries[activeSessionID]
		if entry == nil || len(entry.items) == 0 {
			break
		}
		c.evictOldestBundle(entry)
		if len(entry.items) == 0 {
			c.removeEntry(activeSessionID)
			break
		}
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

func cloneJSONObjectWithSize(src map[string]any) (map[string]any, int) {
	if src == nil {
		return nil, 0
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return maps.Clone(src), 0
	}
	var cloned map[string]any
	if json.Unmarshal(raw, &cloned) != nil {
		return maps.Clone(src), len(raw)
	}
	return cloned, len(raw)
}

func cloneJSONObject(src map[string]any) map[string]any {
	cloned, _ := cloneJSONObjectWithSize(src)
	return cloned
}

func cloneJSONObjectSliceWithSize(src []map[string]any) ([]map[string]any, int) {
	if len(src) == 0 {
		return nil, 0
	}
	out := make([]map[string]any, len(src))
	total := 0
	for i, item := range src {
		var sz int
		out[i], sz = cloneJSONObjectWithSize(item)
		total += sz
	}
	return out, total
}

func cloneJSONObjectSlice(src []map[string]any) []map[string]any {
	out, _ := cloneJSONObjectSliceWithSize(src)
	return out
}
