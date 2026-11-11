package proxy

import (
	"regexp"
	"strconv"
	"strings"
)

// ContextCompressionState 与 CMP ContextCompressionState 对齐的上下文压缩/辅助请求状态。
type ContextCompressionState string

const (
	CompressionStateNone               ContextCompressionState = "none"
	CompressionStateCompressed         ContextCompressionState = "compressed"
	CompressionStateCompressionTask    ContextCompressionState = "compression_task"
	CompressionStateTitleGeneration    ContextCompressionState = "title_generation"
	CompressionStateTerminalClassifier ContextCompressionState = "terminal_classifier"
	CompressionStateWebSearch          ContextCompressionState = "web_search"
)

const maxCompressionScanChars = 16384

var (
	// 与 CMP ContextCompressionDetector 对齐的请求前缀正则。
	agentRequestRegex      = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["']agent/`)
	checkpointRequestRegex = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["']checkpoint[/"']`)
	chatPrefixRegex        = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["']chat/`)
	searchPrefixRegex      = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["']search[/"']`)
	checkpointIndexRegex   = regexp.MustCompile(`(?i)["'](?:checkpointIndex|checkpoint_index)["']\s*:\s*(\d+)`)
)

// DetectContextCompressionState 识别请求是否属于宿主后台的上下文压缩/辅助任务，或携带已压缩的上下文摘要。
//
// 对齐 CMP 的核心规则：
//  1. `requestId: agent/...` 是主交互请求，绝不被正文中的后台提示词误判为辅助任务；若包含 `<CONTEXT_SUMMARY>` 则标记为 `compressed`；
//  2. `chat/...` + 终端等待分类器指令 → TERMINAL_CLASSIFIER；
//  3. `search/...` / `chat/...` / `checkpoint/...` + 搜索引擎指令 → WEB_SEARCH；
//  4. `checkpoint/...` + 标题生成指令 → TITLE_GENERATION；
//  5. 其余 `checkpoint/...` → COMPRESSION_TASK；
//  6. 其他请求若携带 `<CONTEXT_SUMMARY>` 摘要块 → COMPRESSED。
func DetectContextCompressionState(rawBody []byte) ContextCompressionState {
	if len(rawBody) == 0 {
		return CompressionStateNone
	}

	snippetLen := len(rawBody)
	if snippetLen > maxCompressionScanChars {
		snippetLen = maxCompressionScanChars
	}
	snippet := string(rawBody[:snippetLen])

	// 主交互请求铁律：agent/... 永远视为正常对话（若携带压缩摘要则记为 compressed，仍不属于辅助任务）。
	if agentRequestRegex.MatchString(snippet) {
		if hasCompressedContextSummary(rawBody) {
			return CompressionStateCompressed
		}
		return CompressionStateNone
	}

	if isTerminalClassifierRequest(snippet) {
		return CompressionStateTerminalClassifier
	}
	if isWebSearchRequest(snippet) {
		return CompressionStateWebSearch
	}
	if isTitleGenerationRequest(snippet) {
		return CompressionStateTitleGeneration
	}
	if checkpointRequestRegex.MatchString(snippet) {
		return CompressionStateCompressionTask
	}
	if hasCompressedContextSummary(rawBody) {
		return CompressionStateCompressed
	}
	return CompressionStateNone
}

// ExtractCheckpointIndex 提取请求中携带的上下文压缩检查点序号（存在时返回 >= 0 指针）。
func ExtractCheckpointIndex(rawBody []byte) *int {
	if len(rawBody) == 0 {
		return nil
	}
	snippetLen := len(rawBody)
	if snippetLen > maxCompressionScanChars*4 {
		snippetLen = maxCompressionScanChars * 4
	}
	if m := checkpointIndexRegex.FindSubmatch(rawBody[:snippetLen]); len(m) >= 2 {
		if idx, err := strconv.Atoi(string(m[1])); err == nil && idx >= 0 {
			return &idx
		}
	}
	count := strings.Count(string(rawBody), "<CONTEXT_SUMMARY>")
	if count > 0 {
		return &count
	}
	return nil
}

func hasCompressedContextSummary(rawBody []byte) bool {
	if len(rawBody) == 0 {
		return false
	}
	const scanLimit = 65536
	haystack := rawBody
	if len(haystack) > scanLimit {
		haystack = haystack[:scanLimit]
	}
	s := string(haystack)
	return strings.Contains(s, "<CONTEXT_SUMMARY>") && strings.Contains(s, "</CONTEXT_SUMMARY>")
}

// IsAuxiliaryTask 判定该状态是否属于账号池意义上的辅助任务。
// 与 CMP OfficialPassthroughPreflight 一致：标题生成、联网搜索、终端分类器、
// 上下文压缩任务都属于后台辅助请求，不得占用新的粘性会话账号。
func IsAuxiliaryTask(state ContextCompressionState) bool {
	switch state {
	case CompressionStateTitleGeneration,
		CompressionStateWebSearch,
		CompressionStateTerminalClassifier,
		CompressionStateCompressionTask:
		return true
	default:
		return false
	}
}

func isTerminalClassifierRequest(snippet string) bool {
	if !chatPrefixRegex.MatchString(snippet) {
		return false
	}
	return containsInSystemInstructionOrWhole(
		snippet,
		"actively waiting for the user to type something into stdin",
	)
}

func isTitleGenerationRequest(snippet string) bool {
	if !checkpointRequestRegex.MatchString(snippet) {
		return false
	}
	return containsInSystemInstructionOrWhole(snippet, "conversation title generator")
}

func isWebSearchRequest(snippet string) bool {
	hasPrefix := searchPrefixRegex.MatchString(snippet) ||
		chatPrefixRegex.MatchString(snippet) ||
		checkpointRequestRegex.MatchString(snippet)
	if !hasPrefix {
		return false
	}
	return containsInSystemInstructionOrWhole(snippet, "search engine bot")
}

// containsInSystemInstructionOrWhole 优先在 systemInstruction 后 1024 字符内查找，
// 找不到时回退到全文查找（对齐 CMP）。
func containsInSystemInstructionOrWhole(snippet, needle string) bool {
	lowerNeedle := strings.ToLower(needle)
	lowerSnippet := strings.ToLower(snippet)

	if idx := strings.Index(lowerSnippet, "systeminstruction"); idx != -1 {
		end := idx + 1024
		if end > len(lowerSnippet) {
			end = len(lowerSnippet)
		}
		if strings.Contains(lowerSnippet[idx:end], lowerNeedle) {
			return true
		}
	}
	return strings.Contains(lowerSnippet, lowerNeedle)
}
