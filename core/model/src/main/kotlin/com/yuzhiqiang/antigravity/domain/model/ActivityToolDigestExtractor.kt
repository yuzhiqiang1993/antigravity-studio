package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/**
 * 工具调用核心目标与意图摘要轻量提取器
 */
@Serializable
data class ActivityToolDigest(
    val target: String? = null,
    val summary: String? = null
)

object ActivityToolDigestExtractor {

    private val jsonHelper = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    /**
     * 从 JsonObject 解析工具参数特征
     */
    fun extract(toolName: String, args: JsonObject): ActivityToolDigest {
        val cleanName = toolName.trim().lowercase()

        // 1. 意图说明提取（优先采用具备具体业务意图的 Instruction 与 Description）
        var declaredSummary = stringValue(args, "Instruction", "instruction")
            ?: stringValue(args, "Description", "description")
            ?: stringValue(args, "toolSummary", "tool_summary")
            ?: stringValue(args, "toolAction", "tool_action")

        var target: String? = null

        when (cleanName) {
            "run_command", "bash", "execute_command" -> {
                val cmd = stringValue(args, "CommandLine", "command_line", "command", "cmd")
                target = cmd?.trim()
            }

            "replace_file_content", "write_to_file" -> {
                val filePath = stringValue(args, "TargetFile", "target_file", "file_path", "path", "file")
                target = filePath?.let { extractFileName(it) }
            }

            "view_file", "read_resource", "read_file" -> {
                val filePath = stringValue(args, "AbsolutePath", "absolute_path", "path", "Uri", "uri", "file")
                val base = filePath?.let { extractFileName(it) }
                val start = stringValue(args, "StartLine", "start_line")
                val end = stringValue(args, "EndLine", "end_line")
                target = if (base != null && start != null && end != null) {
                    "$base (L$start-$end)"
                } else base
            }

            "grep_search", "find_by_name" -> {
                val query = stringValue(args, "Query", "query", "Pattern", "pattern")
                target = query?.let { "\"$it\"" }
                if (declaredSummary == null) {
                    val searchPath = stringValue(args, "SearchPath", "search_path", "SearchDirectory")
                    declaredSummary = searchPath
                }
            }

            "search_web", "web_search" -> {
                val query = stringValue(args, "query", "Query", "search_term")
                target = query?.let { "\"$it\"" }
            }

            "read_url_content", "fetch_web_page" -> {
                val url = stringValue(args, "Url", "url", "uri")
                target = url?.let { extractDomainOrShortUrl(it) }
            }

            "invoke_subagent" -> {
                val subagents = args["Subagents"] as? JsonArray ?: args["subagents"] as? JsonArray
                val firstSubagent = subagents?.firstOrNull() as? JsonObject
                val role = firstSubagent?.let { stringValue(it, "Role", "role", "TypeName", "type_name", "type") }
                target = role
            }

            "manage_task" -> {
                val action = stringValue(args, "Action", "action")
                val taskId = stringValue(args, "TaskId", "task_id")
                target = if (action != null && taskId != null) "$action $taskId" else action ?: taskId
            }

            "manage_subagents" -> {
                val action = stringValue(args, "Action", "action")
                target = action
            }

            "send_message" -> {
                val recipient = stringValue(args, "Recipient", "recipient")
                target = recipient?.let { "@$it" }
            }

            else -> {
                // 通用启发式备选匹配
                val fileCandidate = stringValue(args, "TargetFile", "AbsolutePath", "file_path", "path", "file")
                val cmdCandidate = stringValue(args, "CommandLine", "command")
                val queryCandidate = stringValue(args, "Query", "query", "Pattern", "pattern")

                target = when {
                    fileCandidate != null -> extractFileName(fileCandidate)
                    cmdCandidate != null -> cmdCandidate
                    queryCandidate != null -> "\"$queryCandidate\""
                    else -> null
                }
            }
        }

        val cleanTarget = target?.trim()?.takeIf { it.isNotBlank() }
        val cleanSummary = sanitizeSummary(declaredSummary, cleanTarget)

        return ActivityToolDigest(
            target = cleanTarget,
            summary = cleanSummary
        )
    }

