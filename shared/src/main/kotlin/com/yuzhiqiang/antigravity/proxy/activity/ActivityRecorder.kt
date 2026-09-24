package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.calculateSpeedMetrics
import com.yuzhiqiang.antigravity.domain.service.withResponseModelId
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.UUID

object ActivityRecorder {
    const val MAX_LOGS = 50
    private val _logs = MutableStateFlow<List<ActivityLog>>(emptyList())
    val logs: StateFlow<List<ActivityLog>> = _logs.asStateFlow()

    // ── 活跃服务账号追踪（per-request 级别，精确追踪请求生命周期） ──
    // logId -> (accountId, sessionId?), 仅在请求 in-flight 期间存在条目
    private data class ActiveRequest(val accountId: String, val sessionId: String?)
    private val requestServingMap = java.util.concurrent.ConcurrentHashMap<String, ActiveRequest>()
    private val _activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前有 pending 请求正在使用额度的账号 ID 集合（请求结束自动移除） */
    val activeServingAccountIds: StateFlow<Set<String>> = _activeServingAccountIds.asStateFlow()
    private val _activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前有 pending 请求的会话 ID 集合（请求结束自动移除） */
    val activeSessionIds: StateFlow<Set<String>> = _activeSessionIds.asStateFlow()

    // ── 账号最近活跃时间戳（持久记录账号最后一次处理请求的时间，排序稳定不回跳） ──
    private val _accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
    /** 账号最后活跃（被请求命中）的时间戳映射 accountId -> epochMillis */
    val accountLastActiveTime: StateFlow<Map<String, Long>> = _accountLastActiveTime.asStateFlow()

    private fun syncActiveServingAccounts() {
        val snapshot = requestServingMap.values.toList()
        _activeServingAccountIds.value = snapshot.mapTo(mutableSetOf()) { it.accountId }
        _activeSessionIds.value = snapshot.mapNotNullTo(mutableSetOf()) { it.sessionId }
    }

    private const val MAX_PAYLOAD_CHARS = 16_000 // 约 16KB 字符限制，历史完整数据由 Room DB 持久层保留
    private const val IGNORED_LOG_ID = "__ignored_probe__"

    private inline fun updateLogById(id: String, crossinline transform: (ActivityLog) -> ActivityLog): ActivityLog? {
        if (id == IGNORED_LOG_ID) return null
        var updatedLog: ActivityLog? = null
        _logs.update { current ->
            val index = current.indexOfFirst { it.id == id }
            if (index < 0) return@update current
            val next = ArrayList(current)
            val updated = transform(current[index])
            updatedLog = updated
            next[index] = updated
            next
        }
        return updatedLog
    }


    internal fun isIgnoredProbe(method: String, path: String): Boolean {
        val trimmed = path.trim().lowercase()
        val isProbePath = trimmed == "/" || trimmed.isEmpty() || trimmed == "/health" || trimmed == "/healthz"
        return isProbePath && (method.equals("GET", ignoreCase = true) || method.equals("HEAD", ignoreCase = true))
    }

