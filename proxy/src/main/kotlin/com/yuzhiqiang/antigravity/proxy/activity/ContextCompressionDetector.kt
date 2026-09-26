package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState

/**
 * 上下文压缩与辅助请求探测器。
 *
 * 核心职责：
 * 1. 识别当前请求是否为宿主底层触发的 Checkpointer 上下文压缩任务（COMPRESSION_TASK）；
 * 2. 识别是否为自动会话标题生成任务（TITLE_GENERATION）；
 * 3. 从 requestId 中精准提取会话 UUID，关联调用日志与会话。
 */
object ContextCompressionDetector {

    private val REQUEST_ID_SESSION_REGEX = Regex("""["']requestId["']\s*:\s*["'](?:agent|checkpoint|chat)/([0-9a-fA-F\-]{36})""")
    private val SESSION_ID_JSON_REGEX = Regex("""["'](?:conversationId|sessionId|session_id)["']\s*:\s*["']([0-9a-fA-F\-]{36}|[^"']+)["']""")
    private val CONVERSATION_PROMPT_REGEX = Regex("""Conversation ID:\s*([0-9a-fA-F\-]{36})""")

    private val AGENT_REQUEST_REGEX = Regex("""["']requestId["']\s*:\s*["']agent/""")
    private val CHECKPOINT_REQUEST_REGEX = Regex("""["'](?:requestId|requestType)["']\s*:\s*["']checkpoint[/"']""")
    private val CHAT_PREFIX_REGEX = Regex("""["']requestId["']\s*:\s*["']chat/""")
    private val SEARCH_PREFIX_REGEX = Regex("""["'](?:requestId|requestType)["']\s*:\s*["']search[/"']""")

    private const val MAX_SCAN_CHARS = 16384

    fun detect(rawBody: ByteArray, path: String? = null): CompressionDetectionResult {
        if (rawBody.isEmpty()) {
            return CompressionDetectionResult(ContextCompressionState.NONE)
        }

        val snippetLen = minOf(rawBody.size, MAX_SCAN_CHARS)
        val snippetString = rawBody.decodeToString(0, snippetLen)
        return detectInternal(snippetString)
    }

    fun detect(rawBody: String?, path: String? = null): CompressionDetectionResult {
        if (rawBody.isNullOrBlank()) {
            return CompressionDetectionResult(ContextCompressionState.NONE)
        }

        val snippet = if (rawBody.length > MAX_SCAN_CHARS) rawBody.substring(0, MAX_SCAN_CHARS) else rawBody
        return detectInternal(snippet)
    }

    private fun detectInternal(snippet: String): CompressionDetectionResult {
        val extractedSessionId = extractSessionId(snippet)

        // 核心铁律：只要是 agent/... 主交互请求，100% 为主会话对话，绝不被任何正文讨论或 prompt 误判
        val isAgentRequest = AGENT_REQUEST_REGEX.containsMatchIn(snippet)

        if (isAgentRequest) {
            return CompressionDetectionResult(
                state = ContextCompressionState.NONE,
                extractedSessionId = extractedSessionId
            )
        }

        // 1. 宿主后台轻量辅助调用：终端交互等待检测（必须为 chat/... 且具备分类器系统指令）
        if (isTerminalClassifier(snippet)) {
            return CompressionDetectionResult(
                state = ContextCompressionState.TERMINAL_CLASSIFIER,
                extractedSessionId = extractedSessionId
            )
        }

        // 2. 宿主后台轻量辅助调用：联网搜索 Query 生成
        if (isWebSearch(snippet)) {
            return CompressionDetectionResult(
                state = ContextCompressionState.WEB_SEARCH,
                extractedSessionId = extractedSessionId
            )
        }

        // 3. 会话标题自动生成任务（必须为 checkpoint/... 且具备标题生成指令）
        if (isTitleGenerator(snippet)) {
            return CompressionDetectionResult(
                state = ContextCompressionState.TITLE_GENERATION,
                extractedSessionId = extractedSessionId
            )
        }

        // 4. 宿主底层触发的 Checkpoint 上下文压缩任务
        val isCheckpointRequest = CHECKPOINT_REQUEST_REGEX.containsMatchIn(snippet)

        if (isCheckpointRequest) {
            return CompressionDetectionResult(
                state = ContextCompressionState.COMPRESSION_TASK,
                extractedSessionId = extractedSessionId
            )
        }

        return CompressionDetectionResult(
            state = ContextCompressionState.NONE,
            extractedSessionId = extractedSessionId
        )
    }

    private fun isTerminalClassifier(snippet: String): Boolean {
        val isChatPrefix = CHAT_PREFIX_REGEX.containsMatchIn(snippet)
        if (!isChatPrefix) return false

        val sysIndex = snippet.indexOf("systemInstruction")
        if (sysIndex != -1) {
            val searchArea = snippet.substring(sysIndex, minOf(snippet.length, sysIndex + 1024))
            if (searchArea.contains("actively waiting for the user to type something into stdin", ignoreCase = true)) {
                return true
            }
        }
        return snippet.contains("actively waiting for the user to type something into stdin", ignoreCase = true)
    }

    private fun isTitleGenerator(snippet: String): Boolean {
        val isCheckpoint = CHECKPOINT_REQUEST_REGEX.containsMatchIn(snippet)
        if (!isCheckpoint) return false

        val sysIndex = snippet.indexOf("systemInstruction")
        if (sysIndex != -1) {
            val searchArea = snippet.substring(sysIndex, minOf(snippet.length, sysIndex + 1024))
            if (searchArea.contains("conversation title generator", ignoreCase = true)) {
                return true
            }
        }
        return snippet.contains("conversation title generator", ignoreCase = true)
    }

    private fun isWebSearch(snippet: String): Boolean {
        val sysIndex = snippet.indexOf("systemInstruction")
        if (sysIndex != -1) {
            val searchArea = snippet.substring(sysIndex, minOf(snippet.length, sysIndex + 1024))
            if (searchArea.contains("search engine bot", ignoreCase = true)) {
                return true
            }
        }
        val hasSearchOrAuxPrefix = SEARCH_PREFIX_REGEX.containsMatchIn(snippet) ||
                CHAT_PREFIX_REGEX.containsMatchIn(snippet) ||
                CHECKPOINT_REQUEST_REGEX.containsMatchIn(snippet)
        return hasSearchOrAuxPrefix && snippet.contains("search engine bot", ignoreCase = true)
    }

    fun extractSessionId(snippet: CharSequence?): String? {
        if (snippet.isNullOrEmpty()) return null
        REQUEST_ID_SESSION_REGEX.find(snippet)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }?.let {
            return it.trim()
        }
        SESSION_ID_JSON_REGEX.find(snippet)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }?.let {
            return it.trim()
        }
        CONVERSATION_PROMPT_REGEX.find(snippet)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }?.let {
            return it.trim()
        }
        return null
    }

    fun clearCache() {
        // No-op保持兼容
    }
}

data class CompressionDetectionResult(
    val state: ContextCompressionState,
    val checkpointIndex: Int? = null,
    val extractedSessionId: String? = null
)
