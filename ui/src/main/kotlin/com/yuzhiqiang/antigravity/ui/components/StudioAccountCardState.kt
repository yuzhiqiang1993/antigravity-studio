package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.runtime.Immutable
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy

/**
 * 账号卡片状态数据模型，强类型收拢布尔标志、路由策略与运行时绑定的参数。
 */
@Immutable
data class AccountCardState(
    val isRefreshing: Boolean = false,
    val refreshFeedback: AccountOperationFeedback? = null,
    val switchFeedback: AccountOperationFeedback? = null,
    val isPrivacyMode: Boolean = false,
    val isIdeActive: Boolean = false,
    val isAppCliActive: Boolean = false,
    val isAppActive: Boolean = false,
    val isSwitching: Boolean = false,
    val isRelayServing: Boolean = false,
    val isHostSuspended: Boolean = false,
    val suspendedBadgeLabel: String? = null,
    val suspendedTooltip: String? = null,
    val strategy: AccountPoolRelayStrategy? = null,
    val boundSessionCount: Int = 0,
    val boundSessions: List<Pair<String, String>> = emptyList(),
    val isInPool: Boolean = false,
    val isActivelyServing: Boolean = false,
    val servingModelFamily: String? = null,
    val isGeminiActive: Boolean = false,
    val isClaudeActive: Boolean = false,
    val isDebugMode: Boolean = false,
    val urgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    val geminiUrgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    val claudeUrgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    val modelTab: com.yuzhiqiang.antigravity.ui.screens.AccountModelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI
) {
    val effectiveGeminiActive: Boolean
        get() = isGeminiActive || (isActivelyServing && !isClaudeActive && (servingModelFamily == null || servingModelFamily.contains("gemini", ignoreCase = true) || servingModelFamily == "mixed"))

    val effectiveClaudeActive: Boolean
        get() = isClaudeActive || (isActivelyServing && !isGeminiActive && (servingModelFamily?.contains("claude", ignoreCase = true) == true || servingModelFamily == "mixed"))

    val isDualModelServing: Boolean
        get() = (effectiveGeminiActive && effectiveClaudeActive) || (isActivelyServing && servingModelFamily == "mixed")

    /**
     * 判断账号在当前选中的模型 Tab 视角下是否正在活跃服务。
     * 若账号仅在服务 Gemini，但在 Claude Tab 视角下，该属性为 false（不显示跑马灯和使用中态）。
     */
    val isServingInCurrentTab: Boolean
        get() = isActivelyServing && when (modelTab) {
            com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI -> effectiveGeminiActive
            com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE -> effectiveClaudeActive
        }
}

/**
 * 账号卡片用户交互事件回调集合。
 */
@Immutable
data class AccountCardActions(
    val onSetActive: () -> Unit,
    val onRefresh: () -> Unit,
    val onCopyToken: () -> Unit,
    val onDelete: () -> Unit,
    val onCopyEmail: (() -> Unit)? = null,
    val onResetToHost: (() -> Unit)? = null,
    val onConfigureProxy: (() -> Unit)? = null,
    val onNavigateToSession: ((String) -> Unit)? = null,
    val onManageTags: (() -> Unit)? = null,
    val onSelectTag: ((String) -> Unit)? = null,
    val onWake: (() -> Unit)? = null
)
