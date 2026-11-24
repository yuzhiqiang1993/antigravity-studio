package proxy

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var v1InternalRegex = regexp.MustCompile(`^/v1internal/[a-zA-Z0-9_-]+/(.*)$`)

// NormalizeProxyPath 规范化清洗请求路径，剥离补齐与内部哈希前缀
func NormalizeProxyPath(path string) string {
	normalized := path

	// 1. 剥离废弃补白 /dummy_path_padding
	if idx := strings.Index(normalized, "/dummy_path_padding"); idx >= 0 {
		after := normalized[idx+len("/dummy_path_padding"):]
		if after == "" {
			normalized = "/"
		} else {
			normalized = after
		}
	}

	// 2. 剥离内部动态哈希 ^/v1internal/[hash]/(.*) -> /$1
	if rest, ok := strings.CutPrefix(normalized, "/v1internal/"); ok {
		matches := v1InternalRegex.FindStringSubmatch(normalized)
		if len(matches) == 2 {
			normalized = "/" + matches[1]
		} else if slashIdx := strings.Index(rest, "/"); slashIdx >= 0 {
			normalized = rest[slashIdx:]
		} else {
			normalized = "/"
		}
	}

	if normalized == "" {
		return "/"
	}
	return normalized
}

var backgroundNonAgentRequestRegex = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["'](?:agent_monitoring|checkpoint|web_search|search)(?:[/"'])`)

func isBackgroundNonAgentRequest(rawBody []byte) bool {
	if len(rawBody) == 0 {
		return false
	}
	if backgroundNonAgentRequestRegex.Match(rawBody[:min(len(rawBody), 16384)]) {
		return true
	}
	if len(rawBody) > 16384 {
		tailStart := max(16384, len(rawBody)-4096)
		if backgroundNonAgentRequestRegex.Match(rawBody[tailStart:]) {
			return true
		}
	}
	return false
}

// DetectIsSubagent 判定请求是否属于子代理（Subagent）会话。
//
// 判定优先级：
// 1. 请求头显式声明：X-Is-Subagent / X-Antigravity-Subagent / X-Subagent 等；
// 2. 请求体 JSON 特征字段：is_subagent / isSubagent / subagent；
// 3. 排除非对话后台请求（agent_monitoring / checkpoint / search），防止审查/摘要正文命中提示词特征误判；
// 4. 官方 Antigravity 子代理提示词特异性指令特征（比落库早 8-33 秒）：
//   - "reply to your parent"
//   - "Message from Parent Agent"
//   - "You are a specialized agent" / "You are a specialized"
//   - "pipeline coordinator"
//   - 同时包含 "**Task**:" 与 "**Additional Context**:"
func hasSessionSubagentChildrenDir(sessionID string) bool {
	cleanID := strings.TrimSpace(sessionID)
	if cleanID == "" || strings.ContainsAny(cleanID, `/\`) || strings.Contains(cleanID, "..") {
		return false
	}
	roots := make([]string, 0, 4)
	if shared := strings.TrimSpace(store.NewAppDataPaths().SharedRuntimeDir()); shared != "" {
		roots = append(roots, filepath.Join(shared, "brain"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, rel := range []string{
			".gemini/antigravity/brain",
			".gemini/antigravity-ide/brain",
			".gemini/antigravity-cli/brain",
			".antigravity/brain",
		} {
			candidate := filepath.Join(home, rel)
			if !slices.Contains(roots, candidate) {
				roots = append(roots, candidate)
			}
		}
	}
	for _, brainDir := range roots {
		sysDir := filepath.Join(brainDir, cleanID, ".system_generated")
		for _, childDir := range []string{"subagents", "swarm"} {
			if fi, statErr := os.Stat(filepath.Join(sysDir, childDir)); statErr == nil && fi.IsDir() {
				return true
			}
		}
	}
	return false
}

// 5. 宿主本地目录 / 数据库探测（subagents/ 目录、messages/ 首条消息、conversation_summaries.db）。
func DetectIsSubagent(r *http.Request, sessionID string, bodyBytes []byte) bool {
	// 1. 请求头
	if r != nil {
		headers := []string{"X-Is-Subagent", "X-Antigravity-Subagent", "X-Subagent"}
		for _, h := range headers {
			if v := strings.ToLower(strings.TrimSpace(r.Header.Get(h))); v == "true" || v == "1" {
				return true
			}
		}
	}

	var lower string
	if len(bodyBytes) > 0 {
		maxLen := min(len(bodyBytes), 16384)
		lower = strings.ToLower(string(bodyBytes[:maxLen]))

		// 显式 JSON 字段声明
		if strings.Contains(lower, `"is_subagent":true`) ||
			strings.Contains(lower, `"is_subagent": true`) ||
			strings.Contains(lower, `"issubagent":true`) ||
			strings.Contains(lower, `"issubagent": true`) ||
			strings.Contains(lower, `"subagent":true`) ||
			strings.Contains(lower, `"subagent": true`) {
			return true
		}

		// 宿主后台安全监控（agent_monitoring）、上下文压缩（checkpoint）与联网搜索（web_search/search）
		// 可能在被审查/压缩的正文里携带子代理对话片段，绝不能因此误判为子代理会话。
		if isBackgroundNonAgentRequest(bodyBytes) {
			return false
		}
	}

	// 2. 权威父子关系链路优先：确认归属某父会话则必然是子代理；
	//    若无任何父级且名下已有 subagents/swarm 目录，说明自身是宿主父/协调会话，直接返回 false 防止后续历史文本误命中。
	cleanID := strings.TrimSpace(sessionID)
	if cleanID != "" {
		if resolveGlobalParentSession(cleanID) != "" {
			return true
		}
		if hasSessionSubagentChildrenDir(cleanID) {
			return false
		}
	}

	// 3. 请求体 Prompt 特征（仅在非压缩摘要历史内判定，防止主会话上下文压缩后携带过往子代理关键词被误判）
	if lower != "" && !strings.Contains(lower, "<context_summary>") {
		// 官方子代理系统提示词核心特征
		if strings.Contains(lower, "reply to your parent") ||
			strings.Contains(lower, "message from parent agent") ||
			strings.Contains(lower, "you are a specialized") ||
			strings.Contains(lower, "you are an agent") ||
			strings.Contains(lower, "pipeline coordinator") ||
			(strings.Contains(lower, "when you are done, call the finish tool with your result.") && strings.Contains(lower, "</user_request>")) ||
			(strings.Contains(lower, "**task**:") && strings.Contains(lower, "**additional context**:")) {
			return true
		}
	}

	return false
}

// HostKeyFromClientSource 把客户端展示名归一化为拓扑宿主键。
//
// `DetectClientSource` 返回的是**展示名**（"Antigravity App"、"Antigravity CLI"、"VS Code"…），
// 而拓扑只认 4 个宿主键（app / extension / cli / ide）。若把展示名直接当 `source_host` 下发，
// 前端 `normalizeHostKey` 匹配不到任何宿主，会话就拿不到宿主锚点，整条光缆会被丢弃。
// 无法识别时返回空串，交由调用方回落到 UA 探测。
func HostKeyFromClientSource(client string) string {
	value := strings.ToLower(strings.TrimSpace(client))
	if value == "" {
		return ""
	}

	switch value {
	case "app", "standalone_app":
		return "app"
	case "extension", "vscode", "vs code":
		return "vscode"
	case "cli":
		return "cli"
	case "ide":
		return "ide"
	}

	switch {
	case hasClientWord(value, "cli") || strings.HasPrefix(value, "agy"):
		return "cli"
	case strings.Contains(value, "vs code"),
		strings.Contains(value, "vscode"),
		strings.Contains(value, "visual_studio_code"),
		strings.Contains(value, "cockpit"),
		strings.Contains(value, "extension"):
		return "vscode"
	case hasClientWord(value, "ide"):
		return "ide"
	case strings.Contains(value, "antigravity"),
		hasClientWord(value, "app"),
		strings.Contains(value, "2.0"):
		return "app"
	}
	return ""
}

// hasClientWord 按单词边界判断，避免 "Other Client" 里的 "client" 被误判成 CLI。
func hasClientWord(value, word string) bool {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	return slices.Contains(fields, word)
}

// IsGenerationPath 判定是否为模型生成请求路径（大小写不敏感）。
func IsGenerationPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "generatecontent") ||
		strings.Contains(lower, "streamgeneratecontent") ||
		strings.Contains(lower, "/chat/completions") ||
		strings.Contains(lower, "/messages") ||
		strings.Contains(lower, "/responses") ||
		strings.Contains(lower, "/completions")
}

// IsOfficialCatalogFetchPath 判定是否为官方目录拉取路径。
func IsOfficialCatalogFetchPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "official-catalog") ||
		strings.Contains(lower, "fetchavailablemodels")
}

// IsOfficialPassthroughPath 判定是否应走官方云端代码透传（大小写不敏感）。
func IsOfficialPassthroughPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "v1internal") ||
		strings.Contains(lower, "generatecontent") ||
		strings.Contains(lower, "loadcodeassist") ||
		strings.Contains(lower, "fetchavailablemodels")
}

// IsAiChatOrCompletionPath 判定是否为 AI 生成或代码补全请求。
func IsAiChatOrCompletionPath(path string, hasExplicitModel bool) bool {
	lower := strings.ToLower(strings.TrimRight(path, "/"))
	method := lower[strings.LastIndexAny(lower, "/:")+1:]
	switch method {
	case "loadcodeassist", "onboarduser", "retrieveuserquota", "retrieveuserquotasummary", "getuserstatus", "counttokens",
		"fetchavailablemodels", "getavailablemodels", "listavailablemodels":
		return false
	}
	if hasExplicitModel {
		return true
	}
	return strings.Contains(lower, "generatecontent") ||
		strings.Contains(lower, "streamgeneratecontent") ||
		strings.Contains(lower, "completecode") ||
		strings.Contains(lower, "inlinecompletion") ||
		strings.Contains(lower, "getcompletions") ||
		strings.Contains(lower, "chat")
}

var (
	// 注意 checkpoint/<UUID>（2 段）是一次性标题生成任务 ID，并非真实会话 ID；仅 5 段式 checkpoint/<session>/<ts>/... 的首段 UUID 为父会话 ID。
	requestIdSessionRegex   = regexp.MustCompile(`["']requestId["']\s*:\s*["'](?:(?:agent|chat)/([0-9a-fA-F\-]{36})|checkpoint/([0-9a-fA-F\-]{36})/)`)
	sessionIdJsonRegex      = regexp.MustCompile(`["'](?:conversationId|sessionId|session_id)["']\s*:\s*["']([0-9a-fA-F\-]{36}|[^"']+)["']`)
	conversationPromptRegex = regexp.MustCompile(`Conversation ID:\s*([0-9a-fA-F\-]{36})`)
)

// ExtractSessionID 综合提取会话 ID。
//
// 提取优先级：
// 1. Header: X-Conversation-Id / X-Session-Id / conversation-id / session-id / X-Antigravity-Session-Id；
// 2. Query 参数: session_id / sessionId / conversation_id；
// 3. 请求体 requestId 前缀（官方客户端核心特征，如 "requestId": "agent/8f8a12b4-..."）；
// 4. 请求体 JSON: conversationId / sessionId / session_id；
// 5. 提示词内的 "Conversation ID: <uuid>" 标记。
//
// 严禁将请求级临时流水号 (如 X-Request-Id) 当作 sessionID 返回，否则会破坏会话槽位保持与父子代理识别。
func ExtractSessionID(r *http.Request, bodyBytes []byte) string {
	if r != nil {
		headers := []string{
			"X-Conversation-Id",
			"X-Session-Id",
			"conversation-id",
			"session-id",
			"X-Antigravity-Session-Id",
		}
		for _, h := range headers {
			if sid := strings.TrimSpace(r.Header.Get(h)); sid != "" {
				return sid
			}
		}
		if r.URL != nil && r.URL.RawQuery != "" {
			q := r.URL.Query()
			for _, key := range []string{"session_id", "sessionId", "conversation_id"} {
				if sid := strings.TrimSpace(q.Get(key)); sid != "" {
					return sid
				}
			}
		}
	}

	if len(bodyBytes) > 0 {
		const headLimit = 65536
		const tailLimit = 8192
		var regions [2][]byte
		regionCount := 1
		if len(bodyBytes) <= headLimit+tailLimit {
			regions[0] = bodyBytes
		} else {
			regions[0] = bodyBytes[:headLimit]
			regions[1] = bodyBytes[len(bodyBytes)-tailLimit:]
			regionCount = 2
		}

		// 1. 最优先：从 agent/chat/5段checkpoint 的 requestId 中提取 36 位会话 UUID
		for i := range regionCount {
			if m := requestIdSessionRegex.FindSubmatch(regions[i]); len(m) >= 3 {
				sid := strings.TrimSpace(string(m[1]))
				if sid == "" {
					sid = strings.TrimSpace(string(m[2]))
				}
				if sid != "" {
					return sid
				}
			}
		}
		// 2. 字段名直取（忽略官方空串 FNV-1a 64 位占位哈希 -3750763034362895579，避免掩盖真实 Conversation ID）
		for i := range regionCount {
			for _, m := range sessionIdJsonRegex.FindAllSubmatch(regions[i], 4) {
				if len(m) >= 2 {
					cand := strings.TrimSpace(string(m[1]))
					if cand != "" && !isPlaceholderSessionID(cand) {
						return cand
					}
				}
			}
		}
		// 3. Prompt 内嵌标记
		for i := range regionCount {
			if m := conversationPromptRegex.FindSubmatch(regions[i]); len(m) >= 2 {
				if sid := strings.TrimSpace(string(m[1])); sid != "" {
					return sid
				}
			}
		}
	}

	return ""
}

// isPlaceholderSessionID 判断是否为官方 language_server/agy 对空串计算的 FNV-1a 64 位常量哈希（0xcbf29ce484222325 = -3750763034362895579）。
func isPlaceholderSessionID(sid string) bool {
	return sid == "-3750763034362895579" || sid == "14695981039346656037"
}
