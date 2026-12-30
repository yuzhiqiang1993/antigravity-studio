package requestctx

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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

	// 2. 剥离内部动态哈希 ^/v1internal/[hash]/(.*) -> /$1；单段 REST 资源（如 /v1internal/cascadeNuxes）原样保留。
	if rest, ok := strings.CutPrefix(normalized, "/v1internal/"); ok {
		matches := v1InternalRegex.FindStringSubmatch(normalized)
		if len(matches) == 2 {
			normalized = "/" + matches[1]
		} else if slashIdx := strings.Index(rest, "/"); slashIdx >= 0 {
			normalized = rest[slashIdx:]
		} else if rest == "" {
			normalized = "/"
		}
	}

	if normalized == "" {
		return "/"
	}
	return normalized
}

var backgroundNonAgentRequestRegex = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["'](?:agent_monitoring|checkpoint|web_search|search)(?:[/"'])`)

// IsBackgroundNonAgentRequest 判定是否为非对话后台请求（监控、检查点压缩或联网搜索）。
func IsBackgroundNonAgentRequest(rawBody []byte) bool {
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

// DetectIsSubagent 判定请求是否属于子代理（Subagent）会话（使用全局父会话解析器）。
func DetectIsSubagent(r *http.Request, sessionID string, bodyBytes []byte) bool {
	return DetectIsSubagentWithParentResolver(r, sessionID, bodyBytes, nil)
}

// DetectIsSubagentWithParentResolver 判定请求是否属于子代理会话，优先使用显式注入的父会话解析器。
func DetectIsSubagentWithParentResolver(r *http.Request, sessionID string, bodyBytes []byte, parentResolver func(string) string) bool {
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

		if strings.Contains(lower, `"is_subagent":true`) ||
			strings.Contains(lower, `"is_subagent": true`) ||
			strings.Contains(lower, `"issubagent":true`) ||
			strings.Contains(lower, `"issubagent": true`) ||
			strings.Contains(lower, `"subagent":true`) ||
			strings.Contains(lower, `"subagent": true`) {
			return true
		}

		if IsBackgroundNonAgentRequest(bodyBytes) {
			return false
		}
	}

	// 2. 权威父子关系链路优先
	cleanID := strings.TrimSpace(sessionID)
	if cleanID != "" {
		parentID := ""
		if parentResolver != nil {
			parentID = strings.TrimSpace(parentResolver(cleanID))
		}
		if parentID == "" {
			parentID = model.ParseParentSessionID(cleanID)
		}
		if parentID != "" {
			return true
		}
		if hasSessionSubagentChildrenDir(cleanID) {
			return false
		}
	}

	// 3. 请求体 Prompt 特征（仅在非压缩摘要历史内判定）
	if lower != "" && !strings.Contains(lower, "<context_summary>") {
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

// IsOfficialExperimentsPath 判定是否为宿主拉取实验配置（listExperiments）的请求。
func IsOfficialExperimentsPath(path string) bool {
	lower := strings.ToLower(strings.TrimRight(path, "/"))
	method := lower[strings.LastIndexAny(lower, "/:")+1:]
	return method == "listexperiments"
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
		"fetchavailablemodels", "getavailablemodels", "listavailablemodels", "listexperiments":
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
	requestIdSessionRegex   = regexp.MustCompile(`["']requestId["']\s*:\s*["'](?:(?:agent|chat)/([0-9a-fA-F\-]{36})|checkpoint/([0-9a-fA-F\-]{36})/)`)
	sessionIdJsonRegex      = regexp.MustCompile(`["'](?:conversationId|sessionId|session_id)["']\s*:\s*["']([0-9a-fA-F\-]{36}|[^"']+)["']`)
	conversationPromptRegex = regexp.MustCompile(`Conversation ID:\s*([0-9a-fA-F\-]{36})`)
)

// ExtractSessionID 综合提取会话 ID。
func ExtractSessionID(r *http.Request, bodyBytes []byte) string {
	if r != nil {
		headers := []string{
			"X-Conversation-Id",
			model.HeaderSessionID,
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
		for i := range regionCount {
			for _, m := range sessionIdJsonRegex.FindAllSubmatch(regions[i], 4) {
				if len(m) >= 2 {
					cand := strings.TrimSpace(string(m[1]))
					if cand != "" && !IsPlaceholderSessionID(cand) {
						return cand
					}
				}
			}
		}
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

// IsPlaceholderSessionID 判断是否为官方 language_server/agy 对空串计算的 FNV-1a 64 位常量哈希。
func IsPlaceholderSessionID(sid string) bool {
	return sid == "-3750763034362895579" || sid == "14695981039346656037"
}
