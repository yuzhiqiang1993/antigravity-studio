package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import kotlinx.serialization.Serializable

@Serializable
data class QuotaGroup(
    val family: String, // claude, gemini
    val label: String,
    val displayName: String,
    val buckets: List<ModelQuotaInfo> = emptyList()
)

/**
 * 账号配额全量快照
 */

@Serializable
data class AccountQuotaSnapshot(
    val accountId: String,
    val email: String,
    val fetchedAt: Long = System.currentTimeMillis(),
    val tierName: String? = null,
    val tier: AccountTier = AccountTier.FREE,
    val isPro: Boolean = false,
    val proChannelTier: AccountProChannelTier = AccountProChannelTier.FREE,
    val aiCredits: Double? = null,
    val models: List<ModelQuotaInfo> = emptyList(),
    val groups: List<QuotaGroup> = emptyList(),
    val isForbidden: Boolean = false,
    val isError: Boolean = false,
    val errorMessage: String? = null
) {

    /**
     * 实际生效的 Pro 渠道分级（具备旧版本快照反序列化向后兼容回退能力）
     */
    val effectiveProChannelTier: AccountProChannelTier
        get() {
            if (proChannelTier == AccountProChannelTier.PROMO_GEMINI_ONLY) return AccountProChannelTier.PROMO_GEMINI_ONLY
            if (proChannelTier == AccountProChannelTier.COMMERCIAL_PAID || proChannelTier == AccountProChannelTier.PROMO_EXPIRING) {
                return AccountProChannelTier.COMMERCIAL_PAID
            }
            if (!isPro && tier != AccountTier.PRO) return AccountProChannelTier.FREE
            if (groups.isNotEmpty() && groups.none { it.family.equals("claude", ignoreCase = true) }) {
                return AccountProChannelTier.PROMO_GEMINI_ONLY
            }
            return AccountProChannelTier.COMMERCIAL_PAID
        }

    /**
     * 查找 Claude 模型族（如 Sonnet / Opus）主力 5 小时配额。
     */
    fun claudeQuota(): ModelQuotaInfo? {
        val claudeGroups = groups.filter { it.family.equals("claude", ignoreCase = true) }
        if (claudeGroups.isNotEmpty()) {
            return claudeGroups.flatMap { it.buckets }.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
                ?: claudeGroups.flatMap { it.buckets }.firstOrNull()
        }
        if (groups.isEmpty()) {
            return models.firstOrNull { (it.id.contains("claude-3-7") || it.id.contains("claude-3.7")) && it.window == QuotaWindow.FIVE_HOUR }
                ?: models.firstOrNull { it.id.contains("claude") && it.window == QuotaWindow.FIVE_HOUR }
                ?: models.firstOrNull { it.family?.equals("claude", ignoreCase = true) == true }
        }
        return null
    }

    /**
     * 查找 Gemini Pro 规格主力 5 小时配额。
     */
    fun geminiProQuota(): ModelQuotaInfo? {
        val geminiGroups = groups.filter { it.family.equals("gemini", ignoreCase = true) }
        if (geminiGroups.isNotEmpty()) {
            return geminiGroups.flatMap { it.buckets }.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
                ?: geminiGroups.flatMap { it.buckets }.firstOrNull()
        }
        return models.firstOrNull { (it.id.contains("gemini-2.5-pro") || it.id.contains("gemini-2-pro")) && it.window == QuotaWindow.FIVE_HOUR }
            ?: models.firstOrNull { it.id.contains("pro") && it.family == "gemini" && it.window == QuotaWindow.FIVE_HOUR }
            ?: groups.firstOrNull { it.family == "gemini" }?.buckets?.firstOrNull()
    }

    /**
     * 查找 Gemini Flash 规格主力 5 小时配额。
     */
    fun geminiFlashQuota(): ModelQuotaInfo? {
        val geminiGroups = groups.filter { it.family.equals("gemini", ignoreCase = true) }
        if (geminiGroups.isNotEmpty()) {
            return geminiGroups.flatMap { it.buckets }.firstOrNull { it.displayName.contains("flash", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR }
                ?: geminiGroups.flatMap { it.buckets }.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
                ?: geminiGroups.flatMap { it.buckets }.firstOrNull()
        }
        return models.firstOrNull { (it.id.contains("gemini-2.5-flash") || it.id.contains("gemini-2-flash")) && it.window == QuotaWindow.FIVE_HOUR }
            ?: models.firstOrNull { it.id.contains("flash") && (it.family == "gemini" || it.family == null) && it.window == QuotaWindow.FIVE_HOUR }
            ?: groups.firstOrNull { it.family == "gemini" }?.buckets?.firstOrNull()
    }

    /**
     * 获取用于快捷展示的重点模型配额列表
     */
    fun primaryQuotas(): List<ModelQuotaInfo> {
        val result = mutableListOf<ModelQuotaInfo>()
        claudeQuota()?.let { result.add(it) }
        geminiProQuota()?.let { result.add(it) }
        geminiFlashQuota()?.let { result.add(it) }
        if (result.isEmpty() && models.isNotEmpty()) {
            result.addAll(models.take(3))
        }
        return result.distinctBy { it.id }
    }

    /**
     * 查找所有模型族的周配额槽位（如 Gemini 周额度、Claude 周额度）
     */
    fun weeklyQuotas(): List<ModelQuotaInfo> {
        val fromGroups = groups.flatMap { it.buckets }.filter { it.window == QuotaWindow.WEEKLY }
        if (fromGroups.isNotEmpty()) return fromGroups.distinctBy { it.id }
        val fromModels = models.filter { it.window == QuotaWindow.WEEKLY }
        if (fromModels.isNotEmpty()) return fromModels.distinctBy { it.id }
        return emptyList()
    }

    /**
     * 获取用于接力健康度检查与余量仲裁的受控配额列表（包含 5 小时主力模型配额与各模型族周配额）
     */
    fun relayCheckQuotas(): List<ModelQuotaInfo> {
        val result = mutableListOf<ModelQuotaInfo>()
        result.addAll(primaryQuotas())
        result.addAll(weeklyQuotas())
        return result.distinctBy { it.id }
    }

    /**
     * 根据模型族 (gemini / claude) 查找对应的周额度槽位
     */
    fun weeklyQuotaForFamily(family: String): ModelQuotaInfo? {
        val targetFamily = family.lowercase()
        // 1. 优先从所有匹配族的 groups buckets 中提取
        val fromGroups = groups.filter { it.family.equals(targetFamily, ignoreCase = true) }
            .flatMap { it.buckets }
            .filter { it.window == QuotaWindow.WEEKLY }
        if (fromGroups.isNotEmpty()) {
            return fromGroups.minWithOrNull(
                compareBy<ModelQuotaInfo> { if (it.isExhausted) 0.0 else it.remainingFraction }
                    .thenBy { it.resetTimeEpochSeconds ?: Long.MAX_VALUE }
            )
        }

        // 2. 从 models 中提取（显式声明了其他 family 的模型绝不因 id 包含关键字而跨族串味）
        return models.filter {
            (it.family?.equals(targetFamily, ignoreCase = true) == true ||
                    (it.family.isNullOrBlank() && it.id.contains(targetFamily, ignoreCase = true))) &&
                    it.window == QuotaWindow.WEEKLY
        }.minWithOrNull(
            compareBy<ModelQuotaInfo> { if (it.isExhausted) 0.0 else it.remainingFraction }
                .thenBy { it.resetTimeEpochSeconds ?: Long.MAX_VALUE }
        )
    }

    /**
     * 根据模型族 (gemini / claude) 查找对应的 5 小时额度槽位列表
     */
    fun fiveHourQuotasForFamily(family: String, specificModelId: String? = null): List<ModelQuotaInfo> {
        val targetFamily = family.lowercase()
        val result = mutableListOf<ModelQuotaInfo>()

        // 1. 优先从所有属于该族的 groups 中提取真实的 5 小时配额桶（无论 Claude 还是 Gemini，官方双窗口配额均由 groups 统一权威管理）
        val matchingGroups = groups.filter { it.family.equals(targetFamily, ignoreCase = true) }
        if (matchingGroups.isNotEmpty()) {
            val fiveHourBuckets = matchingGroups.flatMap { it.buckets }.filter { it.window == QuotaWindow.FIVE_HOUR }
            if (fiveHourBuckets.isNotEmpty()) {
                return fiveHourBuckets.distinctBy { it.id }
            }
        }

        // 2. 若 groups 中无该族的 5 小时 bucket（如精简测试环境仅 mock 了 models），回退至从 models 中匹配
        if (!specificModelId.isNullOrBlank()) {
            val cleanSpecific = specificModelId.removePrefix("models/").trim()
            val exactModel = models.firstOrNull {
                it.window == QuotaWindow.FIVE_HOUR &&
                        (it.id.equals(specificModelId, ignoreCase = true) ||
                                it.id.removePrefix("models/").equals(cleanSpecific, ignoreCase = true))
            }
            if (exactModel != null) {
                return listOf(exactModel)
            }

            // 若 models 中没有精确匹配，根据模型类型定向到对应配额槽位
            if (targetFamily == "gemini") {
                if (cleanSpecific.contains("flash", ignoreCase = true)) {
                    geminiFlashQuota()?.let { return listOf(it) }
                } else if (cleanSpecific.contains("pro", ignoreCase = true)) {
                    geminiProQuota()?.let { return listOf(it) }
                }
            } else if (targetFamily == "claude") {
                claudeQuota()?.takeIf { it.window == QuotaWindow.FIVE_HOUR }?.let { return listOf(it) }
            }
        }

        // 3. 回退提取该族的重点模型或 models 中属于该族的 5 小时模型
        if (targetFamily == "gemini") {
            geminiProQuota()?.takeIf { it.family == null || it.family.equals("gemini", ignoreCase = true) }?.let { result.add(it) }
            geminiFlashQuota()?.takeIf { it.family == null || it.family.equals("gemini", ignoreCase = true) }?.let { result.add(it) }
        } else if (targetFamily == "claude") {
            claudeQuota()?.takeIf { it.window == QuotaWindow.FIVE_HOUR }?.let { result.add(it) }
        }

        models.filter {
            (it.family?.equals(targetFamily, ignoreCase = true) == true ||
                    (it.family.isNullOrBlank() && it.id.contains(targetFamily, ignoreCase = true))) &&
                    it.window == QuotaWindow.FIVE_HOUR
        }.let { result.addAll(it) }

        // 若存在真正的 5 小时配额槽位，严格排除任何非 5 小时配额（如周配额泄露）
        val hasRealFiveHour = result.any { it.window == QuotaWindow.FIVE_HOUR }
        val filtered = if (hasRealFiveHour) {
            result.filter { it.window == QuotaWindow.FIVE_HOUR }
        } else {
            result
        }
        return filtered.distinctBy { it.id }
    }

    /**
     * 针对指定模型族（gemini 或 claude）按“先周额度，周额度满足再判断 5 小时额度”的严格优先级检查受限情况。
     * 若任意槽位低于阈值或已耗尽，返回触发该受限的 ModelQuotaInfo；若全部充裕健康，返回 null。
     */
    fun findBelowThresholdQuota(
        thresholdPercent: Int,
        targetFamily: String? = null,
        specificModelId: String? = null
    ): ModelQuotaInfo? {
        if (thresholdPercent < 0) return null
        val thresholdFraction = thresholdPercent / 100.0

        fun isLow(quota: ModelQuotaInfo): Boolean {
            val fraction = quota.remainingFraction
            return quota.isExhausted || quota.percentage <= thresholdPercent || !fraction.isFinite() || fraction !in 0.0..1.0 || fraction <= thresholdFraction
        }

        val families = if (targetFamily != null) {
            listOf(targetFamily.lowercase())
        } else {
            listOf("gemini", "claude")
        }

        for (family in families) {
            val weekly = weeklyQuotaForFamily(family)
            val fiveHours = fiveHourQuotasForFamily(family, if (family == targetFamily) specificModelId else null)

            // 如果明确指定了模型族，但该账号完全没有任何该族的配额槽位（例如无 Claude 权限/无 Claude 配额），
            // 严禁穿透判定为健康，必须直接返回受限/耗尽标记！
            if (targetFamily != null && weekly == null && fiveHours.isEmpty()) {
                return ModelQuotaInfo(
                    id = specificModelId ?: family,
                    displayName = family,
                    family = family,
                    isExhausted = true,
                    percentage = 0,
                    remainingFraction = 0.0
                )
            }

            // 步骤 1：优先判断周额度 (Weekly Quota)
            // 周额度执行“用光为止”策略，只有真正耗尽 (<= 0% / isExhausted) 时才拦截，不受 5 小时警戒线提前截断
            if (weekly != null && (weekly.isExhausted || weekly.percentage <= 0 || weekly.remainingFraction <= 0.0)) {
                return weekly
            }

            // 步骤 2：周额度未耗尽，再按 5 小时警戒线判断 5 小时额度 (5-Hour Quota)
            val lowFiveHour = fiveHours.firstOrNull { isLow(it) }
            if (lowFiveHour != null) {
                return lowFiveHour
            }
        }

        // 若未指定具体族，兜底检查其余重点模型
        if (targetFamily == null) {
            val lowPrimary = primaryQuotas().firstOrNull { isLow(it) }
            if (lowPrimary != null) return lowPrimary
        }

        return null
    }

    /**
     * 获取指定模型族下的所有受控配额槽位（周额度置前，5 小时置后），用于余量评估与排序
     */
    fun relevantQuotasForFamily(family: String?, specificModelId: String? = null): List<ModelQuotaInfo> {
        if (family == null) return relayCheckQuotas()
        val result = mutableListOf<ModelQuotaInfo>()
        weeklyQuotaForFamily(family)?.let { result.add(it) }
        result.addAll(fiveHourQuotasForFamily(family, specificModelId))
        return result.distinctBy { it.id }
    }

    fun resolveModelFamily(modelId: String?): String? = Companion.resolveModelFamily(modelId)

    companion object {
        /**
         * 根据模型 ID 解析其归属模型族 (gemini / claude)
         */
        fun resolveModelFamily(modelId: String?): String? {
            if (modelId.isNullOrBlank()) return null
            val lower = modelId.lowercase()
            return when {
                lower.contains("claude") || lower.contains("anthropic") || lower.contains("gpt") || lower.contains("3p") ||
                        lower.contains("sonnet") || lower.contains("opus") || lower.contains("haiku") -> "claude"
                lower.contains("gemini") || lower.contains("gemma") || lower.contains("gecko") -> "gemini"
                else -> null
            }
        }
    }

    /**
     * 规范化展示用的模型族配额分组（完全对齐 Cockpit 插件的 Gemini/Claude 5h/Weekly 结构，且保证 Gemini 优先置顶）
     */
    fun normalizedDisplayGroups(): List<QuotaGroup> {
        val list = if (groups.isNotEmpty()) {
            groups
        } else {
            val result = mutableListOf<QuotaGroup>()
            val geminiModels = models.filter { it.family == "gemini" || it.id.contains("gemini") }
            val claudeModels = models.filter { it.family == "claude" || it.id.contains("claude") || it.id.contains("gpt") }

            if (geminiModels.isNotEmpty()) {
                val fiveHour = geminiModels.firstOrNull { it.window == QuotaWindow.FIVE_HOUR } ?: geminiModels.first()
                val weekly = geminiModels.firstOrNull { it.window == QuotaWindow.WEEKLY }
                    ?: fiveHour.copy(id = "gemini-weekly", displayName = "周额度", window = QuotaWindow.WEEKLY)
                result.add(
                    QuotaGroup(
                        family = "gemini",
                        label = "Gemini",
                        displayName = "Gemini 模型",
                        buckets = listOf(
                            fiveHour.copy(displayName = "五小时额度", window = QuotaWindow.FIVE_HOUR),
                            weekly.copy(displayName = "周额度", window = QuotaWindow.WEEKLY)
                        )
                    )
                )
            }

            if (claudeModels.isNotEmpty()) {
                val fiveHour = claudeModels.firstOrNull { it.window == QuotaWindow.FIVE_HOUR } ?: claudeModels.first()
                val weekly = claudeModels.firstOrNull { it.window == QuotaWindow.WEEKLY }
                    ?: fiveHour.copy(id = "claude-weekly", displayName = "周额度", window = QuotaWindow.WEEKLY)
                result.add(
                    QuotaGroup(
                        family = "claude",
                        label = "Claude",
                        displayName = "Claude 模型",
                        buckets = listOf(
                            fiveHour.copy(displayName = "五小时额度", window = QuotaWindow.FIVE_HOUR),
                            weekly.copy(displayName = "周额度", window = QuotaWindow.WEEKLY)
                        )
                    )
                )
            }

            result
        }

        // 严格排序：Gemini 在前 (0)，Claude 在后 (1)
        return list.sortedBy { if (it.family == "gemini") 0 else 1 }
    }

}

/**
 * 快照错误消息是否具有明确的网络超时或连接异常特征
 */
val AccountQuotaSnapshot?.isNetworkError: Boolean
    get() {
        if (this == null) return false
        val msg = errorMessage ?: return false
        return msg.contains("timed out", ignoreCase = true) ||
                msg.contains("timeout", ignoreCase = true) ||
                msg.contains("ConnectException", ignoreCase = true) ||
                msg.contains("UnknownHost", ignoreCase = true) ||
                msg.contains("Connection refused", ignoreCase = true)
    }

/**
 * 快照错误消息是否具有明确的 401 凭据失效特征
 */
val AccountQuotaSnapshot?.isCredentialExpired: Boolean
    get() {
        if (this == null) return false
        val msg = errorMessage ?: return false
        return msg.contains("401", ignoreCase = true) ||
                msg.contains("Unauthorized", ignoreCase = true) ||
                msg.contains("invalid_grant", ignoreCase = true) ||
                msg.contains("token expired", ignoreCase = true) ||
                msg.contains("Token 已失效", ignoreCase = true) ||
                msg.contains("token revoked", ignoreCase = true)
    }

/**
 * 账号凭据是否已失效：账号持久化状态为 [AccountStatus.EXPIRED]，或配额快照呈现 401 特征。
 *
 * 凭据失效的账号无法继续拉取配额，也不再具备调度资格，需从账号池中排除并后置展示。
 */
fun AccountInfo.isCredentialExpired(snapshot: AccountQuotaSnapshot?): Boolean =
    status == AccountStatus.EXPIRED || snapshot.isCredentialExpired

/**
 * 快照是否属于真正的 Google 账号风控挑战/待验证状态（排除网络超时降级与凭据失效）
 */
val AccountQuotaSnapshot?.isPendingVerification: Boolean
    get() {
        if (this == null || !isForbidden) return false
        return !isNetworkError && !isCredentialExpired
    }
