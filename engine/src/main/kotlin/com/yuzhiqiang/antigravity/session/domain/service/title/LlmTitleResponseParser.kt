package com.yuzhiqiang.antigravity.session.domain.service.title

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator
import kotlinx.serialization.json.*

/**
 * 专职解析 SSE 响应流与标准 JSON 数组，剥离 Thought 思考块，提取并规范化标题字段。
 */
class LlmTitleResponseParser(
    private val json: Json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }
) {
    /**
     * 解析云端大模型响应文本（支持 SSE 流式协议与标准 JSON 数组，过滤 Thought 思考过程）
     */
    fun parseLlmTitleResponse(bodyText: String, language: AppLanguage = AppLanguage.ZH_CN): String? {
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
            val content = (candidates.firstOrNull() as? JsonObject)?.get("content") as? JsonObject ?: continue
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

        // 剥离思考块与说明前缀
        val cleanLines = rawText
            .replace(Regex("""<(?:thought|thinking)\b[^>]*>[\s\S]*?<\/(?:thought|thinking)>""", RegexOption.IGNORE_CASE), "")
            .lines()
            .map { it.trim() }
            .filter { it.isNotBlank() }

        val genericLabels = setOf(
            "建议标题", "最终标题", "推荐标题", "会话标题", "新标题", "最终答案", "参考标题", "标题",
            "Title", "Suggested Title", "Session Title", "Final Title", "Recommended Title", "Proposed Title"
        )

        for (line in cleanLines) {
            // 过滤明显的说明性前缀
            if (line.startsWith("思考过程") || line.startsWith("分析过程") || line.startsWith("Thinking", ignoreCase = true)) continue

            var candidate = line
                .replace(Regex("""^[#*\->\d.\s]+"""), "") // 先去除开头的 Markdown 标记、引用、序号
                .replace(Regex("""^(?:最终标题|最终答案|建议标题|推荐标题|会话标题|新标题|标题|Title|Suggested Title|Session Title|Final Title|Recommended Title|Proposed Title)[：:]\s*""", RegexOption.IGNORE_CASE), "")
                .replace(Regex("""^[【\[].*?[】\]][:：]?\s*"""), "")
                .replace(Regex("""[#*"'“'”`]"""), "")
                .trim()

            if (candidate in genericLabels || candidate.isBlank()) continue

            candidate = SessionTitleGenerator.cleanRawPrompt(candidate)
            val formatted = SessionTitleGenerator.formatCleanTitle(candidate, language)

            val cleanLabel = formatted.trimEnd('：', ':', ' ')
            if (cleanLabel in genericLabels || cleanLabel.startsWith("【初始诉求") || cleanLabel.startsWith("【用户指令")) continue

            // 过滤明显的口语长句复读特征
            val isSpokenEcho = formatted.contains("不是") && formatted.contains("而是") ||
                    formatted.startsWith("这里的") || formatted.startsWith("帮我") || formatted.startsWith("请帮我")
            if (isSpokenEcho) continue

            // 校验合法性：
            // 中文环境：必须包含中文字符，长度在 4 到 25 字符之间（中文字数 2..16，允许包含专有名词），且不含 XML 标签；若纯英文技术标题，长度在 4 到 45 字符
            // 英文环境：必须包含英文字母，长度在 3 到 45 字符之间，不包含 XML 标签
            val isValid = if (language == AppLanguage.ZH_CN) {
                val chineseCount = formatted.count { it.code in 0x4E00..0x9FFF }
                val hasChinese = chineseCount > 0
                val hasLetter = formatted.any { it.isLetter() }
                (hasChinese && formatted.length in 4..35 && chineseCount in 2..20 && !formatted.startsWith("<")) ||
                        (!hasChinese && hasLetter && formatted.length in 4..45 && !formatted.startsWith("<"))
            } else {
                val hasLetter = formatted.any { it.isLetter() }
                hasLetter && formatted.length in 3..45 && !formatted.startsWith("<")
            }
            if (isValid) {
                return formatted
            }
        }

        return null
    }
}
