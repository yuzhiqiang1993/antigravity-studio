package sse

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// ScreenedToolCall 描述一条在本地工具闸门中被截留或放行的完整工具调用。
type ScreenedToolCall struct {
	ID        string
	Name      string
	Arguments string
	Index     int
}

// ToolScreenOutcome 汇总单次流式筛选的文字回声、被拒绝的工具调用与可复用的编码器。
type ToolScreenOutcome struct {
	RejectedCalls []ScreenedToolCall
	EmittedText   string
	Encoder       codec.NeutralEncoder
}

const (
	maxGuardTextBytes           = 4 << 20
	maxGuardToolBytes           = 4 << 20
	maxGuardCalls               = 1024
	maxScreenerPendingReasoning = 8
)

type bufferedToolCall struct {
	order           int
	toolIndex       int
	choiceIdx       int
	id              string
	name            string
	args            strings.Builder
	complete        bool
	prefixReasoning []codec.NeutralChunk
}

type screenedAllowedCall struct {
	chunk           codec.NeutralChunk
	prefixReasoning []codec.NeutralChunk
}

// toolCallScreener 在上游流式转换期间缓存工具调用，直至流结束确认合法/非法组合后再决定下发或纠偏。
type toolCallScreener struct {
	offered          map[string]struct{}
	calls            map[[2]int]*bufferedToolCall
	pendingReasoning []codec.NeutralChunk
	toolBytes        int
	textOverflow     bool
	nextOrder        int
	emittedText      strings.Builder
}

func newToolCallScreener(offered map[string]struct{}) *toolCallScreener {
	if offered == nil {
		return nil
	}
	return &toolCallScreener{
		offered: offered,
		calls:   make(map[[2]int]*bufferedToolCall),
	}
}

// ObserveChunk 处理单个中立分片；返回 true 表示分片已被筛选器接管，不应立即交给编码器。
func (s *toolCallScreener) ObserveChunk(chunk codec.NeutralChunk) (bool, error) {
	if s == nil {
		return false, nil
	}
	switch chunk.Kind {
	case codec.NeutralChunkText:
		if len(chunk.Text) > maxGuardTextBytes-s.emittedText.Len() {
			s.textOverflow = true
			s.emittedText.Reset()
		} else if !s.textOverflow {
			s.emittedText.WriteString(chunk.Text)
		}
		return false, nil
	case codec.NeutralChunkReasoningState:
		if len(s.pendingReasoning) <= maxScreenerPendingReasoning {
			s.pendingReasoning = append(s.pendingReasoning, chunk)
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
				order:           s.nextOrder,
				toolIndex:       chunk.ToolIndex,
				choiceIdx:       chunk.Index,
				prefixReasoning: s.pendingReasoning,
			}
			s.pendingReasoning = nil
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
	case codec.NeutralChunkCompleted:
		// 工具可能全部被拦截，需延后到 finish() 再统一决定是否发送终止帧。
		return false, nil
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

// dropTruncatedOrDisallowed 在 MAX_TOKENS / SAFETY 受限终帧时丢弃残缺或未提供的工具调用，
// 仅保留此前已完成（IsComplete）且合法的工具，避免吞掉已完成工具或触发纠偏续发。
func (s *toolCallScreener) dropTruncatedOrDisallowed() {
	if s == nil {
		return
	}
	s.pendingReasoning = nil
	for key, entry := range s.calls {
		_, allowed := s.offered[entry.name]
		if !entry.complete || !allowed || strings.TrimSpace(entry.name) == "" {
			delete(s.calls, key)
		}
	}
}

// Resolve 在上游流正常完成时分拣合法与未提供的工具调用。
func (s *toolCallScreener) Resolve() (allowed []screenedAllowedCall, rejected []ScreenedToolCall) {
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

	var kept []screenedAllowedCall
	var disallowed []ScreenedToolCall
	nextToolIdx := make(map[int]int)
	for _, entry := range ordered {
		if strings.TrimSpace(entry.name) == "" {
			continue
		}
		if _, ok := s.offered[entry.name]; ok {
			reindexed := nextToolIdx[entry.choiceIdx]
			nextToolIdx[entry.choiceIdx] = reindexed + 1
			kept = append(kept, screenedAllowedCall{
				chunk: codec.NeutralChunk{
					Kind:       codec.NeutralChunkToolCall,
					Index:      entry.choiceIdx,
					ToolIndex:  reindexed,
					ToolID:     entry.id,
					ToolName:   entry.name,
					ArgsText:   entry.args.String(),
					IsComplete: true,
				},
				prefixReasoning: entry.prefixReasoning,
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

	// 混杂合法与非法调用时：只放行合法调用并直接结束本轮，静默丢弃非法调用；
	// 仅当全部调用均非法时才触发本地纠偏续跑。
	if len(kept) > 0 {
		return kept, nil
	}
	return nil, disallowed
}
