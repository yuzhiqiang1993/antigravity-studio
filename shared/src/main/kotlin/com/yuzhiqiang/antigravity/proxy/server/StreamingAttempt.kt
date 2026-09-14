package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.ObservedChunk
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import com.yuzhiqiang.antigravity.proxy.model.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import com.yuzhiqiang.antigravity.proxy.tokenizer.StandardPerformanceTokenizer
import kotlinx.coroutines.channels.ChannelResult
import kotlinx.coroutines.channels.ReceiveChannel
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.selects.onTimeout
import kotlinx.coroutines.selects.select

internal data class StreamAttemptResult(
    val error: NeutralStreamChunk.Error?,
    val usage: NeutralUsage?,
    val responseModelId: String? = null,
    val firstTokenMs: Long? = null,
    val lastTokenMs: Long? = null,
    val maxChunkGapMs: Long? = null,
    val stallCount: Int = 0,
    val stallDurationMs: Long? = null,
    val meaningfulEventCount: Int = 0,
    val durationMs: Long? = null,
    val performanceText: PerformanceTextBuffer? = null,
    val firstChunkText: PerformanceTextBuffer? = null,
    val speedUnmeasurableReason: String? = null,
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
    encoder: ResponseEncoder.GeminiStreamEncoder,
    requestStartTimeMs: Long,
    idleTimeoutMs: Long,
    heartbeatIntervalMs: Long = 15_000L,
    clockMs: () -> Long = ::monotonicTimeMs,
    timingTracker: StreamTimingTracker = StreamTimingTracker(requestStartTimeMs),
    mapError: (NeutralStreamChunk.Error) -> NeutralStreamChunk.Error = { it },
    onFrames: suspend (List<String>) -> Unit,
    onFirstToken: suspend (Long) -> Unit = {},
    onHeartbeat: suspend () -> Unit = {}
): StreamAttemptResult {
    var latestUsage: NeutralUsage? = null
    var responseModelId: String? = null
    var committed = false
    var sawCompleted = false
    var sawCandidateFinish = false
    var receivedModelContent = false
    val eventCounts = mutableMapOf<String, Int>()
    var pendingReceived: ChannelResult<ObservedChunk>? = null
    var idleDeadlineMs = clockMs() + idleTimeoutMs
    var lastHeartbeatMs = clockMs()

    var publishedFirstToken = false
    val firstChunkText = PerformanceTextBuffer()
    val totalContentText = PerformanceTextBuffer()
    var firstContentEventId: Long? = null

    suspend fun emitFrames(frames: List<String>, deliversContent: Boolean = false) {
        if (frames.isEmpty()) return
        onFrames(frames)
        committed = true
        if (deliversContent) timingTracker.recordDelivery()
        // 实时日志只发布已提交 attempt 的原始观测，未提交重试不能污染活动记录。
        if (!publishedFirstToken) {
            timingTracker.deliveredSnapshot().firstTokenMs?.let {
                onFirstToken(it)
                publishedFirstToken = true
            }
        }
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
            lastTokenMs = timing.lastTokenMs,
            maxChunkGapMs = timing.maxChunkGapMs,
            stallCount = timing.stallCount,
            stallDurationMs = timing.stallDurationMs,
            meaningfulEventCount = timing.meaningfulEventCount,
            durationMs = durationMs,
            performanceText = totalContentText,
            firstChunkText = firstChunkText,
            speedUnmeasurableReason = if (totalContentText.exceededLimit) SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED else if (!totalContentText.isNotEmpty()) SpeedUnmeasurableReason.INSUFFICIENT_TOKENS else null,
            committed = committed,
            completed = completed,
            errorFrames = errorFrames
        )
    }

    suspend fun fail(rawError: NeutralStreamChunk.Error): StreamAttemptResult {
        val error = mapError(rawError)
        val frames = encoder.encode(error)
        if (committed) emitFrames(frames)
        return result(error = error, errorFrames = frames)
    }

    suspend fun finish(): StreamAttemptResult {
        val previousToolCount = encoder.emittedToolCallCount
        val frames = encoder.finish()
        val failure = encoder.failureError
        if (failure == null || committed) {
            emitFrames(frames, failure == null && encoder.emittedToolCallCount > previousToolCount)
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
            onTimeout(receiveTimeoutMs) { null }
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

        val observed = received.getOrNull()
        if (observed == null) {
            val cause = received.exceptionOrNull()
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
        }
        if (chunk is NeutralStreamChunk.Completed) {
            latestUsage = chunk.usage ?: latestUsage
            sawCompleted = true
            sawCandidateFinish = sawCandidateFinish || chunk.finishReason != null
        }
        val meaningfulContent = isMeaningfulContentChunk(chunk)
        receivedModelContent = receivedModelContent || meaningfulContent
        if (meaningfulContent) {
            observed.observedAtMs?.let(timingTracker::recordMeaningfulContent)
            val chunkContentText = when (chunk) {
                is NeutralStreamChunk.TextDelta -> chunk.text
                is NeutralStreamChunk.ReasoningDelta -> chunk.thinkingText
                is NeutralStreamChunk.ToolCallDelta -> StandardPerformanceTokenizer.formatToolCallText(chunk.name, chunk.argsText)
                else -> ""
            }
            if (chunkContentText.isNotEmpty()) {
                totalContentText.append(chunkContentText)
                val currentEventId = observed.eventId ?: 1L
                if (firstContentEventId == null) {
                    firstContentEventId = currentEventId
                    firstChunkText.append(chunkContentText)
                } else if (observed.eventId != null && observed.eventId == firstContentEventId) {
                    firstChunkText.append(chunkContentText)
                }
            }
        }
        val previousToolCount = encoder.emittedToolCallCount
        val frames = encoder.encode(chunk)
        val failure = encoder.failureError
        if (failure != null) {
            if (committed) emitFrames(frames)
            return result(error = mapError(failure), errorFrames = frames)
        }
        emitFrames(frames, meaningfulContent || encoder.emittedToolCallCount > previousToolCount)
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
