package com.yuzhiqiang.antigravity.proxy.tokenizer

/** 观测文本超限后释放缓存，不用截断后的正文计算完整请求速率。 */
internal class PerformanceTextBuffer(
    private val maxChars: Int = StandardPerformanceTokenizer.MAX_ENCODE_CHARS
) {
    private val parts = ArrayList<String>()
    private var length = 0
    var exceededLimit = false
        private set

    fun append(part: String) {
        if (exceededLimit || part.isEmpty()) return
        if (part.length > maxChars - length) {
            exceededLimit = true
            parts.clear()
            length = 0
        } else {
            parts.add(part)
            length += part.length
        }
    }

    fun isNotEmpty(): Boolean = length > 0

    fun countTokens(): Long? =
        if (exceededLimit || length == 0) null
        else StandardPerformanceTokenizer.countTokens(parts.joinToString("")).takeIf { it > 0L }
}
