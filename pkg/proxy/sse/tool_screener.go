package sse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// ScreenedToolCall 描述一条在本地工具闸门中被截留或放行的完整工具调用。
type ScreenedToolCall struct {
	ID        string
	Name      string
	Arguments string
	Index     int
}

// ToolScreenOutcome 仅在本轮业务内容尚未交付时提供纠偏上下文。
type ToolScreenOutcome struct {
	RejectedCalls []ScreenedToolCall
	DraftText     string
	Encoder       codec.NeutralEncoder
}

const (
	maxGuardTextBytes = 8 << 10
	maxGuardToolBytes = 4 << 20
	maxGuardCalls     = 1024
)

type bufferedToolCall struct {
	order     int
	toolIndex int
	choiceIdx int
	id        string
	name      string
	args      strings.Builder
	complete  bool
}

// toolCallScreener 在上游流式转换期间缓存工具调用，直至流结束确认合法/非法组合后再决定下发或纠偏。
type toolCallScreener struct {
	offered       map[string]struct{}
	calls         map[[2]int]*bufferedToolCall
	toolBytes     int
	nextOrder     int
	finishReasons map[int]*string
	usage         *codec.NeutralUsage
	restricted    bool
}

func newToolCallScreener(offered map[string]struct{}) *toolCallScreener {
	if offered == nil {
		return nil
	}
	return &toolCallScreener{
		offered:       offered,
		calls:         make(map[[2]int]*bufferedToolCall),
		finishReasons: make(map[int]*string),
	}
}

// ObserveChunk 处理单个中立分片；返回 true 表示分片已被筛选器接管，不应立即交给编码器。
func (s *toolCallScreener) ObserveChunk(chunk codec.NeutralChunk) (bool, error) {
	if s == nil {
		return false, nil
	}
	switch chunk.Kind {
	case codec.NeutralChunkCompleted:
		s.usage = s.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			if len(s.finishReasons) >= maxGuardCalls && s.finishReasons[chunk.Index] == nil {
				return true, fmt.Errorf("流式候选超过 %d 个", maxGuardCalls)
			}
			if !codec.IsRestrictedFinishReason(s.finishReasons[chunk.Index]) {
				finish := codec.NeutralFinishReason(chunk.FinishReason)
				s.finishReasons[chunk.Index] = &finish
				s.restricted = s.restricted || codec.IsRestrictedFinishReason(&finish)
			}
		}
		return true, nil
	case codec.NeutralChunkToolCall:
		key := [2]int{chunk.Index, chunk.ToolIndex}
		entry, ok := s.calls[key]
		if !ok {
			if len(s.calls) >= maxGuardCalls {
				return true, fmt.Errorf("流式工具调用超过 %d 个", maxGuardCalls)
			}
			s.nextOrder++
			entry = &bufferedToolCall{
				order:     s.nextOrder,
				toolIndex: chunk.ToolIndex,
				choiceIdx: chunk.Index,
			}
			s.calls[key] = entry
		}
		nextName := mergeScreenedToolName(entry.name, chunk.ToolName, chunk.IsComplete)
		delta := len(chunk.ArgsText) + (len(nextName) - len(entry.name))
		if chunk.ToolID != "" {
			delta += len(chunk.ToolID) - len(entry.id)
		}
		if delta > maxGuardToolBytes-s.toolBytes {
			return true, fmt.Errorf("流式工具调用累计超过 %d 字节", maxGuardToolBytes)
		}
		s.toolBytes += delta
		if chunk.ToolID != "" {
			entry.id = chunk.ToolID
		}
		entry.name = nextName
		if chunk.ArgsText != "" {
			entry.args.WriteString(chunk.ArgsText)
		}
		if chunk.IsComplete {
			entry.complete = true
		}
		return true, nil
	default:
		return false, nil
	}
}

func mergeScreenedToolName(existing, incoming string, complete bool) string {
	if incoming == "" {
		return existing
	}
	if existing == "" || incoming == existing {
		return incoming
	}
	if complete || strings.HasPrefix(incoming, existing) {
		return incoming
	}
	return existing + incoming
}