    /**
     * 请求刚到达时立即调用，生成一条处于 isPending = true 状态的日志并推送到列表头部
     */
    fun startActivity(
        method: String,
        path: String,
        modelIdentity: ActivityModelIdentity? = null,
        clientSource: String? = null,
        providerName: String?,
        isOfficialPassthrough: Boolean,
        timestamp: Long = System.currentTimeMillis(),
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
        isRelayed: Boolean = false,
        compressionState: ContextCompressionState = ContextCompressionState.NONE,
        checkpointIndex: Int? = null,
        toolCallName: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null
    ): String {
        if (isIgnoredProbe(method, path)) {
            return IGNORED_LOG_ID
        }
        val id = UUID.randomUUID().toString()
        val newLog = ActivityLog(
            id = id,
            timestamp = timestamp,
            method = method,
            path = path,
            modelIdentity = modelIdentity,
            clientSource = clientSource,
            providerName = providerName,
            statusCode = 0,
            durationMs = 0L,
            isOfficialPassthrough = isOfficialPassthrough,
            isPending = true,
            sessionId = sessionId,
            hostAccountEmail = hostAccountEmail,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = routingStrategy,
            isRelayed = isRelayed,
            compressionState = compressionState,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            requestHeaders = requestHeaders,
            requestBody = sanitizePayload(requestBody)
        )
        _logs.update { current ->
            val next = ArrayList<ActivityLog>(minOf(current.size + 1, MAX_LOGS))
            next.add(newLog)
            val limit = minOf(current.size, MAX_LOGS - 1)
            for (i in 0 until limit) {
                next.add(current[i])
            }
            next
        }
        if (!routedAccountId.isNullOrBlank()) {
            requestServingMap[id] = ActiveRequest(routedAccountId, sessionId?.takeIf { it.isNotBlank() })
            syncActiveServingAccounts()
            val now = if (timestamp > 0L) timestamp else System.currentTimeMillis()
            _accountLastActiveTime.update { it + (routedAccountId to now) }
        }
        return id
    }

    /**
     * 流式产生首字时，原位更新首字耗时
     */
    fun updateFirstToken(id: String, firstTokenMs: Long) {
        updateLogById(id) { it.copy(firstTokenMs = firstTokenMs) }
    }

    /**
     * 流式传输中途检测到工具调用时，原位更新工具名称
     */
    fun updateToolCallName(id: String, toolCallName: String) {
        updateLogById(id) { current ->
            if (current.toolCallName == null) current.copy(toolCallName = toolCallName) else current
        }
    }

    /**
     * 触发重试时，原位更新该条请求的已重试次数
     */
    fun updateRetryCount(id: String, retryCount: Int) {
        updateLogById(id) { it.copy(retryCount = retryCount) }
    }

