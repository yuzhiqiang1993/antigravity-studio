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
	DroppedCount  int
	EmittedText   string
	Encoder       codec.NeutralEncoder
}

const (
	maxGuardTextBytes = 4 << 20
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
}

// toolCallScreener 在上游流式转换期间缓存工具调用，直至流结束确认合法/非法组合后再决定下发或纠偏。
type toolCallScreener struct {
	offered      map[string]struct{}
	calls        map[[2]int]*bufferedToolCall
	toolBytes    int
	textOverflow bool
	nextOrder    int
	emittedText  strings.Builder
	dropped      int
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
		delta := len(chunk.ArgsText)
		if chunk.ToolID != "" {
			delta += len(chunk.ToolID) - len(entry.id)
		}
		if chunk.ToolName != "" {
			delta += len(chunk.ToolName) - len(entry.name)
		}
		if delta > maxGuardToolBytes-s.toolBytes {
			return true, fmt.Errorf("流式工具调用累计超过 %d 字节", maxGuardToolBytes)
		}
		s.toolBytes += delta
		if chunk.ToolID != "" {
			entry.id = chunk.ToolID
		}
		if chunk.ToolName != "" {
			entry.name = chunk.ToolName
		}
		if chunk.ArgsText != "" {
			entry.args.WriteString(chunk.ArgsText)
		}
		return true, nil
	case codec.NeutralChunkCompleted:
		// 工具可能全部被拦截，需延后到 finish() 再统一决定是否发送终止帧。
		return false, nil
	default:
		return false, nil
	}
}

// Resolve 在上游流正常完成时分拣合法与未提供的工具调用。
func (s *toolCallScreener) Resolve() (allowed []codec.NeutralChunk, rejected []ScreenedToolCall, dropped int) {
	if s == nil || len(s.calls) == 0 {
		return nil, nil, 0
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
	for _, entry := range ordered {
		if _, ok := s.offered[entry.name]; ok {
			kept = append(kept, codec.NeutralChunk{
				Kind:       codec.NeutralChunkToolCall,
				Index:      entry.choiceIdx,
				ToolIndex:  entry.toolIndex,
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

	// 混杂合法与非法调用时：只放行合法调用并直接结束本轮，静默丢弃非法调用；
	// 仅当全部调用均非法时才触发本地纠偏续跑。
	if len(kept) > 0 {
		s.dropped += len(disallowed)
		return kept, nil, len(disallowed)
	}
	return nil, disallowed, 0
}
