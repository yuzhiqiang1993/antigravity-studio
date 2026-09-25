package com.yuzhiqiang.antigravity.domain.model.quota

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
enum class QuotaWindow {
    @SerialName("5h")
    FIVE_HOUR,

    @SerialName("weekly")
    WEEKLY,

    @SerialName("daily")
    DAILY,

    @SerialName("unknown")
    UNKNOWN
}

/**
 * 单个模型或模型族的配额槽位
 */
@Serializable
data class ModelQuotaInfo(
    val id: String,
    val displayName: String,
    val family: String? = null, // claude, gemini, gpt
    val window: QuotaWindow = QuotaWindow.FIVE_HOUR,
    /**
     * 剩余额度比例 (0.0 ~ 1.0)
     */
    val remainingFraction: Double = 1.0,
    /**
     * 剩余额度百分比 (0 ~ 100)
     */
    val percentage: Int = kotlin.math.round(remainingFraction * 100).toInt().coerceIn(0, 100),
    /**
     * 额度重置时间 ISO 字符串
     */
    val resetTimeIso: String? = null,
    /**
     * 重置时间戳 (秒级)
     */
    val resetTimeEpochSeconds: Long? = null,
    val isExhausted: Boolean = remainingFraction <= 0.0
) {
    /**
     * 计算距重置剩余秒数
     */
    fun secondsUntilReset(): Long? {
        val resetSec = resetTimeEpochSeconds ?: return null
        val nowSec = System.currentTimeMillis() / 1000L
        return (resetSec - nowSec).coerceAtLeast(0L)
    }
}
