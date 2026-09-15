package com.yuzhiqiang.antigravity.proxy.tokenizer

import kotlinx.serialization.json.JsonObject

/** 观测文本超限后释放缓存，不用截断后的正文计算完整请求速率。 */
internal class PerformanceTextBuffer(
    private val maxChars: Int = StandardPerformanceTokenizer.MAX_ENCODE_CHARS
) {
    // 仅存 String 或已由协议编码器解析的 JsonObject；后者在后台分词时才序列化。
    private val parts = ArrayList<Any>()
    private var length = 0
    var exceededLimit = false
        private set

    fun append(part: String) {
        if (part.isNotEmpty()) appendPart(part, part.length)
    }

    fun appendJson(arguments: JsonObject, estimatedChars: Int) {
        appendPart(arguments, maxOf(2, estimatedChars))
    }

    private fun appendPart(part: Any, chars: Int) {
        if (exceededLimit) return
        if (chars > maxChars - length) {
            exceededLimit = true
            parts.clear()
            length = 0
        } else {
            parts.add(part)
            length += chars
        }
    }

    fun isNotEmpty(): Boolean = length > 0

    fun countTokens(): Long? {
        if (exceededLimit || length == 0) return null
        val text = StringBuilder()
        for (part in parts) {
            val value = part.toString()
            if (value.length > maxChars - text.length) {
                exceededLimit = true
                parts.clear()
                length = 0
                return null
            }
            text.append(value)
        }
        return StandardPerformanceTokenizer.countTokens(text).takeIf { it > 0L }
    }
}
