package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage

/**
 * 封装完成活动日志所需的全部指标与元数据参数。
 * 收拢原 29 个分散入参，提供清晰的强类型契约。
 */
data class ActivityFinishParams(
    val id: String,
    val statusCode: Int,
    val durationMs: Long,
    val modelIdentity: ActivityModelIdentity? = null,
    val responseModelId: String? = null,
    val providerName: String? = null,
    val errorMessage: String? = null,
    val errorSource: String? = null,
    val usage: NeutralUsage? = null,
    val firstTokenMs: Long? = null,
    val firstTextMs: Long? = null,
    val lastTokenMs: Long? = null,
    val maxChunkGapMs: Long? = null,
    val stallCount: Int? = null,
    val stallDurationMs: Long? = null,
    val retryCount: Int = 0,
    val sessionId: String? = null,
    val hostAccountEmail: String? = null,
    val routedAccountId: String? = null,
    val routedAccountEmail: String? = null,
    val isRelayed: Boolean = false,
    val meaningfulChunkCount: Int? = null,
    val performanceOutputTokens: Long? = null,
    val firstChunkPerformanceTokens: Long? = null,
    val speedUnmeasurableReason: String? = null,
    val isStreaming: Boolean = true,
    val toolCallName: String? = null,
    val responseHeaders: Map<String, String>? = null,
    val responseBody: String? = null,
    val persistToDatabase: Boolean = true,
    val observationComplete: Boolean = true,
    val observationLost: Boolean = false,
    val selectionDecision: com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? = null,
    val modelRegistry: com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry? = null,
    val diagnostics: List<com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic> = emptyList()
)
