package codec

import (
	"fmt"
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

	type anchor struct {
		oldIndex   int
		newIndex   int
		nextLowest int
	}
	var matches []anchor
	for i := start; i < baseEnd; i++ {
		p := base[i]
		oi, okOld := oldPos[p]
		ni, okNew := newPos[p]
		if okOld && okNew && oi >= 0 && ni >= 0 {
			matches = append(matches, anchor{oldIndex: oi, newIndex: ni})
		}
	}

	nextLowest := currentEnd
	for i := len(matches) - 1; i >= 0; i-- {
		matches[i].nextLowest = nextLowest
		if matches[i].newIndex < nextLowest {
			nextLowest = matches[i].newIndex
		}
	}

	oldStart := start
	newStart := start
	prevHighest := start - 1
	for _, m := range matches {
		inOrder := m.newIndex > prevHighest && m.newIndex < m.nextLowest
		if m.newIndex > prevHighest {
			prevHighest = m.newIndex
		}
		if !inOrder {
			continue
		}
		removed = append(removed, base[oldStart:m.oldIndex]...)
		added = append(added, current[newStart:m.newIndex]...)
		oldStart = m.oldIndex + 1
		newStart = m.newIndex + 1
	}
	removed = append(removed, base[oldStart:baseEnd]...)
	added = append(added, current[newStart:currentEnd]...)
	return removed, added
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