    /**
     * 过滤机械模版套话与和目标完全重复的冗余说明
     */
    private fun sanitizeSummary(summary: String?, target: String?): String? {
        if (summary.isNullOrBlank()) return null
        val trimmed = summary.trim()

        // 1. 过滤完全无营养的固定套话（如 "Viewing file", "Code search", "Git status check"）
        val normalized = normalizeAlphaNumeric(trimmed)
        val boilerplatePatterns = setOf(
            "viewing file", "view file", "reading file", "read file", "file view", "file read",
            "editing file", "edit file", "code edit", "replacing code", "replace code", "replace file content",
            "running command", "run command", "command execution", "executing command",
            "searching code", "code search", "directory analysis", "analyzing directory",
            "test execution", "running tests", "git status check", "checking git status",
            "web search", "searching the web", "searching web", "web search check"
        )
        if (boilerplatePatterns.contains(normalized)) return null

        // 2. 检查 summary 是否仅仅是 target 的机械英文前缀包装（例如 "View ActivityDetailComponents.kt lines 1-80"）
        if (!target.isNullOrBlank()) {
            val cleanTarget = target.substringBefore(" (").substringBefore(" :").trim()
            val targetFileName = cleanTarget.substringAfterLast('/')
            val normalizedTargetName = normalizeAlphaNumeric(targetFileName)
            if (normalizedTargetName.isNotBlank() && normalized.contains(normalizedTargetName)) {
                // 如果去掉 targetFileName、lines、数字、前缀动词后没有实质内容
                val stripped = normalized
                    .replace(normalizedTargetName, "")
                    .replace(Regex("lines?\\s*\\d+\\s*(?:to|-)?\\s*\\d*"), "")
                    .replace(Regex("\\b(view|viewing|read|reading|inspect|inspecting|open|opening|edit|editing|update|updating|modify|modifying|replace|replacing|check|checking|target|file)\\b"), "")
                    .replace(Regex("\\s+"), " ")
                    .trim()
                if (stripped.length <= 3) {
                    return null
                }
            }
            if (trimmed.equals(target, ignoreCase = true)) {
                return null
            }
        }

        return trimmed
    }

    private fun normalizeAlphaNumeric(str: String): String {
        return str.lowercase().replace(Regex("[^a-z0-9\\s]"), " ").replace(Regex("\\s+"), " ").trim()
    }

    /**
     * 从原生 JSON 字符串或 Payload 安全解析
     */
    fun extractFromJsonString(toolName: String, jsonStr: String): ActivityToolDigest {
        if (jsonStr.isBlank()) return ActivityToolDigest()
        return try {
            val element = jsonHelper.parseToJsonElement(jsonStr)
            if (element is JsonObject) {
                extract(toolName, element)
            } else ActivityToolDigest()
        } catch (_: Throwable) {
            ActivityToolDigest()
        }
    }

    private fun stringValue(obj: JsonObject, vararg keys: String): String? {
        for (key in keys) {
            val value = obj[key]
            if (value is JsonPrimitive && value.isString) {
                val content = value.contentOrNull
                if (!content.isNullOrBlank()) return content
            }
        }
        return null
    }

    private fun extractFileName(path: String): String {
        val trimmed = path.trim().replace('\\', '/')
        val slashIndex = trimmed.lastIndexOf('/')
        return if (slashIndex >= 0 && slashIndex < trimmed.length - 1) {
            trimmed.substring(slashIndex + 1)
        } else {
            trimmed
        }
    }

    private fun extractDomainOrShortUrl(url: String): String {
        return try {
            val withoutProtocol = url.substringAfter("://")
            val domain = withoutProtocol.substringBefore('/')
            domain.ifBlank { url }
        } catch (_: Throwable) {
            url
        }
    }
}
