package codec

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"sort"
	"sync"
)

const (
	maxSessionIDBytes        = 512
	maxHistoryToolFieldBytes = 512
	maxHistoryTools          = 128
	maxHistoryReceipts       = 128
	maxHistorySessions       = 1024
)

// HistoryReplayReceipt 记录单轮推理与工具调用的来源摘要。
type HistoryReplayReceipt struct{ digest [32]byte }

type historyReplayTool struct{ id, name string }

// HistoryReplayObserver 聚合单个响应中的推理文本和工具调用用于生成来源回执。
type HistoryReplayObserver struct {
	reasoning    hash.Hash
	tools        map[int]historyReplayTool
	disabled     bool
	hasReasoning bool
}

// NewHistoryReplayObserver 创建历史回放观测器。
func NewHistoryReplayObserver() *HistoryReplayObserver {
	return &HistoryReplayObserver{reasoning: sha256.New(), tools: make(map[int]historyReplayTool)}
}

func (o *HistoryReplayObserver) Observe(chunk NeutralChunk) {
	if o.disabled {
		return
	}
	switch chunk.Kind {
	case NeutralChunkReasoning:
		o.hasReasoning = o.hasReasoning || chunk.Text != ""
		_, _ = o.reasoning.Write([]byte(chunk.Text))
	case NeutralChunkToolCall:
		tool := o.tools[chunk.ToolIndex]
		if chunk.ToolID != "" {
			tool.id = chunk.ToolID
		}
		if chunk.ToolName != "" {
			tool.name = chunk.ToolName
		}
		if len(tool.id) > maxHistoryToolFieldBytes || len(tool.name) > maxHistoryToolFieldBytes || (len(o.tools) >= maxHistoryTools && o.tools[chunk.ToolIndex] == (historyReplayTool{})) {
			o.disabled = true
			return
		}
		o.tools[chunk.ToolIndex] = tool
	}
}

func (o *HistoryReplayObserver) Receipt() *HistoryReplayReceipt {
	if o.disabled || len(o.tools) == 0 || !o.hasReasoning {
		return nil
	}
	tools := make([]historyReplayTool, 0, len(o.tools))
	for _, tool := range o.tools {
		if tool.id == "" || tool.name == "" {
			return nil
		}
		tools = append(tools, tool)
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].id < tools[j].id })
	digest := sha256.New()
	_, _ = digest.Write(o.reasoning.Sum(nil))
	for i, tool := range tools {
		if i > 0 && tools[i-1].id == tool.id {
			return nil
		}
		for _, value := range []string{tool.id, tool.name} {
			var size [8]byte
			binary.BigEndian.PutUint64(size[:], uint64(len(value)))
			_, _ = digest.Write(size[:])
			_, _ = digest.Write([]byte(value))
		}
	}
	var receipt HistoryReplayReceipt
	copy(receipt.digest[:], digest.Sum(nil))
	return &receipt
}

type historyReplayEntry struct {
	scope    [32]byte
	receipts []HistoryReplayReceipt
	order    uint64
}

// HistoryReplayCache 仅保存来源摘要，不持久化思考正文；无会话身份或来源不匹配时不允许回放。
type HistoryReplayCache struct {
	mu         sync.Mutex
	entries    map[string]historyReplayEntry
	order      uint64
	generation uint64
	gates      map[string]*historyReplayGate
}

func (c *HistoryReplayCache) Store(sessionID string, scope [32]byte, receipt *HistoryReplayReceipt, generation ...uint64) {
	if sessionID == "" || len(sessionID) > maxSessionIDBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(generation) > 0 && generation[0] != c.generation {
		return
	}
	if receipt == nil {
		delete(c.entries, sessionID)
		return
	}
	if c.entries == nil {
		c.entries = make(map[string]historyReplayEntry)
	}
	if _, exists := c.entries[sessionID]; !exists && len(c.entries) >= maxHistorySessions {
		var oldest string
		var order uint64 = ^uint64(0)
		for key, entry := range c.entries {
			if entry.order < order {
				oldest, order = key, entry.order
			}
		}
		delete(c.entries, oldest)
	}
	c.order++
	entry := c.entries[sessionID]
	if entry.scope != scope {
		entry.receipts = nil
	}
	entry.scope, entry.order = scope, c.order
	if len(entry.receipts) >= maxHistoryReceipts {
		entry.receipts = nil
	}
	entry.receipts = append(entry.receipts, *receipt)
	c.entries[sessionID] = entry
}

