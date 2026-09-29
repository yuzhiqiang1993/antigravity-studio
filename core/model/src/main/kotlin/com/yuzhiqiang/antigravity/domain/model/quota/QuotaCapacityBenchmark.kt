package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import kotlinx.serialization.Serializable
import java.util.Locale

/**
 * 单个配额窗口槽位的容量估算（绝对 Token 数与等效 API 账单金额）
 */
@Serializable
data class WindowCapacityEstimate(
    val window: QuotaWindow,
    val windowName: String,
    val totalTokens: Long,
    val remainingTokens: Long,
    val remainingFraction: Double,
    val percentage: Int,
    val totalCostUsd: Double,
    val remainingCostUsd: Double,
    val resetTimeIso: String? = null,
    val resetTimeEpochSeconds: Long? = null
)

/**
 * 模型族（Gemini / Claude）的容量与价值综合诊断报告
 */
@Serializable
data class FamilyCapacityReport(
    val family: String,
    val displayName: String,
    val tier: AccountTier,
    val benchmarkModelName: String,
    val blendedPricePerMillionUsd: Double,
    val fiveHourEstimate: WindowCapacityEstimate?,
    val weeklyEstimate: WindowCapacityEstimate?
) {
    /** 快捷摘要：例如 "~32 万 | ~$1.73" (中文) 或 "~320k | ~$1.73" (英文) */
    fun compactSummary(isChinese: Boolean = false): String {
        val target = fiveHourEstimate ?: weeklyEstimate ?: return ""
        val tokenStr = formatTokensCompact(target.remainingTokens, isChinese)
        val costStr = formatCostCompact(target.remainingCostUsd)
        return "~$tokenStr | ~$costStr"
    }

    companion object {
        fun formatTokensCompact(tokens: Long, isChinese: Boolean = false): String {
            val safe = tokens.coerceAtLeast(0L)
            if (isChinese) {
                return when {
                    safe >= 100_000_000L -> {
                        val yi = safe / 100_000_000.0
                        String.format(Locale.US, "%.2f", yi).trimEnd('0').trimEnd('.') + " 亿"
                    }
                    safe >= 10_000L -> {
                        val wan = safe / 10_000.0
                        String.format(Locale.US, "%.2f", wan).trimEnd('0').trimEnd('.') + " 万"
                    }
                    else -> safe.toString()
                }
            }
            return when {
                safe >= 100_000_000L -> String.format(Locale.US, "%.1fM", safe / 1_000_000.0)
                safe >= 1_000_000L -> {
                    val m = safe / 1_000_000.0
                    val pattern = if (m >= 10.0) "%.1f" else "%.2f"
                    String.format(Locale.US, pattern, m).trimEnd('0').trimEnd('.') + "M"
                }
                safe >= 1_000L -> {
                    val k = safe / 1_000.0
                    if (k >= 100.0) "${k.toInt()}k" else String.format(Locale.US, "%.1f", k).trimEnd('0').trimEnd('.') + "k"
                }
                else -> safe.toString()
            }
        }

        fun formatCostCompact(costUsd: Double): String {
            val safe = if (costUsd.isFinite()) costUsd.coerceAtLeast(0.0) else 0.0
            return when {
                safe < 0.01 -> "$0"
                safe < 1.0 -> String.format(Locale.US, "$%.2f", safe)
                safe < 10.0 -> String.format(Locale.US, "$%.2f", safe)
                else -> String.format(Locale.US, "$%.1f", safe)
            }
        }
    }
}

/**
 * 账号配额容量基准与官方 API 价值折算引擎
 */
object QuotaCapacityBenchmark {

    /**
     * 各模型族的基准参数配置
     */
    data class BenchmarkSpec(
        val benchmarkModelName: String,
        val fiveHourBaseTokens: Long,
        val blendedPricePerMillionUsd: Double
    )

    // 基准参数字典 (以 Google AI Pro 账号为 1.0x 标杆)
    private val CLAUDE_PRO_SPEC = BenchmarkSpec(
        benchmarkModelName = "Claude 3.7 Sonnet",
        fiveHourBaseTokens = 400_000L,
        blendedPricePerMillionUsd = 5.40 // 官方输入 $3/M, 输出 $15/M (8:2 典型编码分布)
    )

