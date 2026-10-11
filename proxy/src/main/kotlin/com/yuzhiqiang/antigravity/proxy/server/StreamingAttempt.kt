package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.channels.ChannelResult
import kotlinx.coroutines.channels.ReceiveChannel
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.selects.onTimeout
import kotlinx.coroutines.selects.select

internal data class StreamAttemptResult(
    val error: NeutralStreamChunk.Error?,
    val usage: NeutralUsage?,
    val responseModelId: String? = null,
    val firstTokenMs: Long? = null,
    val firstTextMs: Long? = null,
    val lastTokenMs: Long? = null,
    val maxChunkGapMs: Long? = null,
    val stallCount: Int = 0,
    val stallDurationMs: Long? = null,
    val meaningfulEventCount: Int = 0,
    val durationMs: Long? = null,
    val performanceText: PerformanceTextBuffer? = null,
    val firstChunkText: PerformanceTextBuffer? = null,
    val speedUnmeasurableReason: String? = null,
    val toolCallName: String? = null,
    val committed: Boolean,
    val completed: Boolean,
    // 尚未提交时由调用方决定重试还是写出，保留当前编码器的 usage 与结束原因。
    val errorFrames: List<String> = emptyList()
) {
    val isSuccessful: Boolean
        get() = error == null && completed
}

