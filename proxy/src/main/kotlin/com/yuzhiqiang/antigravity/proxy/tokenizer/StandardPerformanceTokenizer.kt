package com.yuzhiqiang.antigravity.proxy.tokenizer

import com.knuddels.jtokkit.Encodings
import com.knuddels.jtokkit.api.Encoding
import com.knuddels.jtokkit.api.EncodingType
import com.yuzhiqiang.antigravity.logging.AppLog

import java.lang.ref.SoftReference

/**
 * 遵循 Artificial Analysis 规范的标准性能指标分词器。
 *
 * Artificial Analysis 官方基准在衡量模型输出速率 (Output Speed) 时，
 * 统一采用 OpenAI 标准分词器 (o200k_base) 衡量可见内容，
 * 避免不同模型原生 Tokenizer 粒度差异对速率可比性产生扭曲。
 */
object StandardPerformanceTokenizer {
    internal const val MAX_ENCODE_CHARS = 5_000_000

    @Volatile
    internal var o200kEncodingRef: SoftReference<Encoding>? = null

    private fun getEncoding(): Encoding {
        val cached = o200kEncodingRef?.get()
        if (cached != null) return cached
        return synchronized(this) {
            o200kEncodingRef?.get() ?: run {
                val fresh = Encodings.newDefaultEncodingRegistry().getEncoding(EncodingType.O200K_BASE)
                o200kEncodingRef = SoftReference(fresh)
                fresh
            }
        }
    }

    /**
     * 计算文本的标准 o200k_base Token 数量。
     * 若文本为空或空白，返回 0L。
     */
    fun countTokens(text: CharSequence?): Long {
        if (text.isNullOrEmpty()) return 0L
        return try {
            val safeText = if (text.length > MAX_ENCODE_CHARS) {
                AppLog.w("Tokenizer") { "文本长度超过最大限制(${text.length} > $MAX_ENCODE_CHARS)，不计算速率" }
                return 0L
            } else {
                text.toString()
            }
            getEncoding().countTokens(safeText).toLong()
        } catch (t: Throwable) {
            AppLog.w("Tokenizer", throwable = t) { "StandardPerformanceTokenizer 分词异常" }
            0L
        }
    }

    /**
     * 工具调用的性能 Token 序列化：
     * 规范化拼接函数名与参数增量，统一计量。
     */
    fun formatToolCallText(name: String?, argsText: String?): String {
        val cleanName = name?.trim().orEmpty()
        val cleanArgs = argsText.orEmpty()
        return when {
            cleanName.isEmpty() -> cleanArgs
            cleanArgs.isEmpty() -> cleanName
            else -> "$cleanName:$cleanArgs"
        }
    }
}
