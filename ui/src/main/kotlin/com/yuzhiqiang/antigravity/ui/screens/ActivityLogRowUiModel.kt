package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.runtime.Immutable
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.displayTotalTokens
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.routing.RouteAttributionFormatter
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.utils.LatencyTier
import com.yuzhiqiang.antigravity.ui.utils.activityCostTooltip
import com.yuzhiqiang.antigravity.ui.utils.activityTokenDetails
import com.yuzhiqiang.antigravity.ui.utils.formatActivityCost
import com.yuzhiqiang.antigravity.ui.utils.formatActivityTokens
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import com.yuzhiqiang.antigravity.ui.utils.formatLogTimestamp
import com.yuzhiqiang.antigravity.ui.utils.getDurationLatencyTier
import com.yuzhiqiang.antigravity.ui.utils.getFirstTokenLatencyTier

/**
 * 活动日志列表行表现层不可变 UI 模型。
 *
 * 遵循 `/kmp-spec` 与 UDF 单向数据流规范，将拥有 50+ 字段的数据实体 [ActivityLog]
 * 在渲染前预先计算并扁平化为完全不可变的轻量数据结构，消除每帧重组时频繁执行的字符串格式化、
 * 路由策略推导、脱敏正则与时间戳切分计算，并为 Compose 编译器提供稳定的 Smart Recomposition 跳过优化。
 */
@Immutable
data class ActivityLogRowUiModel(
    val id: String,
    val statusCode: Int,
    val isPending: Boolean,
    val isCancelled: Boolean,
    val isSuccess: Boolean,
    val statusTone: BadgeTone,
    val statusText: String,
    val executionWorkingText: String?,
    val executionWorkingTone: BadgeTone?,
    val isExecutionWorking: Boolean,
    val path: String,
    val subtitleText: String,
    val upstreamModel: String? = null,
    val isUpstreamModelReported: Boolean = false,
    val mainTime: String,
    val millisPart: String,
    val endpointBadge: ActivityEndpointUiModel,
    val clientSource: String?,
    val accountBadge: ActivityAccountBadgeUiModel?,
    val sessionId: String?,
    val firstTokenText: String?,
    val firstTokenTier: LatencyTier?,
    val firstTokenTooltip: String?,
    val durationText: String?,
    val durationTier: LatencyTier?,
    val totalTokensText: String?,
    val tokensTooltip: String?,
    val costText: String?,
    val costTooltip: String?,
    val errorMessage: String?
)

/**
 * 端点与 Agent 动作徽章不可变 UI 模型。
 */
@Immutable
data class ActivityEndpointUiModel(
    val displayName: String,
    val visualCategory: ActivityEndpointVisualCategory,
    val isPending: Boolean,
    val retryBadgeText: String? = null
)

/**
 * 端点视觉样式分类枚举，用于驱动颜色、背景与图标分配。
 */
enum class ActivityEndpointVisualCategory {
    COMPRESSION_TASK,
    TITLE_GEN,
    TERMINAL_CLASSIFIER,
    WEB_SEARCH,
    COMMAND_EXEC,
    CODE_EDIT,
    CODE_SEARCH,
    FILE_READ,
    SUBAGENT,
    CUSTOM_TOOL,
    AI_CHAT,
    DEFAULT
}

/**
 * 账号与路由策略徽章不可变 UI 模型。
 */
@Immutable
data class ActivityAccountBadgeUiModel(
    val displayEmail: String,
    val strategyPrefix: String,
    val tooltipText: String,
    val strategy: AccountPoolRelayStrategy?,
    val isDifferentAccount: Boolean
)

/**
 * 将 [ActivityLog] 转换为表现层不可变数据模型 [ActivityLogRowUiModel]。
 */