/**
 * 增量转发一次上游流。首个可编码业务帧写出前允许调用方丢弃本次尝试并重试；
 * 一旦有帧写入下游，本次尝试即提交，后续错误必须在当前流内结束，不能重新请求上游。
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal suspend fun streamProviderAttempt(
    channel: ReceiveChannel<ObservedChunk>,
    encoder: com.yuzhiqiang.antigravity.proxy.encoder.DownstreamResponseEncoder,
    requestStartTimeMs: Long,
    idleTimeoutMs: Long,
    heartbeatIntervalMs: Long = 15_000L,
    clockMs: () -> Long = ::monotonicTimeMs,
    timingTracker: StreamTimingTracker = StreamTimingTracker(requestStartTimeMs),
    mapError: (NeutralStreamChunk.Error) -> NeutralStreamChunk.Error = { it },
    onFrames: suspend (List<String>) -> Unit,
    onFirstToken: suspend (Long) -> Unit = {},
    onFirstText: suspend (Long) -> Unit = {},
    onToolCall: suspend (String) -> Unit = {},
    onToolPrepared: (NeutralStreamChunk.ToolCallDelta) -> Unit = {},
    onToolsDelivered: (List<com.yuzhiqiang.antigravity.proxy.encoder.EncodedToolContent>) -> Unit = {},
    onContentDelivered: () -> Unit = {},
    onResponseModel: (String) -> Unit = {},
    onHeartbeat: suspend () -> Unit = {}
): StreamAttemptResult {
    var latestUsage: NeutralUsage? = null
    var responseModelId: String? = null
    var capturedToolCallName: String? = null
    var committed = false
    var sawCompleted = false
    var sawCandidateFinish = false
    var receivedModelContent = false
    val eventCounts = mutableMapOf<String, Int>()
    var pendingReceived: ChannelResult<ObservedChunk>? = null
    var idleDeadlineMs = clockMs() + idleTimeoutMs
    var lastHeartbeatMs = clockMs()

    var publishedFirstToken = false
    var publishedFirstText = false
    val firstChunkText = PerformanceTextBuffer()
    val totalContentText = PerformanceTextBuffer()
    var firstContentDelivered = false
    var hasUnsupportedContent = false
    val bufferedToolObservedAtMs = mutableMapOf<Pair<Int, Int>, Long>()
    val eventFrames = mutableListOf<String>()
    val eventTextParts = mutableListOf<String>()
    val eventTools = mutableListOf<com.yuzhiqiang.antigravity.proxy.encoder.EncodedToolContent>()
    var eventHasOtherContent = false
    var eventHasText = false
    var eventObservedAtMs: Long? = null

    fun toolObservedAtMs(tools: List<com.yuzhiqiang.antigravity.proxy.encoder.EncodedToolContent>): Long? =
        tools.mapNotNull { bufferedToolObservedAtMs[it.choiceIndex to it.index] }.minOrNull()

    suspend fun emitFrames(
        frames: List<String>,
        textParts: List<String> = emptyList(),
        tools: List<com.yuzhiqiang.antigravity.proxy.encoder.EncodedToolContent> = emptyList(),
        hasOtherContent: Boolean = false,
        observedAtMs: Long? = null,
        hasText: Boolean = false
    ) {
        if (frames.isEmpty()) return
        val deliversContent = textParts.isNotEmpty() || tools.isNotEmpty() || hasOtherContent
        if (deliversContent) observedAtMs?.let(timingTracker::recordMeaningfulContent)
        onFrames(frames)
        tools.forEach { bufferedToolObservedAtMs.remove(it.choiceIndex to it.index) }
        committed = true
        if (deliversContent) onContentDelivered()
        if (tools.isNotEmpty()) onToolsDelivered(tools)
        if (deliversContent) {
            timingTracker.recordDelivery(
                clockMs(),
                deliversBufferedContent = tools.isNotEmpty(),
                deliversText = hasText
            )
            for (part in textParts) {
                totalContentText.append(part)
                if (!firstContentDelivered) firstChunkText.append(part)
            }
            for (tool in tools) {
                if (capturedToolCallName == null && tool.name.isNotBlank()) {
                    val name = tool.name.trim()
                    capturedToolCallName = name
                    onToolCall(name)
                }
                val name = tool.name.trim() + ":"
                totalContentText.append(name)
                totalContentText.appendJson(tool.arguments, tool.rawArgumentChars)
                if (!firstContentDelivered) {
                    firstChunkText.append(name)
                    firstChunkText.appendJson(tool.arguments, tool.rawArgumentChars)
                }
            }
            firstContentDelivered = true
        }
        if (!publishedFirstText) {
            timingTracker.deliveredSnapshot().firstTextMs?.let {
                onFirstText(it)
                publishedFirstText = true
            }
        }
        // 实时日志只发布已交付内容，未提交重试不能污染活动记录。
        if (!publishedFirstToken) {
            timingTracker.deliveredSnapshot().firstTokenMs?.let {
                onFirstToken(it)
                publishedFirstToken = true
            }
        }
    }

    suspend fun flushEvent() {
        emitFrames(
            eventFrames.toList(),
            eventTextParts.toList(),
            eventTools.toList(),
            eventHasOtherContent,
            eventObservedAtMs,
            eventHasText
        )
        eventFrames.clear()
        eventTextParts.clear()
        eventTools.clear()
        eventHasOtherContent = false
        eventHasText = false
        eventObservedAtMs = null
    }

    fun result(
        error: NeutralStreamChunk.Error? = null,
        completed: Boolean = false,
        errorFrames: List<String> = emptyList()
    ): StreamAttemptResult {
        val durationMs = (clockMs() - requestStartTimeMs).coerceAtLeast(0L)
        val timing = timingTracker.deliveredSnapshot()
        if (error != null) {
            AppLog.w("Proxy/Stream") {
                "流响应失败 source=${error.source} status=${error.statusCode} " +
                    "events=$eventCounts completed=$sawCompleted committed=$committed " +
                    "modelContent=$receivedModelContent tools=${encoder.emittedToolCallCount}"
            }
        }
        return StreamAttemptResult(
            error = error,
            usage = latestUsage,
            responseModelId = responseModelId,
            firstTokenMs = timing.firstTokenMs,
            firstTextMs = timing.firstTextMs,
            lastTokenMs = timing.lastTokenMs,
            maxChunkGapMs = timing.maxChunkGapMs,
            stallCount = timing.stallCount,
            stallDurationMs = timing.stallDurationMs,
            meaningfulEventCount = timing.meaningfulEventCount,
            durationMs = durationMs,
            performanceText = totalContentText,
            firstChunkText = firstChunkText,
            speedUnmeasurableReason = when {
                hasUnsupportedContent -> SpeedUnmeasurableReason.UNSUPPORTED_CONTENT
                totalContentText.exceededLimit -> SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED
                !totalContentText.isNotEmpty() -> SpeedUnmeasurableReason.INSUFFICIENT_TOKENS
                else -> null
            },
            toolCallName = capturedToolCallName,
            committed = committed,
            completed = completed,
            errorFrames = errorFrames
        )
    }

    suspend fun fail(rawError: NeutralStreamChunk.Error): StreamAttemptResult {
        if (eventFrames.isNotEmpty()) flushEvent()
        val error = mapError(rawError)
        val frames = encoder.encode(error)
        if (committed) emitFrames(frames)
        return result(error = error, errorFrames = frames)
    }

    suspend fun finish(): StreamAttemptResult {
        if (eventFrames.isNotEmpty()) flushEvent()
        val frames = encoder.finish()
        val failure = encoder.failureError
        if (failure == null || committed) {
            emitFrames(
                frames,
                tools = encoder.encodedToolContent,
                observedAtMs = toolObservedAtMs(encoder.encodedToolContent)
            )
        }
        if (failure != null) return result(error = mapError(failure), errorFrames = frames)
        return result(completed = true)
    }

    while (true) {
        val now = clockMs()
        val remainingIdleMs = maxOf(1L, idleDeadlineMs - now)
        val receiveTimeoutMs = minOf(heartbeatIntervalMs, remainingIdleMs)
        val checkedReadyEvent = pendingReceived != null
        // 原子选择接收或超时，避免超时取消恰好吞掉已出队的首个业务事件。
        val received = pendingReceived ?: select<ChannelResult<ObservedChunk>?> {
            channel.onReceiveCatching { it }
            onTimeout(receiveTimeoutMs.milliseconds) { null }
        }
        pendingReceived = null

        if (received == null) {
            if (clockMs() >= idleDeadlineMs) {
                return fail(
                    NeutralStreamChunk.Error(
                        "流式传输空闲超时（${idleTimeoutMs / 1000}s 未收到数据）",
                        504,
                        source = StreamErrorSource.UPSTREAM_TRANSPORT
                    )
                )
            }
            onHeartbeat()
            continue
        }

        kotlinx.coroutines.currentCoroutineContext().ensureActive()
        val observed = received.getOrNull()
        if (observed == null) {
            val cause = received.exceptionOrNull()
            if (cause is kotlinx.coroutines.CancellationException) throw cause
            if (cause == null && sawCompleted) return finish()
            return fail(
                NeutralStreamChunk.Error(
                    cause?.message ?: "上游流在完成信令前关闭",
                    cause?.let(ProviderAdapter::upstreamFailureStatus) ?: 502,
                    source = StreamErrorSource.UPSTREAM_TRANSPORT
                )
            )
        }

        val chunk = observed.chunk
        val eventType = chunk.javaClass.simpleName
        eventCounts[eventType] = (eventCounts[eventType] ?: 0) + 1
        val chunkReceivedAt = clockMs()
        idleDeadlineMs = chunkReceivedAt + idleTimeoutMs
        if (chunk is NeutralStreamChunk.Error) return fail(chunk)

        if (chunk is NeutralStreamChunk.ResponseMetadata) {
            responseModelId = chunk.responseModelId
            chunk.responseModelId?.takeIf { it.isNotBlank() }?.let(onResponseModel)
        }
        if (chunk is NeutralStreamChunk.Completed) {
            latestUsage = latestUsage.mergeNonZero(chunk.usage)
            sawCompleted = true
            sawCandidateFinish = sawCandidateFinish || chunk.finishReason != null
        }
        val meaningfulContent = isMeaningfulContentChunk(chunk)
        receivedModelContent = receivedModelContent || meaningfulContent
        if (meaningfulContent) {
            if (chunk is NeutralStreamChunk.InlineDataDelta) hasUnsupportedContent = true
            when (chunk) {
                is NeutralStreamChunk.TextDelta -> {
                    eventTextParts += chunk.text
                    eventHasText = true
                }

                is NeutralStreamChunk.ReasoningDelta -> eventTextParts += chunk.thinkingText
                is NeutralStreamChunk.InlineDataDelta -> eventHasOtherContent = true
                is NeutralStreamChunk.ToolCallDelta -> {
                    observed.observedAtMs?.let { atMs ->
                        bufferedToolObservedAtMs.putIfAbsent(chunk.choiceIndex to chunk.index, atMs)
                    }
                    val chunkName = chunk.name
                    if (capturedToolCallName == null && !chunkName.isNullOrBlank()) {
                        val name = chunkName.trim()
                        capturedToolCallName = name
                        onToolCall(name)
                    }
                }

                else -> Unit
            }
            if (chunk !is NeutralStreamChunk.ToolCallDelta) {
                eventObservedAtMs = eventObservedAtMs ?: observed.observedAtMs
            }
        }
        val frames = encoder.encode(chunk)
        val failure = encoder.failureError
        if (failure != null) {
            if (committed) emitFrames(frames)
            return result(error = mapError(failure), errorFrames = frames)
        }
        if (chunk is NeutralStreamChunk.ToolCallDelta) onToolPrepared(chunk)
        if (frames.isNotEmpty()) eventFrames += frames
        if (encoder.encodedToolContent.isNotEmpty()) {
            eventTools += encoder.encodedToolContent
            eventObservedAtMs = eventObservedAtMs ?: toolObservedAtMs(encoder.encodedToolContent)
        }
        if (observed.isLastInEvent) flushEvent()
        if (frames.isEmpty() && chunk is NeutralStreamChunk.ToolCallDelta) {
            if (chunkReceivedAt - lastHeartbeatMs >= 1_000L) {
                lastHeartbeatMs = chunkReceivedAt
                onHeartbeat()
            }
        }
        if (!receivedModelContent && !sawCandidateFinish) {
            // 元数据后最多预取一次，优先交付已就绪的正文/结束；连续元数据仍不能饿死提示。
            if (!checkedReadyEvent) {
                pendingReceived = channel.tryReceive().takeIf { it.isSuccess || it.isClosed }
            }
        }
    }
}

internal fun isMeaningfulContentChunk(chunk: NeutralStreamChunk?): Boolean = when (chunk) {
    is NeutralStreamChunk.TextDelta -> chunk.text.isNotEmpty()
    is NeutralStreamChunk.ReasoningDelta -> chunk.thinkingText.isNotEmpty()
    is NeutralStreamChunk.ToolCallDelta -> !chunk.name.isNullOrBlank() || chunk.argsText.isNotBlank()
    is NeutralStreamChunk.InlineDataDelta -> chunk.base64Data.isNotBlank()
    else -> false
}