    /**
     * 触发故障转移换号重试时，原位更新该条请求的服务账号与接力状态
     */
    fun updateRoutedAccount(
        id: String,
        accountId: String?,
        accountEmail: String?,
        isRelayed: Boolean,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null
    ) {
        updateLogById(id) {
            it.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: it.routingStrategy
            )
        }
        // 更新活跃追踪：换号时旧账号可能退出活跃集合
        if (!accountId.isNullOrBlank()) {
            val existing = requestServingMap[id]
            requestServingMap[id] = ActiveRequest(accountId, existing?.sessionId)
            val now = System.currentTimeMillis()
            _accountLastActiveTime.update { it + (accountId to now) }
        } else {
            requestServingMap.remove(id)
        }
        syncActiveServingAccounts()
    }

    /**
     * 异步端口反查完成后，原位更新日志的客户端来源标识。
     * 若日志已完成流式并落库，同步更新 SQLite 数据库。
     */
    fun updateClientSource(id: String, clientSource: String) {
        val updated = updateLogById(id) { log ->
            log.copy(clientSource = clientSource)
        }
        updated?.let {
            if (!it.isPending) {
                ActivityDatabaseManager.enqueue(it)
            }
        }
    }

    /**
     * 请求完成或异常中断时，原位更新该条日志为完成态
     */
    fun finishActivity(
        id: String,
        statusCode: Int,
        durationMs: Long,
        modelIdentity: ActivityModelIdentity? = null,
        responseModelId: String? = null,
        providerName: String? = null,
        errorMessage: String? = null,
        errorSource: String? = null,
        usage: NeutralUsage? = null,
        firstTokenMs: Long? = null,
        lastTokenMs: Long? = null,
        maxChunkGapMs: Long? = null,
        stallCount: Int? = null,
        stallDurationMs: Long? = null,
        retryCount: Int = 0,
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        isRelayed: Boolean = false,
        meaningfulChunkCount: Int? = null,
        performanceOutputTokens: Long? = null,
        firstChunkPerformanceTokens: Long? = null,
        speedUnmeasurableReason: String? = null,
        isStreaming: Boolean = true,
        toolCallName: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null,
        persistToDatabase: Boolean = true
    ) {
        val finishedLog = updateLogById(id) { log ->
            val resolvedFirstTokenMs = firstTokenMs ?: log.firstTokenMs
            val resolvedLastTokenMs = lastTokenMs ?: log.lastTokenMs
            val resolvedOutputTokens = usage?.outputTokens ?: log.outputTokens
            val resolvedPerfOutputTokens = performanceOutputTokens ?: log.performanceOutputTokens
            val resolvedFirstChunkPerfTokens = firstChunkPerformanceTokens ?: log.firstChunkPerformanceTokens

            // 首批和总计必须采用同一种标准分词计数，不能混用供应商原生用量。
            val effectiveOutputTokens = resolvedPerfOutputTokens
            val effectiveFirstChunkTokens = resolvedFirstChunkPerfTokens

            val speedMetrics = calculateSpeedMetrics(
                outputTokens = effectiveOutputTokens,
                firstChunkTokens = effectiveFirstChunkTokens,
                firstTokenMs = resolvedFirstTokenMs,
                lastTokenMs = resolvedLastTokenMs,
                durationMs = durationMs,
                isStreaming = isStreaming,
                meaningfulChunkCount = meaningfulChunkCount
            )
            val finalUnmeasurableReason = speedUnmeasurableReason ?: speedMetrics.unmeasurableReason
            log.copy(
                statusCode = statusCode,
                durationMs = durationMs,
                modelIdentity = (modelIdentity ?: log.modelIdentity)
                    ?.withResponseModelId(responseModelId),
                providerName = providerName ?: log.providerName,
                errorMessage = errorMessage,
                errorSource = errorSource,
                inputTokens = usage?.inputTokens ?: log.inputTokens,
                outputTokens = resolvedOutputTokens,
                cacheReadTokens = usage?.cacheReadTokens ?: log.cacheReadTokens,
                cacheWriteTokens = usage?.cacheWriteTokens ?: log.cacheWriteTokens,
                reasoningTokens = usage?.reasoningTokens ?: log.reasoningTokens,
                unattributedTokens = usage?.unattributedTokens ?: log.unattributedTokens,
                totalTokens = usage?.totalTokens ?: log.totalTokens,
                firstTokenMs = resolvedFirstTokenMs,
                lastTokenMs = resolvedLastTokenMs,
                generationDurationMs = speedMetrics.generationDurationMs.takeIf { finalUnmeasurableReason == null },
                tokensPerSecond = speedMetrics.tokensPerSecond.takeIf { finalUnmeasurableReason == null },
                timePerOutputTokenMs = speedMetrics.timePerOutputTokenMs.takeIf { finalUnmeasurableReason == null },
                performanceOutputTokens = resolvedPerfOutputTokens,
                firstChunkPerformanceTokens = resolvedFirstChunkPerfTokens,
                speedMetricsVersion = speedMetrics.speedMetricsVersion,
                speedUnmeasurableReason = finalUnmeasurableReason,
                maxChunkGapMs = maxChunkGapMs ?: log.maxChunkGapMs,
                stallCount = (stallCount ?: log.stallCount).coerceAtLeast(0),
                stallDurationMs = (stallDurationMs ?: log.stallDurationMs)?.coerceAtLeast(0L),
                retryCount = if (retryCount > 0) retryCount else log.retryCount,
                sessionId = sessionId ?: log.sessionId,
                hostAccountEmail = hostAccountEmail ?: log.hostAccountEmail,
                routedAccountId = routedAccountId ?: log.routedAccountId,
                routedAccountEmail = routedAccountEmail ?: log.routedAccountEmail,
                isRelayed = isRelayed || log.isRelayed,
                toolCallName = toolCallName ?: log.toolCallName,
                responseHeaders = responseHeaders ?: log.responseHeaders,
                responseBody = sanitizePayload(responseBody) ?: log.responseBody,
                isPending = false
            )
        }
        // 请求结束，移除活跃追踪
        if (requestServingMap.remove(id) != null) {
            syncActiveServingAccounts()
        }
        if (persistToDatabase) {
            finishedLog?.let { ActivityDatabaseManager.enqueue(it) }
        }
    }

    /** 转发已结束；缓冲区所有权交给后台任务，此后调用方不得继续追加。 */
    internal fun completePerformanceAsync(
        id: String,
        text: PerformanceTextBuffer,
        firstChunk: PerformanceTextBuffer?,
        meaningfulChunkCount: Int? = null
    ) {
        if (!ActivityStatisticsWorker.submit {
            try {
                val total = text.countTokens()
                val first = firstChunk?.countTokens()
                updatePerformance(id, total, first,
                    if (text.exceededLimit) SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED
                    else if (total == null) SpeedUnmeasurableReason.INSUFFICIENT_TOKENS else null,
                    meaningfulChunkCount = meaningfulChunkCount)
            } catch (error: Exception) {
                updatePerformance(id, null, null, SpeedUnmeasurableReason.STATISTICS_FAILED)
            }
        }) {
            updatePerformance(id, null, null, SpeedUnmeasurableReason.STATISTICS_OVERLOADED)
        }
    }

    private fun updatePerformance(id: String, total: Long?, first: Long?, reason: String?, meaningfulChunkCount: Int? = null) {
        val updated = updateLogById(id) { log ->
            val speed = calculateSpeedMetrics(total, log.durationMs, log.firstTokenMs, log.lastTokenMs,
                firstChunkTokens = first,
                meaningfulChunkCount = meaningfulChunkCount)
            log.copy(
                performanceOutputTokens = total,
                firstChunkPerformanceTokens = first,
                tokensPerSecond = speed.tokensPerSecond.takeIf { reason == null },
                timePerOutputTokenMs = speed.timePerOutputTokenMs.takeIf { reason == null },
                generationDurationMs = speed.generationDurationMs.takeIf { reason == null },
                speedMetricsVersion = speed.speedMetricsVersion,
                speedUnmeasurableReason = reason ?: speed.unmeasurableReason
            )
        }
        updated?.let(ActivityDatabaseManager::enqueue)
    }

    fun record(
        method: String,
        path: String,
        modelIdentity: ActivityModelIdentity? = null,
        clientSource: String? = null,
        providerName: String?,
        statusCode: Int,
        durationMs: Long,
        isOfficialPassthrough: Boolean,
        timestamp: Long = System.currentTimeMillis(),
        errorMessage: String? = null,
        errorSource: String? = null,
        usage: NeutralUsage? = null,
        firstTokenMs: Long? = null,
        lastTokenMs: Long? = null,
        maxChunkGapMs: Long? = null,
        stallCount: Int = 0,
        stallDurationMs: Long? = null,
        retryCount: Int = 0,
        sessionId: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
        isRelayed: Boolean = false,
        compressionState: ContextCompressionState = ContextCompressionState.NONE,
        checkpointIndex: Int? = null,
        meaningfulChunkCount: Int? = null,
        performanceOutputTokens: Long? = null,
        firstChunkPerformanceTokens: Long? = null,
        speedUnmeasurableReason: String? = null,
        isStreaming: Boolean = true,
        toolCallName: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null
    ) {
        if (isIgnoredProbe(method, path)) return
        val effectiveOutputTokens = performanceOutputTokens
        val speedMetrics = calculateSpeedMetrics(
            outputTokens = effectiveOutputTokens,
            firstChunkTokens = firstChunkPerformanceTokens,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            durationMs = durationMs,
            isStreaming = isStreaming,
            meaningfulChunkCount = meaningfulChunkCount
        )
        val finalUnmeasurableReason = speedUnmeasurableReason ?: speedMetrics.unmeasurableReason
        val newLog = ActivityLog(
            id = UUID.randomUUID().toString(),
            timestamp = timestamp,
            method = method,
            path = path,
            modelIdentity = modelIdentity,
            clientSource = clientSource,
            providerName = providerName,
            statusCode = statusCode,
            durationMs = durationMs,
            isOfficialPassthrough = isOfficialPassthrough,
            isPending = false,
            errorMessage = errorMessage,
            errorSource = errorSource,
            inputTokens = usage?.inputTokens,
            outputTokens = usage?.outputTokens,
            cacheReadTokens = usage?.cacheReadTokens,
            cacheWriteTokens = usage?.cacheWriteTokens,
            reasoningTokens = usage?.reasoningTokens,
            unattributedTokens = usage?.unattributedTokens,
            totalTokens = usage?.totalTokens,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            generationDurationMs = speedMetrics.generationDurationMs.takeIf { finalUnmeasurableReason == null },
            tokensPerSecond = speedMetrics.tokensPerSecond.takeIf { finalUnmeasurableReason == null },
            timePerOutputTokenMs = speedMetrics.timePerOutputTokenMs.takeIf { finalUnmeasurableReason == null },
            performanceOutputTokens = performanceOutputTokens,
            firstChunkPerformanceTokens = firstChunkPerformanceTokens,
            speedMetricsVersion = speedMetrics.speedMetricsVersion,
            speedUnmeasurableReason = finalUnmeasurableReason,
            maxChunkGapMs = maxChunkGapMs,
            stallCount = stallCount.coerceAtLeast(0),
            stallDurationMs = stallDurationMs?.coerceAtLeast(0L),
            retryCount = retryCount,
            sessionId = sessionId,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = routingStrategy,
            isRelayed = isRelayed,
            compressionState = compressionState,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            requestHeaders = requestHeaders,
            requestBody = sanitizePayload(requestBody),
            responseHeaders = responseHeaders,
            responseBody = sanitizePayload(responseBody)
        )
        _logs.update { current ->
            val next = ArrayList<ActivityLog>(minOf(current.size + 1, MAX_LOGS))
            next.add(newLog)
            val limit = minOf(current.size, MAX_LOGS - 1)
            for (i in 0 until limit) {
                next.add(current[i])
            }
            next
        }
        ActivityDatabaseManager.enqueue(newLog)
    }


    fun preloadLogs(historicalLogs: List<ActivityLog>) {
        if (historicalLogs.isEmpty()) return
        _logs.update { current ->
            if (current.isEmpty()) {
                historicalLogs.take(MAX_LOGS)
            } else {
                val currentIds = current.map { it.id }.toSet()
                val newItems = historicalLogs.filter { it.id !in currentIds }
                (current + newItems).take(MAX_LOGS)
            }
        }
        val histTimes = mutableMapOf<String, Long>()
        for (log in historicalLogs) {
            val accId = log.routedAccountId
            if (!accId.isNullOrBlank()) {
                val cur = histTimes[accId] ?: 0L
                if (log.timestamp > cur) {
                    histTimes[accId] = log.timestamp
                }
            }
        }
        if (histTimes.isNotEmpty()) {
            _accountLastActiveTime.update { current ->
                histTimes + current // 内存中已有更新优先
            }
        }
    }

    fun clear() {
        _logs.value = emptyList()
        requestServingMap.clear()
        syncActiveServingAccounts()
    }


    private fun sanitizePayload(payload: String?): String? {
        if (payload == null) return null
        if (payload.length <= MAX_PAYLOAD_CHARS) return payload
        return payload.substring(0, MAX_PAYLOAD_CHARS) +
                "\n\n... [Truncated: ${payload.length - MAX_PAYLOAD_CHARS} chars omitted for performance]"
    }
}