fun ActivityLog.toUiModel(
    s: Strings,
    isPrivacyMode: Boolean = false,
    execution: ActivityExecutionState? = null,
    cost: ActivityCostEstimate? = null
): ActivityLogRowUiModel {
    val requestPending = execution?.requestPending ?: this.isPending
    val isSuccess = this.statusCode in 200..399
    val isCancelled = this.errorSource == "REQUEST_CANCELLED"

    val statusTone = when {
        requestPending -> BadgeTone.INFO
        isCancelled -> BadgeTone.NEUTRAL
        this.statusCode in 200..299 -> BadgeTone.SUCCESS
        this.statusCode in 300..499 -> BadgeTone.WARNING
        else -> BadgeTone.ERROR
    }

    val statusText = when {
        requestPending -> s.activityPending
        isCancelled -> s.activityRequestCancelled
        else -> "${this.statusCode}"
    }

    val executionWorkingText = if (!requestPending && execution != null && this.statusCode < 400) {
        if (execution.status == SessionTurnStatus.WORKING) s.activityExecutionWorking else s.accountsSessionStateUnknown
    } else null

    val executionWorkingTone = if (!requestPending && execution != null && this.statusCode < 400) {
        if (execution.status == SessionTurnStatus.WORKING) BadgeTone.INFO else BadgeTone.NEUTRAL
    } else null

    val isExecutionWorking = !requestPending && execution != null && this.statusCode < 400 && execution.status == SessionTurnStatus.WORKING

    // 格式化时间与毫秒拆分
    val formattedTime = formatLogTimestamp(this.timestamp)
    val dotIndex = formattedTime.indexOf('.')
    val (mainTime, millisPart) = if (dotIndex != -1) {
        formattedTime.substring(0, dotIndex) to formattedTime.substring(dotIndex)
    } else {
        formattedTime to ""
    }

    // 副标题与模型名称
    val modelLabel = this.modelIdentity?.detailedDisplayName ?: this.modelIdentity?.displayName ?: this.modelIdentity?.primaryModelId
    val subtitleText = when {
        modelLabel != null && !this.isOfficialPassthrough ->
            "${this.providerName ?: s.activityUnknownProvider} / $modelLabel"
        modelLabel != null -> modelLabel
        this.isOfficialPassthrough -> s.activityPassthrough
        else -> this.providerName.orEmpty()
    }

    // 上游实际模型型号与确认状态提取 (严格仅在上游厂商真实回执且与运行/请求模型不同时展示，与调度栏策略保持一致)
    val identity = this.modelIdentity
    val requestedModelId = identity?.requestedModelId
    val runtimeModelId = (identity?.catalogModelId ?: identity?.runtimeModelId ?: identity?.variantId ?: identity?.providerModelId)
        ?.trim()
        ?.removePrefix("official-variant:")
        ?.removePrefix("official-binding:")
        ?.removePrefix("variant:")
        ?.removePrefix("binding:")
        ?.removePrefix("catalog:")
        ?.removePrefix("runtime:")
        ?.removePrefix("models/")
    val responseModel = identity?.responseModelId?.trim()?.takeIf { it.isNotEmpty() }
    val upstreamModel = responseModel?.takeIf { resp ->
        !resp.equals(runtimeModelId, ignoreCase = true) &&
            !resp.equals(requestedModelId?.trim(), ignoreCase = true) &&
            !resp.equals(modelLabel?.trim(), ignoreCase = true)
    }
    val isUpstreamModelReported = responseModel != null

    // 端点徽章计算
    val endpointInfo = ActivityEndpointRegistry.resolve(this.path)
    val isAiChat = endpointInfo.category == ActivityEndpointCategory.AI_CHAT || endpointInfo.category == ActivityEndpointCategory.CODE_ASSIST
    val actionType = AgentActionClassifier.classify(this.toolCallName)

    val endpointDisplayName = valPhase(s, actionType, isAiChat)
    val visualCategory = when (this.compressionState) {
        ContextCompressionState.COMPRESSION_TASK -> ActivityEndpointVisualCategory.COMPRESSION_TASK
        ContextCompressionState.TITLE_GENERATION -> ActivityEndpointVisualCategory.TITLE_GEN
        ContextCompressionState.TERMINAL_CLASSIFIER -> ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER
        ContextCompressionState.WEB_SEARCH -> ActivityEndpointVisualCategory.WEB_SEARCH
        else -> when (actionType) {
            AgentActionType.CODE_SEARCH -> ActivityEndpointVisualCategory.CODE_SEARCH
            AgentActionType.FILE_READ -> ActivityEndpointVisualCategory.FILE_READ
            AgentActionType.CODE_EDIT -> ActivityEndpointVisualCategory.CODE_EDIT
            AgentActionType.COMMAND_EXEC -> ActivityEndpointVisualCategory.COMMAND_EXEC
            AgentActionType.WEB_SEARCH -> ActivityEndpointVisualCategory.WEB_SEARCH
            AgentActionType.SUBAGENT -> ActivityEndpointVisualCategory.SUBAGENT
            AgentActionType.CUSTOM_TOOL -> ActivityEndpointVisualCategory.CUSTOM_TOOL
            AgentActionType.CHAT_RESPONSE -> if (isAiChat) ActivityEndpointVisualCategory.AI_CHAT else ActivityEndpointVisualCategory.DEFAULT
        }
    }
    val retryBadgeText = if (this.retryCount > 0) s.activityRetryBadge(this.retryCount) else null
    val endpointBadge = ActivityEndpointUiModel(
        displayName = endpointDisplayName,
        visualCategory = visualCategory,
        isPending = this.isPending,
        retryBadgeText = retryBadgeText
    )

    // 客户端来源
    val client = this.resolveEffectiveClientSource().takeIf { it.isNotBlank() }

    // 账号徽章
    val email = this.routedAccountEmail
    val accountBadge = if (!email.isNullOrBlank()) {
        val hostEmail = this.hostAccountEmail ?: email
        val displayEmail = if (isPrivacyMode) AppLog.maskEmail(email) else email
        val isDifferentAccount = email != hostEmail || this.isRelayed
        val effectiveStrategy = this.effectiveRoutingStrategy
        val attribution = RouteAttributionFormatter.format(this, isPrivacyMode)
        ActivityAccountBadgeUiModel(
            displayEmail = displayEmail,
            strategyPrefix = "${attribution.strategyDisplayName} · ",
            tooltipText = attribution.singleLineHeadline,
            strategy = effectiveStrategy,
            isDifferentAccount = isDifferentAccount
        )
    } else null

    // 会话 ID
    val sessionId = this.sessionId?.takeIf { it.isNotBlank() }

    // 首字耗时
    val firstMs = this.firstTokenMs ?: this.firstTextMs
    val (firstTokenText, firstTokenTier, firstTokenTooltip) = if (firstMs != null && firstMs >= 0L) {
        Triple(
            "${s.activityFirstTokenLabel} ${formatDuration(firstMs)}",
            getFirstTokenLatencyTier(firstMs),
            s.activityFirstTextExplanation
        )
    } else Triple(null, null, null)

    // 总耗时
    val (durationText, durationTier) = if (!requestPending) {
        Pair(
            "${s.activityDurationLabel} ${formatDuration(this.durationMs)}",
            getDurationLatencyTier(this.durationMs)
        )
    } else Pair(null, null)

    // Token
    val totalTokens = this.displayTotalTokens
    val (totalTokensText, tokensTooltip) = if (totalTokens != null) {
        Pair(
            formatActivityTokens(totalTokens),
            activityTokenDetails(this, s)
        )
    } else Pair(null, null)

    // 预估费用
    val (costText, costTooltip) = if (cost != null && (cost.costUsd ?: 0.0) > 0.0) {
        Pair(
            formatActivityCost(cost, s),
            activityCostTooltip(cost, s)
        )
    } else Pair(null, null)

    return ActivityLogRowUiModel(
        id = this.id,
        statusCode = this.statusCode,
        isPending = requestPending,
        isCancelled = isCancelled,
        isSuccess = isSuccess,
        statusTone = statusTone,
        statusText = statusText,
        executionWorkingText = executionWorkingText,
        executionWorkingTone = executionWorkingTone,
        isExecutionWorking = isExecutionWorking,
        path = this.path,
        subtitleText = subtitleText,
        upstreamModel = upstreamModel,
        isUpstreamModelReported = isUpstreamModelReported,
        mainTime = mainTime,
        millisPart = millisPart,
        endpointBadge = endpointBadge,
        clientSource = client,
        accountBadge = accountBadge,
        sessionId = sessionId,
        firstTokenText = firstTokenText,
        firstTokenTier = firstTokenTier,
        firstTokenTooltip = firstTokenTooltip,
        durationText = durationText,
        durationTier = durationTier,
        totalTokensText = totalTokensText,
        tokensTooltip = tokensTooltip,
        costText = costText,
        costTooltip = costTooltip,
        errorMessage = this.errorMessage
    )
}