type historyReplayGate struct {
	token chan struct{}
	users int
}

// Acquire 同一会话的续请求等待上一响应完成提交，避免客户端收到终止帧后抢先读取回执。
func (c *HistoryReplayCache) Acquire(ctx context.Context, sessionID string) (func(), uint64, error) {
	if sessionID == "" || len(sessionID) > maxSessionIDBytes {
		return func() {}, 0, nil
	}
	c.mu.Lock()
	if c.gates == nil {
		c.gates = make(map[string]*historyReplayGate)
	}
	gate := c.gates[sessionID]
	if gate == nil {
		if len(c.gates) >= maxHistorySessions {
			c.mu.Unlock()
			return nil, 0, fmt.Errorf("同时进行的会话过多，无法安全续接工具轮次")
		}
		gate = &historyReplayGate{token: make(chan struct{}, 1)}
		c.gates[sessionID] = gate
	}
	gate.users++
	c.mu.Unlock()
	leave := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		gate.users--
		if gate.users == 0 {
			delete(c.gates, sessionID)
		}
	}
	select {
	case gate.token <- struct{}{}:
		c.mu.Lock()
		generation := c.generation
		c.mu.Unlock()
		return func() { <-gate.token; leave() }, generation, nil
	case <-ctx.Done():
		leave()
		return nil, 0, ctx.Err()
	}
}

func (c *HistoryReplayCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
	c.generation++
}

func (c *HistoryReplayCache) Allow(req *NeutralRequest, sessionID string, scope [32]byte) {
	c.mu.Lock()
	entry, ok := c.entries[sessionID]
	if ok && entry.scope != scope {
		delete(c.entries, sessionID)
		ok = false
	}
	c.mu.Unlock()
	if !ok || len(req.Messages) == 0 {
		return
	}
	end := len(req.Messages) - 1
	if req.Messages[end].Role != NeutralRoleTool {
		c.Store(sessionID, scope, nil)
		return
	}
	for end >= 0 && req.Messages[end].Role == NeutralRoleTool {
		results := make(map[string]bool)
		for end >= 0 && req.Messages[end].Role == NeutralRoleTool {
			for _, block := range req.Messages[end].Contents {
				if block.Kind == NeutralContentToolResult {
					if results[block.ToolCallID] {
						return
					}
					results[block.ToolCallID] = true
				}
			}
			end--
		}
		if len(results) == 0 || end < 0 || req.Messages[end].Role != NeutralRoleAssistant {
			return
		}
		start := end
		for start > 0 && req.Messages[start-1].Role == NeutralRoleAssistant {
			start--
		}
		observer := NewHistoryReplayObserver()
		index := 0
		for _, message := range req.Messages[start : end+1] {
			for _, block := range message.Contents {
				switch block.Kind {
				case NeutralContentThinking:
					observer.Observe(NeutralChunk{Kind: NeutralChunkReasoning, Text: block.Text})
				case NeutralContentToolCall:
					if !results[block.ToolCallID] {
						return
					}
					delete(results, block.ToolCallID)
					observer.Observe(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: index, ToolID: block.ToolCallID, ToolName: block.ToolName})
					index++
				}
			}
		}
		receipt := observer.Receipt()
		if len(results) != 0 || receipt == nil {
			return
		}
		known := false
		for _, saved := range entry.receipts {
			known = known || saved == *receipt
		}
		if !known {
			return
		}
		for i := start; i <= end; i++ {
			for j := range req.Messages[i].Contents {
				if req.Messages[i].Contents[j].Kind == NeutralContentThinking {
					req.Messages[i].Contents[j].replayable = true
				}
			}
		}
		end = start - 1
	}
}