    private val GEMINI_PRO_SPEC = BenchmarkSpec(
        benchmarkModelName = "Gemini 2.5 Pro",
        fiveHourBaseTokens = 2_000_000L,
        blendedPricePerMillionUsd = 2.00 // 官方输入 $1.25/M, 输出 $5/M (8:2 典型编码分布)
    )

    /**
     * 根据账号订阅层级计算相对于 Pro 的容量倍率
     */
    fun tierMultiplier(tier: AccountTier): Double = when (tier) {
        AccountTier.ULTRA -> 3.0
        AccountTier.ENTERPRISE -> 2.5
        AccountTier.PRO -> 1.0
        AccountTier.FREE -> 0.25
    }

    /**
     * 计算指定模型族的容量与账单价值诊断报告
     */
    fun estimateCapacity(
        group: QuotaGroup,
        tier: AccountTier = AccountTier.PRO
    ): FamilyCapacityReport {
        val familyKey = group.family.lowercase()
        val isClaude = familyKey == "claude" || group.label.contains("claude", ignoreCase = true)
        val baseSpec = if (isClaude) CLAUDE_PRO_SPEC else GEMINI_PRO_SPEC
        val multiplier = tierMultiplier(tier)

        val fiveHourTotalTokens = (baseSpec.fiveHourBaseTokens * multiplier).toLong()
        val weeklyTotalTokens = (fiveHourTotalTokens / AccountQuotaSnapshot.WEEKLY_TO_FIVE_HOUR_RATIO).toLong()

        val costPerToken = baseSpec.blendedPricePerMillionUsd / 1_000_000.0

        val fiveHourBucket = group.buckets.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
            ?: group.buckets.firstOrNull()

        val weeklyBucket = group.buckets.firstOrNull { it.window == QuotaWindow.WEEKLY }
            ?: group.buckets.getOrNull(1)

        val fiveHourEstimate = fiveHourBucket?.let { bucket ->
            val fraction = bucket.remainingFraction.coerceIn(0.0, 1.0)
            val remainingTokens = (fiveHourTotalTokens * fraction).toLong()
            val totalCost = fiveHourTotalTokens * costPerToken
            val remainingCost = remainingTokens * costPerToken
            WindowCapacityEstimate(
                window = QuotaWindow.FIVE_HOUR,
                windowName = "五小时额度",
                totalTokens = fiveHourTotalTokens,
                remainingTokens = remainingTokens,
                remainingFraction = fraction,
                percentage = bucket.percentage,
                totalCostUsd = totalCost,
                remainingCostUsd = remainingCost,
                resetTimeIso = bucket.resetTimeIso,
                resetTimeEpochSeconds = bucket.resetTimeEpochSeconds
            )
        }

        val weeklyEstimate = weeklyBucket?.let { bucket ->
            val fraction = bucket.remainingFraction.coerceIn(0.0, 1.0)
            val remainingTokens = (weeklyTotalTokens * fraction).toLong()
            val totalCost = weeklyTotalTokens * costPerToken
            val remainingCost = remainingTokens * costPerToken
            WindowCapacityEstimate(
                window = QuotaWindow.WEEKLY,
                windowName = "周额度",
                totalTokens = weeklyTotalTokens,
                remainingTokens = remainingTokens,
                remainingFraction = fraction,
                percentage = bucket.percentage,
                totalCostUsd = totalCost,
                remainingCostUsd = remainingCost,
                resetTimeIso = bucket.resetTimeIso,
                resetTimeEpochSeconds = bucket.resetTimeEpochSeconds
            )
        }

        return FamilyCapacityReport(
            family = if (isClaude) "claude" else "gemini",
            displayName = group.displayName,
            tier = tier,
            benchmarkModelName = baseSpec.benchmarkModelName,
            blendedPricePerMillionUsd = baseSpec.blendedPricePerMillionUsd,
            fiveHourEstimate = fiveHourEstimate,
            weeklyEstimate = weeklyEstimate
        )
    }
}
