package com.yuzhiqiang.antigravity.ui.dialogs.policy

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicy
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.dialogs.provider.formatTokenDisplay

/**
 * 自定义模式下的输入单位模式 (Tokens 还是 百分比)
 */
enum class PolicyInputMode {
    TOKENS,
    PERCENT
}

internal class PolicyEditorFormState(
    val modelId: String,
    private val initialPolicy: ModelCompressionPolicy?,
    private val contextWindow: Long? = null,
    private val outputTokenLimit: Long? = null,
    val defaultPolicy: ModelCompressionPolicy = ModelCompressionPolicy.defaultForCustomModel(
        contextWindow = contextWindow,
        outputTokenLimit = minOf(16_384L, outputTokenLimit ?: 16_384L)
    )
) {
    val safeOutputReserve: Long = defaultPolicy.maxOutputTokens

    // 基础参数只用于创建自定义配置，不代表宿主的原生默认策略。
    private val seed = initialPolicy ?: defaultPolicy
    var selectedTab by mutableStateOf(detectPresetTab(initialPolicy, defaultPolicy))

    // 输入单位与文本状态
    var limitMode by mutableStateOf(PolicyInputMode.TOKENS)
    var thresholdMode by mutableStateOf(
        if (initialPolicy == null) PolicyInputMode.PERCENT else PolicyInputMode.TOKENS
    )

    var maxLimitText by mutableStateOf(seed.maxTokenLimit.toString())
    var thresholdText by mutableStateOf(
        if (initialPolicy == null) "54" else seed.tokenThreshold.toString()
    )

    var thresholdModeByPercent: Boolean
        get() = thresholdMode == PolicyInputMode.PERCENT
        set(value) {
            setThresholdInputMode(if (value) PolicyInputMode.PERCENT else PolicyInputMode.TOKENS)
        }

    var limitModeByPercent: Boolean
        get() = limitMode == PolicyInputMode.PERCENT
        set(value) {
            setLimitInputMode(if (value) PolicyInputMode.PERCENT else PolicyInputMode.TOKENS)
        }

    val isDefaultMode: Boolean get() = selectedTab == PolicyPresetTab.DEFAULT
    val isCustomMode: Boolean get() = selectedTab == PolicyPresetTab.CUSTOM

    val displayLimit: Long
        get() = when {
            selectedTab == PolicyPresetTab.DEFAULT -> defaultPolicy.maxTokenLimit
            limitMode == PolicyInputMode.PERCENT -> {
                val trimmed = maxLimitText.trim()
                if (!trimmed.all { it.isDigit() }) 0L
                else {
                    val pct = trimmed.toIntOrNull() ?: 0
                    if (pct <= 0 || pct > 100) 0L
                    else {
                        val base = contextWindow ?: 256_000L
                        ((base * pct.toLong()) / 100L).coerceAtLeast(0L)
                    }
                }
            }
            else -> parseTokenOrSuffix(maxLimitText) ?: 0L
        }

    val displayThreshold: Long
        get() = when {
            selectedTab == PolicyPresetTab.DEFAULT -> defaultPolicy.tokenThreshold
            thresholdMode == PolicyInputMode.PERCENT -> {
                val trimmed = thresholdText.trim()
                if (!trimmed.all { it.isDigit() }) 0L
                else {
                    val pct = trimmed.toIntOrNull() ?: 0
                    if (pct <= 0 || pct >= 100) 0L
                    else {
                        val base = displayLimit
                        ((base * pct.toLong()) / 100L).coerceAtLeast(0L)
                    }
                }
            }
            else -> parseTokenOrSuffix(thresholdText) ?: 0L
        }

    val hasChanges: Boolean get() = buildPolicyToSave() != initialPolicy

    fun selectPreset(tab: PolicyPresetTab) {
        selectedTab = tab
        if (tab.limitTokens != null && tab.thresholdTokens != null) {
            limitMode = PolicyInputMode.TOKENS
            thresholdMode = PolicyInputMode.TOKENS
            maxLimitText = tab.limitTokens.toString()
            thresholdText = tab.thresholdTokens.toString()
        }
    }

    fun isPresetAvailable(tab: PolicyPresetTab): Boolean {
        if (tab.limitTokens == null) return true
        val safeLimit = contextWindow?.minus(safeOutputReserve) ?: return true
        return tab.limitTokens <= safeLimit
    }

    fun setLimitInputMode(mode: PolicyInputMode) {
        if (limitMode == mode) return
        val currentLimit = displayLimit
        limitMode = mode
        maxLimitText = if (mode == PolicyInputMode.PERCENT) {
            val base = (contextWindow ?: 256_000L).toDouble()
            val pct = if (base > 0) kotlin.math.round((currentLimit / base) * 100).toInt() else 50
            pct.toString()
        } else {
            currentLimit.toString()
        }
    }

    fun setThresholdInputMode(mode: PolicyInputMode) {
        if (thresholdMode == mode) return
        val currentThresh = displayThreshold
        thresholdMode = mode
        thresholdText = if (mode == PolicyInputMode.PERCENT) {
            val base = displayLimit.toDouble()
            val pct = if (base > 0) kotlin.math.round((currentThresh / base) * 100).toInt() else 54
            pct.toString()
        } else {
            currentThresh.toString()
        }
    }

    fun updateThreshold(value: String) {
        selectedTab = PolicyPresetTab.CUSTOM
        val trimmed = value.trim()
        if (trimmed.contains("%")) {
            thresholdMode = PolicyInputMode.PERCENT
            thresholdText = trimmed.replace("%", "").trim()
            return
        }

        val parsedVal = parseTokenOrSuffix(trimmed)
        if (parsedVal != null && parsedVal > 100L) {
            thresholdMode = PolicyInputMode.TOKENS
            thresholdText = trimmed
        } else {
            thresholdText = trimmed
        }
    }

    fun updateLimit(value: String, autoSyncThreshold: Boolean = true) {
        selectedTab = PolicyPresetTab.CUSTOM
        val trimmed = value.trim()
        if (trimmed.contains("%")) {
            limitMode = PolicyInputMode.PERCENT
            maxLimitText = trimmed.replace("%", "").trim()
        } else {
            val parsedVal = parseTokenOrSuffix(trimmed)
            if (parsedVal != null && parsedVal > 100L && limitMode == PolicyInputMode.PERCENT) {
                limitMode = PolicyInputMode.TOKENS
            }
            maxLimitText = trimmed
        }

        if (autoSyncThreshold) {
            thresholdMode = PolicyInputMode.PERCENT
            thresholdText = "54"
        }
    }

    fun getLimitHelperText(): String {
        return if (contextWindow != null && contextWindow > 0) {
            if (limitMode == PolicyInputMode.TOKENS) {
                val pct = kotlin.math.round((displayLimit.toDouble() / contextWindow) * 1000) / 10.0
                "≈ $pct% 模型上下文窗口 (总计 ${formatCommaNumber(contextWindow)})"
            } else {
                "≈ ${formatCommaNumber(displayLimit)} Tokens (基于模型上下文)"
            }
        } else {
            "上下文窗口容量: ${formatCommaNumber(displayLimit)} Tokens"
        }
    }

    fun getThresholdHelperText(): String {
        return if (thresholdMode == PolicyInputMode.PERCENT) {
            val pctStr = thresholdText.ifBlank { "54" }
            "≈ ${formatCommaNumber(displayThreshold)} Tokens (容量上限的 $pctStr%)"
        } else {
            val pct = if (displayLimit > 0) {
                kotlin.math.round((displayThreshold.toDouble() / displayLimit) * 1000) / 10.0
            } else 0.0
            "≈ $pct% 上下文窗口容量 (${formatCommaNumber(displayLimit)} Tokens)"
        }
    }

    fun calculateValidationError(s: Strings): String? {
        if (isDefaultMode) return null
        val limit = displayLimit
        val threshold = displayThreshold
        val safeLimit = contextWindow?.minus(safeOutputReserve)
        return when {
            limit <= 0L -> s.policyLimitMustPositive
            threshold <= 0L -> s.policyThresholdMustPositive
            listOf(limit, threshold).any { it > MAX_TOKEN_VALUE } -> s.policyTokenValueTooLarge
            safeLimit != null && limit > safeLimit -> s.policyLimitExceedsSafeLimit(
                formatTokenDisplay(limit), formatTokenDisplay(safeLimit.coerceAtLeast(0L)),
                formatTokenDisplay(contextWindow ?: 0L), formatTokenDisplay(safeOutputReserve)
            )
            contextWindow != null && limit > contextWindow -> s.policyLimitExceedsContext(
                formatTokenDisplay(limit),
                formatTokenDisplay(contextWindow)
            )
            threshold >= limit -> s.policyThresholdExceedsLimit(formatTokenDisplay(threshold), formatTokenDisplay(limit))
            threshold > limit - safeOutputReserve -> s.policySumExceedsLimit(
                formatTokenDisplay(threshold + safeOutputReserve), formatTokenDisplay(limit)
            )
            else -> null
        }
    }

    fun buildPolicyToSave(): ModelCompressionPolicy? {
        if (isDefaultMode) return null
        return seed.copy(
            tokenThreshold = displayThreshold,
            maxTokenLimit = displayLimit,
            maxOutputTokens = safeOutputReserve,
            useLastPlannerModel = true,
            strategy = "CHECKPOINT_STRATEGY_SAME_MODEL"
        )
    }

    companion object {
        private const val MAX_TOKEN_VALUE = 4_294_967_295L

        fun parseTokenOrSuffix(text: String): Long? {
            val trimmed = text.trim().replace(",", "")
            if (trimmed.isBlank()) return null
            val lower = trimmed.lowercase()
            if (lower.endsWith("k")) {
                val num = lower.removeSuffix("k").toLongOrNull() ?: return null
                return if (num > Long.MAX_VALUE / 1000L) Long.MAX_VALUE else num * 1000L
            }
            if (lower.endsWith("m")) {
                val num = lower.removeSuffix("m").toLongOrNull() ?: return null
                return if (num > Long.MAX_VALUE / 1_000_000L) Long.MAX_VALUE else num * 1_000_000L
            }
            if (!trimmed.all { it.isDigit() }) return null
            return trimmed.toLongOrNull() ?: Long.MAX_VALUE
        }

        fun cleanModelDisplayName(modelDisplayName: String?, modelId: String): String {
            val raw = modelDisplayName?.takeIf { it.isNotBlank() } ?: modelId
            val cleaned = raw
                .replace(Regex("^p_[0-9a-zA-Z]+-"), "")
                .replace(Regex("^upstream-[0-9a-fA-F-]+-?"), "")
            return cleaned.ifBlank { raw }
        }

        fun detectPresetTab(
            policy: ModelCompressionPolicy?,
            defaultPolicy: ModelCompressionPolicy? = null
        ): PolicyPresetTab {
            if (policy == null || (defaultPolicy != null && policy == defaultPolicy)) return PolicyPresetTab.DEFAULT
            return listOf(
                PolicyPresetTab.K256,
                PolicyPresetTab.K384,
                PolicyPresetTab.K512,
                PolicyPresetTab.K640,
                PolicyPresetTab.K768,
                PolicyPresetTab.K896
            ).firstOrNull {
                policy.maxTokenLimit == it.limitTokens && policy.tokenThreshold == it.thresholdTokens
            } ?: PolicyPresetTab.CUSTOM
        }
    }
}

@Composable
internal fun rememberPolicyEditorFormState(
    modelId: String,
    initialPolicy: ModelCompressionPolicy?,
    contextWindow: Long?,
    outputTokenLimit: Long?,
    defaultPolicy: ModelCompressionPolicy? = null
): PolicyEditorFormState = remember(modelId, initialPolicy, contextWindow, outputTokenLimit, defaultPolicy) {
    val resolvedDefault = defaultPolicy ?: ModelCompressionPolicy.defaultForCustomModel(
        contextWindow = contextWindow,
        outputTokenLimit = outputTokenLimit
    )
    PolicyEditorFormState(
        modelId = modelId,
        initialPolicy = initialPolicy,
        contextWindow = contextWindow,
        outputTokenLimit = outputTokenLimit,
        defaultPolicy = resolvedDefault
    )
}