// 工具确认后再按候选发出结束原因。用量属于整轮，续发时使用累计值。
func (s *toolCallScreener) finishChunks(accumulated func() *codec.NeutralUsage) []codec.NeutralChunk {
	usage := s.usage
	if accumulated != nil {
		if total := accumulated(); total != nil {
			usage = total
		}
	}
	var chunks []codec.NeutralChunk
	for _, index := range slices.Sorted(maps.Keys(s.finishReasons)) {
		chunks = append(chunks, codec.NeutralChunk{Kind: codec.NeutralChunkCompleted, Index: index, FinishReason: s.finishReasons[index], Usage: usage})
	}
	if len(chunks) == 0 && usage != nil {
		chunks = append(chunks, codec.NeutralChunk{Kind: codec.NeutralChunkCompleted, Usage: usage})
	}
	return chunks
}

// Resolve 在上游流正常完成时分拣合法与未提供的工具调用。
func (s *toolCallScreener) Resolve() (allowed []codec.NeutralChunk, rejected []ScreenedToolCall) {
	if s == nil || len(s.calls) == 0 {
		return nil, nil
	}
	ordered := make([]*bufferedToolCall, 0, len(s.calls))
	for _, entry := range s.calls {
		ordered = append(ordered, entry)
	}
	slices.SortFunc(ordered, func(a, b *bufferedToolCall) int {
		if a.order != b.order {
			return a.order - b.order
		}
		return a.toolIndex - b.toolIndex
	})

	var kept []codec.NeutralChunk
	var disallowed []ScreenedToolCall
	nextToolIdx := make(map[int]int)
	for _, entry := range ordered {
		if strings.TrimSpace(entry.name) == "" || (!entry.complete && codec.IsRestrictedFinishReason(s.finishReasons[entry.choiceIdx])) {
			continue
		}
		if _, ok := s.offered[entry.name]; ok {
			reindexed := nextToolIdx[entry.choiceIdx]
			nextToolIdx[entry.choiceIdx] = reindexed + 1
			kept = append(kept, codec.NeutralChunk{
				Kind:       codec.NeutralChunkToolCall,
				Index:      entry.choiceIdx,
				ToolIndex:  reindexed,
				ToolID:     entry.id,
				ToolName:   entry.name,
				ArgsText:   entry.args.String(),
				IsComplete: true,
			})
			continue
		}
		disallowed = append(disallowed, ScreenedToolCall{
			ID:        entry.id,
			Name:      entry.name,
			Arguments: entry.args.String(),
			Index:     entry.toolIndex,
		})
	}

	// 存在受限候选或已放行调用时，不能以另一轮请求替换本轮响应。
	if s.restricted || len(kept) > 0 {
		return kept, nil
	}
	return nil, disallowed
}

// NormalizeUpstreamEvent 补齐 Anthropic 与 Responses 仅在 SSE event 字段声明的事件类型。
func NormalizeUpstreamEvent(providerProtocol, event string, payloadBytes []byte) []byte {
	if providerProtocol == model.ProtocolOpenAIResponses || providerProtocol == model.ProtocolAnthropicMessages {
		if (event == "" || event == "message") && !bytes.Contains(payloadBytes, []byte(`"error"`)) {
			return payloadBytes
		}
		var root map[string]json.RawMessage
		if json.Unmarshal(payloadBytes, &root) == nil && root != nil {
			hasType := hasNonNullJSONField(root, "type")
			hasError := hasNonNullJSONField(root, "error")
			// 显式非 null type 不覆盖；非 null 错误负载优先于 event 中的完成标记。
			if !hasType && (hasError || (event != "" && event != "message")) {
				if hasError {
					event = "error"
				}
				root["type"], _ = json.Marshal(event)
				payloadBytes, _ = json.Marshal(root)
			}
		}
	}
	return payloadBytes
}

func hasNonNullJSONField(root map[string]json.RawMessage, key string) bool {
	raw, ok := root[key]
	if !ok {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}
