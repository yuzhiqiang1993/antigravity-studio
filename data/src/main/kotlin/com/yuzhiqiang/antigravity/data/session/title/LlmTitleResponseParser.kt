package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readLine
import kotlinx.serialization.json.*

/**
 * 专职解析 SSE 响应流与标准 JSON 数组，剥离 Thought 思考块，提取并规范化标题字段。
 */
class LlmTitleResponseParser(
    private val json: Json = DEFAULT_JSON
) {
    companion object {
        private const val MAX_STREAM_CHARS = 64 * 1024
        private val DEFAULT_JSON = Json {
            ignoreUnknownKeys = true
            isLenient = true
        }
        private val THOUGHT_BLOCK_REGEX = Regex("""<(?:thought|thinking)\b[^>]*>[\s\S]*?<\/(?:thought|thinking)>""", RegexOption.IGNORE_CASE)
        private val MD_PREFIX_REGEX = Regex("""^(?:[#*\->\s]+|\d+[.)]\s+)""")
        private val TITLE_LABEL_PREFIX_REGEX = Regex("""^(?:最终标题|最终答案|建议标题|推荐标题|会话标题|新标题|标题|Title|Suggested Title|Session Title|Final Title|Recommended Title|Proposed Title)[：:]\s*""", RegexOption.IGNORE_CASE)
        private val BRACKET_PREFIX_REGEX = Regex("""^[【\[].*?[】\]][:：]?\s*""")
        private val SYMBOL_CLEAN_REGEX = Regex("""[#*"'“'”`]""")
        private val GENERIC_LABELS = setOf(
            "建议标题", "最终标题", "推荐标题", "会话标题", "新标题", "最终答案", "参考标题", "标题",
            "Title", "Suggested Title", "Session Title", "Final Title", "Recommended Title", "Proposed Title"
        )
    }

    internal suspend fun parseLlmTitleStream(channel: ByteReadChannel, isZh: Boolean): String? {
        return parseLlmTitleResponse(readStream(channel), isZh)
    }

    private suspend fun readStream(channel: ByteReadChannel): String {
        val body = StringBuilder()
        while (true) {
            val line = channel.readLine() ?: break
            if (line.length > MAX_STREAM_CHARS) return ""
            if (!line.startsWith("data:")) continue
            if (body.length + line.length + 1 > MAX_STREAM_CHARS) return ""
            body.append(line).append('\n')
            val data = line.removePrefix("data:").trim()
            if (data == "[DONE]") break
            val event = runCatching { json.parseToJsonElement(data) }.getOrNull()
            val events = if (event is JsonArray) event else listOfNotNull(event)
            val finished = events.any { element ->
                val root = element as? JsonObject ?: return@any false
                val response = root["response"] as? JsonObject ?: root
                val candidate = (response["candidates"] as? JsonArray)?.firstOrNull() as? JsonObject
                val reason = (candidate?.get("finishReason") as? JsonPrimitive)?.contentOrNull
                !reason.isNullOrBlank() && reason != "FINISH_REASON_UNSPECIFIED"
            }
            if (finished) break
        }
        return body.toString()
    }

    internal suspend fun parseLlmTitlesStream(
        channel: ByteReadChannel, isZh: Boolean, excludedTitles: List<String>
    ): List<String> = parseLlmTitlesResponse(readStream(channel), isZh, excludedTitles)

    fun parseLlmTitlesResponse(
        bodyText: String, isZh: Boolean = true, excludedTitles: List<String> = emptyList()
    ): List<String> {
        val text = extractResponseText(bodyText)?.replace(THOUGHT_BLOCK_REGEX, "")?.trim()
            ?.removePrefix("```json")?.removePrefix("```")?.removeSuffix("```")?.trim()
            ?: return emptyList()
        val root = runCatching { Json.parseToJsonElement(text) }.getOrNull() as? JsonObject
            ?: return emptyList()
        val titles = root["titles"] as? JsonArray ?: return emptyList()
        val seen = excludedTitles.map(SessionTitleRules::normalizeAiTitleForComparison).toMutableSet()
        return titles.mapNotNull { element ->
            val value = (element as? JsonPrimitive)?.takeIf { it.isString }?.content?.trim()
                ?: return@mapNotNull null
            // 不做破坏性的清洗或截断，C#、C++ 等技术名称必须原样保留。
            if (value.isBlank() || value.any { it == '\n' || it == '\r' } ||
                !SessionTitleRules.isWithinAiTitleLimit(value, isZh) ||
                SessionTitleRules.isTrivialPrompt(value) || value.startsWith("<") ||
                value.codePoints().noneMatch { Character.isLetter(it) } || (isZh && value.codePoints().noneMatch {
                    Character.UnicodeScript.of(it) == Character.UnicodeScript.HAN
                })
                || (!isZh && value.none { it in 'a'..'z' || it in 'A'..'Z' })
            ) return@mapNotNull null
            value.takeIf { seen.add(SessionTitleRules.normalizeAiTitleForComparison(it)) }
        }.take(4)
    }

    private fun extractResponseText(bodyText: String): String? {
        val trimmed = bodyText.trim()
        if (trimmed.isBlank()) return null

        val jsonElements = mutableListOf<JsonElement>()
        try {
            // 尝试作为单个 JSON 元素或 JSON 数组
            val element = json.parseToJsonElement(trimmed)
            if (element is JsonArray) {
                jsonElements.addAll(element)
            } else {
                jsonElements.add(element)
            }
        } catch (_: Exception) {
            // 尝试按 SSE 协议按行解析
            trimmed.lines().forEach { rawLine ->
                val line = rawLine.trim().removePrefix("data:").trim()
                if (line.isNotBlank() && line != "[DONE]") {
                    runCatching {
                        val event = json.parseToJsonElement(line)
                        if (event is JsonArray) jsonElements.addAll(event) else jsonElements.add(event)
                    }
                }
            }
        }

        val collectedText = StringBuilder()

        for (el in jsonElements) {
            val obj = el as? JsonObject ?: continue
            val response = (obj["response"] as? JsonObject) ?: obj
            val candidates = response["candidates"] as? JsonArray ?: continue
            // 仅使用第一候选，避免多个候选的标题被拼接。
            val candidate = candidates.firstOrNull() as? JsonObject ?: continue
            val finishReason = (candidate["finishReason"] as? JsonPrimitive)?.contentOrNull
            if (!finishReason.isNullOrBlank() && finishReason != "STOP" && finishReason != "FINISH_REASON_UNSPECIFIED") return null
            val content = candidate["content"] as? JsonObject ?: continue
            val parts = content["parts"] as? JsonArray ?: continue
            for (part in parts) {
                val partObj = part as? JsonObject ?: continue
                if ((partObj["thought"] as? JsonPrimitive)?.booleanOrNull == true) continue
                val text = (partObj["text"] as? JsonPrimitive)?.contentOrNull ?: continue
                if (text.startsWith(collectedText.toString()) && collectedText.isNotEmpty()) {
                    collectedText.clear() // 兼容服务端发送完整累积文本，而非仅发送增量片段。
                }
                collectedText.append(text)
            }
        }

        val rawText = collectedText.toString()
        if (rawText.isBlank()) return null

        return rawText
    }

    /**
     * 解析云端大模型响应文本（支持 SSE 流式协议与标准 JSON 数组，过滤 Thought 思考过程）
     */
    fun parseLlmTitleResponse(bodyText: String, isZh: Boolean = (java.util.Locale.getDefault().language == "zh")): String? {
        val rawText = extractResponseText(bodyText) ?: return null

        val unfenced = rawText.replace(THOUGHT_BLOCK_REGEX, "").trim()
            .removePrefix("```json").removePrefix("```").removeSuffix("```").trim()
        val structured = runCatching { json.parseToJsonElement(unfenced) }.getOrNull() as? JsonObject
        val titleText = if (structured != null) {
            (structured["title"] as? JsonPrimitive)?.contentOrNull ?: return null
        } else unfenced

        // 剥离思考块与说明前缀
        val cleanLines = titleText
            .lines()
            .map { it.trim() }
            .filter { it.isNotBlank() }
            .sortedByDescending { TITLE_LABEL_PREFIX_REGEX.containsMatchIn(it.replace(MD_PREFIX_REGEX, "")) }

        for (line in cleanLines) {
            // 过滤明显的说明性前缀
            if (line.startsWith("思考过程") || line.startsWith("分析过程") || line.startsWith("Thinking", ignoreCase = true)) continue

            var candidate = line
                .replace(MD_PREFIX_REGEX, "") // 先去除开头的 Markdown 标记、引用、序号
                .replace(TITLE_LABEL_PREFIX_REGEX, "")
                .replace(BRACKET_PREFIX_REGEX, "")
                .replace(SYMBOL_CLEAN_REGEX, "")
                .trim()

            if (candidate in GENERIC_LABELS || candidate.isBlank() || SessionTitleRules.isTrivialPrompt(candidate)) continue

            candidate = SessionTitleRules.cleanRawPrompt(candidate)
            val formatted = SessionTitleRules.formatCleanTitle(candidate, Int.MAX_VALUE)
            // 超限的模型输出不硬截断，以免把完整标题截成半句话。
            if (!SessionTitleRules.isWithinAiTitleLimit(formatted, isZh)) continue

            val cleanLabel = formatted.trimEnd('：', ':', ' ')
            if (cleanLabel in GENERIC_LABELS || cleanLabel.startsWith("【初始诉求") || cleanLabel.startsWith("【用户指令")) continue

            // 过滤明显的口语长句复读特征
            val isSpokenEcho = formatted.contains("不是") && formatted.contains("而是") ||
                    formatted.startsWith("这里的") || formatted.startsWith("帮我") || formatted.startsWith("请帮我")
            if (isSpokenEcho) continue

            // 校验合法性：
            // 长度已按中文字符、英文单词分别校验。
            val isValid = if (isZh) {
                val chineseCount = formatted.count { it.code in 0x4E00..0x9FFF }
                val hasChinese = chineseCount > 0
                val hasLetter = formatted.any { it.isLetter() }
                (hasChinese && formatted.length >= 4 && chineseCount >= 2 && !formatted.startsWith("<")) ||
                        (!hasChinese && hasLetter && formatted.length >= 4 && !formatted.startsWith("<"))
            } else {
                val hasLetter = formatted.any { it.isLetter() }
                hasLetter && formatted.length >= 3 && !formatted.startsWith("<")
            }
            if (isValid) {
                return formatted
            }
        }

        return null
    }
}
