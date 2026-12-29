package promptcache

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"hash"
	"strings"
)

// SplitPromptParagraphs 按空行切分非空段落（保持原段落文本）。
func SplitPromptParagraphs(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var paragraphs []string
	var cur strings.Builder
	flush := func() {
		if strings.TrimSpace(cur.String()) != "" {
			paragraphs = append(paragraphs, cur.String())
		}
		cur.Reset()
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if cur.Len() > 0 {
			cur.WriteByte('\n')
		}
		cur.WriteString(line)
	}
	flush()
	return paragraphs
}

// DiffPromptParagraphs 对比前后系统提示段落，利用唯一段落锚点切分差异区间，避免中间大段规则被重复输出。
func DiffPromptParagraphs(base, current []string) (removed, added []string) {
	start := 0
	for start < len(base) && start < len(current) && base[start] == current[start] {
		start++
	}
	end := 0
	for end < len(base)-start && end < len(current)-start &&
		base[len(base)-1-end] == current[len(current)-1-end] {
		end++
	}
	baseEnd := len(base) - end
	currentEnd := len(current) - end
	if start >= baseEnd && start >= currentEnd {
		return nil, nil
	}

	oldPos := uniqueParagraphPositions(base, start, baseEnd)
	newPos := uniqueParagraphPositions(current, start, currentEnd)

	var matches []promptAnchor
	for i := start; i < baseEnd; i++ {
		p := base[i]
		oi, okOld := oldPos[p]
		ni, okNew := newPos[p]
		if okOld && okNew && oi >= 0 && ni >= 0 {
			matches = append(matches, promptAnchor{oldIndex: oi, newIndex: ni})
		}
	}

	oldStart := start
	newStart := start
	for _, m := range longestIncreasingAnchors(matches) {
		removed = append(removed, base[oldStart:m.oldIndex]...)
		added = append(added, current[newStart:m.newIndex]...)
		oldStart = m.oldIndex + 1
		newStart = m.newIndex + 1
	}
	removed = append(removed, base[oldStart:baseEnd]...)
	added = append(added, current[newStart:currentEnd]...)
	return removed, added
}

type promptAnchor struct {
	oldIndex int
	newIndex int
}