private fun ActivityLog.valPhase(
    s: Strings,
    actionType: AgentActionType,
    isAiChat: Boolean
): String {
    val phase = this.requestPhase
    return if (this.isPending && phase != null) {
        s.activityRequestPhase(phase)
    } else when (this.compressionState) {
        ContextCompressionState.COMPRESSION_TASK -> s.activityEndpointCompressionTask
        ContextCompressionState.TITLE_GENERATION -> s.activityEndpointTitleGen
        ContextCompressionState.TERMINAL_CLASSIFIER -> s.activityEndpointTerminalClassifier
        ContextCompressionState.WEB_SEARCH -> s.activityEndpointWebSearch
        else -> when (actionType) {
            AgentActionType.CODE_SEARCH -> s.activityEndpointCodeSearch
            AgentActionType.FILE_READ -> s.activityEndpointFileRead
            AgentActionType.CODE_EDIT -> s.activityEndpointCodeEdit
            AgentActionType.COMMAND_EXEC -> s.activityEndpointCommandExec
            AgentActionType.WEB_SEARCH -> s.activityEndpointWebSearchTool
            AgentActionType.SUBAGENT -> s.activityEndpointSubagent
            AgentActionType.CUSTOM_TOOL -> s.activityEndpointCustomTool(this.toolCallName.orEmpty())
            AgentActionType.CHAT_RESPONSE -> {
                if (isAiChat) {
                    if (this.isPending) s.activityEndpointPendingResponse
                    else s.activityEndpointChatResponse
                } else {
                    s.activityEndpointDisplayName(this.path).ifBlank { this.path.ifBlank { "/" } }
                }
            }
        }
    }
}