// longestIncreasingAnchors 对按 oldIndex 递增的唯一锚点按 newIndex 求最长严格递增子序列，
// 防止单个段落移动到首尾时破坏中间所有未改段落的稳定锚点。
func longestIncreasingAnchors(matches []promptAnchor) []promptAnchor {
	n := len(matches)
	if n == 0 {
		return nil
	}
	tails := make([]int, 0, n)
	prev := make([]int, n)
	for i, m := range matches {
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if matches[tails[mid]].newIndex < m.newIndex {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			prev[i] = tails[lo-1]
		} else {
			prev[i] = -1
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	anchors := make([]promptAnchor, len(tails))
	for k, idx := len(tails)-1, tails[len(tails)-1]; k >= 0; k-- {
		anchors[k] = matches[idx]
		idx = prev[idx]
	}
	return anchors
}

func uniqueParagraphPositions(paragraphs []string, start, end int) map[string]int {
	positions := make(map[string]int, end-start)
	for i := start; i < end; i++ {
		p := paragraphs[i]
		if _, exists := positions[p]; exists {
			positions[p] = -1
		} else {
			positions[p] = i
		}
	}
	return positions
}

// FormatInstructionDelta 生成系统提示段落增量更新消息。
func FormatInstructionDelta(removed, added []string) string {
	if len(removed) == 0 && len(added) == 0 {
		return ""
	}
	var parts []string
	parts = append(parts, "System instructions update from the host application. It supersedes the earlier instructions it changes.")
	if len(removed) > 0 {
		parts = append(parts, "These paragraphs of the system instructions no longer apply:")
		parts = append(parts, removed...)
	}
	if len(added) > 0 {
		if len(removed) > 0 {
			parts = append(parts, "They are replaced by:")
		} else {
			parts = append(parts, "Additional system instructions:")
		}
		parts = append(parts, added...)
	}
	return strings.Join(parts, "\n\n")
}

// FormatToolAvailabilityDelta 生成当前轮次禁用工具声明文本。
func FormatToolAvailabilityDelta(unavailable []string) string {
	if len(unavailable) == 0 {
		return "Tool availability update from the host application. This replaces the previous availability notice. The previous list of unavailable tools no longer applies."
	}
	return fmt.Sprintf(
		"Tool availability update from the host application. This replaces the previous availability notice. These tools are not available at this step; do not call them: %s.",
		strings.Join(unavailable, ", "),
	)
}

var emptyPrefixHash = sha256.Sum256([]byte("prompt-prefix-v2"))

type messagePrefixHasher struct {
	messages          []codec.NeutralMessage
	normalizeToolJSON bool
	hashes            [][32]byte
}

func newMessagePrefixHasher(messages []codec.NeutralMessage, normalizeToolJSON bool) *messagePrefixHasher {
	hashes := make([][32]byte, 1, len(messages)+1)
	hashes[0] = emptyPrefixHash
	return &messagePrefixHasher{messages: messages, normalizeToolJSON: normalizeToolJSON, hashes: hashes}
}

func (h *messagePrefixHasher) at(prefixLen int) [32]byte {
	if prefixLen < 0 {
		prefixLen = 0
	}
	if prefixLen > len(h.messages) {
		prefixLen = len(h.messages)
	}
	for len(h.hashes) <= prefixLen {
		idx := len(h.hashes) - 1
		msgDigest := hashNeutralMessage(h.messages[idx], h.normalizeToolJSON)
		var buf [64]byte
		copy(buf[:32], h.hashes[idx][:])
		copy(buf[32:], msgDigest[:])
		h.hashes = append(h.hashes, sha256.Sum256(buf[:]))
	}
	return h.hashes[prefixLen]
}

func hashNeutralMessage(msg codec.NeutralMessage, normalizeToolJSON bool) [32]byte {
	h := sha256.New()
	writeLenString(h, string(msg.Role))
	writeLenString(h, msg.ToolCallID)
	writeLenString(h, msg.Name)
	for _, block := range msg.Contents {
		// 跳过不可移植的思考块，避免宿主后续省略思考文本或签名导致前缀缓存失效。
		if block.Kind == codec.NeutralContentThinking {
			continue
		}
		writeLenString(h, string(block.Kind))
		switch block.Kind {
		case codec.NeutralContentText:
			writeLenString(h, block.Text)
		case codec.NeutralContentImage:
			writeLenString(h, block.MimeType)
			writeUint64(h, uint64(len(block.Data)))
			imgHash := sha256.New()
			writeStringBytes(imgHash, block.Data)
			_, _ = h.Write(imgHash.Sum(nil))
		case codec.NeutralContentToolCall:
			args := block.Arguments
			if normalizeToolJSON {
				args = codec.CanonicalJSONString(args)
			}
			writeLenString(h, block.ToolCallID)
			writeLenString(h, block.ToolName)
			writeLenString(h, args)
		case codec.NeutralContentToolResult:
			text := block.Text
			if normalizeToolJSON {
				text = codec.CanonicalJSONString(text)
			}
			writeLenString(h, block.ToolCallID)
			writeLenString(h, block.ToolName)
			writeLenString(h, text)
		default:
			writeLenString(h, block.Text)
			writeLenString(h, block.MimeType)
			writeLenString(h, block.ToolCallID)
			writeLenString(h, block.ToolName)
			writeLenString(h, block.Arguments)
		}
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func writeUint64(h hash.Hash, v uint64) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	_, _ = h.Write(buf[:])
}

func writeLenString(h hash.Hash, s string) {
	writeUint64(h, uint64(len(s)))
	writeStringBytes(h, s)
}

func writeStringBytes(h hash.Hash, s string) {
	var buf [4096]byte
	for len(s) > 0 {
		n := copy(buf[:], s)
		_, _ = h.Write(buf[:n])
		s = s[n:]
	}
}
