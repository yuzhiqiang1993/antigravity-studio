package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.core.buffer.PooledChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import io.ktor.client.call.body
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.contentType
import io.ktor.server.application.ApplicationCall
import io.ktor.server.response.respondBytes
import io.ktor.server.response.respondBytesWriter
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.copyTo
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.writeFully
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout

internal data class OfficialResponseHandlingResult(
    val status: Int,
    val responseStarted: Boolean = false,
    val retryNeeded: Boolean = false,
    val errorMessage: String? = null,
    val errorSource: StreamErrorSource? = null
)

internal class OfficialPassthroughResponseHandler(
    private val actualPortProvider: () -> Int
) {
    suspend fun handle(
        call: ApplicationCall,
        path: String,
        modelId: String?,
        timing: RequestTiming,
        logId: String?,
        isDebug: Boolean,
        isStreaming: Boolean,
        attempt: Int,
        canRetryStatus: Boolean,
        onResponseStarted: () -> Unit,
        response: HttpResponse,
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        isRelayed: Boolean = false
    ): OfficialResponseHandlingResult {
        val status = response.status.value
        val responseContentType = response.contentType() ?: ContentType.Application.Json
        val responseIsStreaming = isStreaming || responseContentType.match(ContentType.Text.EventStream)
        val responseHeaders = if (isDebug) extractResponseHeaders(response.headers) else null

        val isTransientError = status == 429 || status in 500..599
        if (isTransientError && canRetryStatus) {
            return OfficialResponseHandlingResult(
                status = status,
                retryNeeded = true,
                errorMessage = "Official Cloud Code API error ($status)",
                errorSource = StreamErrorSource.UPSTREAM_RESPONSE
            )
        }

        if (responseIsStreaming) {
            return handleStreamingResponse(
                call = call,
                path = path,
                modelId = modelId,
                timing = timing,
                logId = logId,
                isDebug = isDebug,
                attempt = attempt,
                onResponseStarted = onResponseStarted,
                status = status,
                responseContentType = responseContentType,
                responseHeaders = responseHeaders,
                response = response,
                sessionId = sessionId,
                hostAccountEmail = hostAccountEmail,
                routedAccountId = routedAccountId,
                routedAccountEmail = routedAccountEmail,
                isRelayed = isRelayed
            )
        }

        val bodyBytes = withTimeout(120_000L) {
            ProviderAdapter.readResponseBodyBytes(response)
        }.getOrElse { error ->
            throw IllegalStateException(error.message ?: "Failed to read official response body", error)
        }

        val rawBodyText = if (OfficialPassthroughRouting.isTextualContentType(responseContentType)) {
            bodyBytes.toString(Charsets.UTF_8)
        } else {
            null
        }
        val responseBodyString = if (rawBodyText != null) {
            OfficialPassthroughRouting.rewriteOfficialUrls(
                rawBodyText,
                call,
                actualPortProvider
            )
        } else {
            null
        }

        var deliveryError: Throwable? = null
        try {
            onResponseStarted()
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            val responseBody = if (responseBodyString != null && responseBodyString !== rawBodyText) {
                responseBodyString.toByteArray(Charsets.UTF_8)
            } else {
                bodyBytes
            }
            call.respondBytes(responseBody, responseContentType, response.status)
        } catch (error: Throwable) {
            deliveryError = error
            throw error
        } finally {
            if (logId != null) {
                val durationMs = timing.elapsedMs()
                val failure = deliveryError
                val isCancelled = isClientCancellationException(failure)
                ActivityStatisticsWorker.observationScope.launch {
                    val json = responseBodyString?.let { text ->
                        runCatching { OfficialPassthroughJson.catalog.parseToJsonElement(text) }.getOrNull()
                    }
                    ActivityRecorder.finishActivity(
                        id = logId,
                        statusCode = if (failure == null) status else if (isCancelled) 499 else 502,
                        durationMs = durationMs,
                        errorMessage = failure?.message,
                        errorSource = failure?.let { StreamErrorSource.STUDIO_PROXY.name },
                        usage = json?.let(OfficialPassthroughUsage::parseGeminiUsage),
                        responseModelId = json?.let(OfficialPassthroughUsage::parseResponseModelId),
                        toolCallName = json?.let(OfficialPassthroughUsage::extractToolCallName),
                        isStreaming = false,
                        retryCount = attempt - 1,
                        sessionId = sessionId,
                        hostAccountEmail = hostAccountEmail,
                        routedAccountId = routedAccountId,
                        routedAccountEmail = routedAccountEmail,
                        isRelayed = isRelayed,
                        responseHeaders = responseHeaders,
                        responseBody = if (responseBodyString != null) {
                            OfficialPassthroughRequestSupport.debugBody(responseBodyString, isDebug)
                        } else {
                            OfficialPassthroughRequestSupport.debugBody(bodyBytes, isDebug)
                        }
                    )
                }
            }
        }
        return OfficialResponseHandlingResult(status = status, responseStarted = true)
    }

    private suspend fun handleStreamingResponse(
        call: ApplicationCall,
        path: String,
        modelId: String?,
        timing: RequestTiming,
        logId: String?,
        isDebug: Boolean,
        attempt: Int,
        onResponseStarted: () -> Unit,
        status: Int,
        responseContentType: ContentType,
        responseHeaders: Map<String, String>?,
        response: HttpResponse,
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        isRelayed: Boolean = false
    ): OfficialResponseHandlingResult {
        val source: ByteReadChannel = response.body()
        val firstBuffer = ByteArrayPool.acquire(8192)
        var firstBufferReleased = false
        var firstRead = -1
        var firstReadError: Throwable? = null
        try {
            firstRead = source.readAvailable(firstBuffer)
        } catch (error: Throwable) {
            if (error is kotlinx.coroutines.CancellationException) {
                ByteArrayPool.release(firstBuffer)
                firstBufferReleased = true
                throw error
            }
            firstReadError = error
        }

        if (firstReadError != null || firstRead <= 0) {
            ByteArrayPool.release(firstBuffer)
            firstBufferReleased = true
            return OfficialResponseHandlingResult(
                status = 502,
                retryNeeded = true,
                errorMessage = firstReadError?.message ?: "Stream closed before receiving initial data",
                errorSource = StreamErrorSource.UPSTREAM_TRANSPORT
            )
        }

        val timingTracker = StreamTimingTracker(timing.startTimeMs)
        var latestUsage: NeutralUsage? = null
        var latestResponseModelId: String? = null
        var capturedToolCallName: String? = null
        val debugStreamBody = if (isDebug) BoundedDebugTextBuffer() else null
        var streamErrorCaught: Throwable? = null
        val responseCompleted = kotlinx.coroutines.CompletableDeferred<Triple<Int, Throwable?, Long>>()
        var observationJob: kotlinx.coroutines.Job? = null
        val observationLost = java.util.concurrent.atomic.AtomicBoolean(false)
        var responseDurationMs: Long? = null
        val firstChunkText = PerformanceTextBuffer()
        val totalContentText = PerformanceTextBuffer()
        var firstContentDeliveryId: Long? = null
        var hasUnsupportedContent = false

        fun recordObservation(observation: OfficialSseObservation, atMs: Long, deliveryId: Long) {
            hasUnsupportedContent = hasUnsupportedContent || observation.hasUnsupportedContent
            observation.usage?.let { latestUsage = it }
            observation.responseModelId?.let { latestResponseModelId = it }
            observation.toolCallName?.let {
                if (capturedToolCallName == null) {
                    capturedToolCallName = it
                    if (logId != null) {
                        ActivityRecorder.updateToolCallName(logId, it)
                    }
                }
            }
            if (observation.hasMeaningfulContent) {
                timingTracker.recordMeaningfulContent(atMs)
                timingTracker.recordDelivery(atMs)
                if (firstContentDeliveryId == null) firstContentDeliveryId = deliveryId
                if (observation.textParts.isNotEmpty()) {
                    for (part in observation.textParts) {
                        totalContentText.append(part)
                        if (firstContentDeliveryId == deliveryId) {
                            firstChunkText.append(part)
                        }
                    }
                }
            }
        }

        var publishedFirstToken = false
        fun publishFirstToken() {
            if (publishedFirstToken || logId == null) return
            val firstTokenMs = timingTracker.deliveredSnapshot().firstTokenMs ?: return
            ActivityRecorder.updateFirstToken(logId, firstTokenMs)
            publishedFirstToken = true
        }


        fun finishStatistics(finalStatus: Int, failure: Throwable?) {
            val completedDurationMs = responseDurationMs ?: timing.elapsedMs()
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId, statusCode = finalStatus, durationMs = completedDurationMs,
                    errorMessage = failure?.message,
                    errorSource = failure?.let { StreamErrorSource.STUDIO_PROXY.name },
                    speedUnmeasurableReason = if (observationJob == null) SpeedUnmeasurableReason.OBSERVATION_LOST
                        else SpeedUnmeasurableReason.STATISTICS_PENDING,
                    toolCallName = capturedToolCallName,
                    persistToDatabase = (observationJob == null),
                    observationComplete = (observationJob == null)
                )
            }
            responseCompleted.complete(Triple(finalStatus, failure, completedDurationMs))
        }

        try {
            onResponseStarted()
            call.response.headers.append("Cache-Control", "no-cache")
            call.response.headers.append("X-Accel-Buffering", "no")
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            call.respondBytesWriter(contentType = responseContentType, status = response.status) {
                if (logId == null && !isDebug) {
                    try {
                        writeFully(firstBuffer, 0, firstRead)
                        flush()
                        ByteArrayPool.release(firstBuffer)
                        firstBufferReleased = true

                        source.copyTo(this)
                        source.closedCause?.let { throw it }
                    } catch (streamError: Throwable) {
                        if (streamError is kotlinx.coroutines.CancellationException) throw streamError
                        streamErrorCaught = streamError
                        val cloudCode = path.contains("/v1internal")
                        val encoder = ResponseEncoder.newStreamEncoder(cloudCode, modelId)
                        val errFrames = encoder.encode(
                            NeutralStreamChunk.Error(
                                streamError.message ?: "Official stream connection interrupted",
                                502
                            )
                        )
                        errFrames.forEach { frame ->
                            writeFully(frame.toByteArray(Charsets.UTF_8))
                            flush()
                        }
                    } finally {
                        responseDurationMs = timing.elapsedMs()
                    }
                } else {
                    val observationChannel = Channel<PooledChunk>(128, onUndeliveredElement = { it.close() })
                    var deliveryId = 0L
                    observationJob = ActivityStatisticsWorker.observationScope.launch {
                        val observer = OfficialSseByteObserver(onRawEvent = { debugStreamBody?.append(it) })
                        try {
                            for (chunk in observationChannel) {
                                try {
                                    observer.accept(chunk, ::recordObservation)
                                    publishFirstToken()
                                } finally {
                                    chunk.close()
                                }
                            }
                            // 有缺口的未完成帧不能与 EOF 拼接，更不能成为“首字”。
                            if (!observationLost.get()) observer.finish(::recordObservation)
                            publishFirstToken()
                        } catch (t: Throwable) {
                            observationLost.set(true)
                            observationChannel.cancel()
                            if (t is kotlinx.coroutines.CancellationException && !isActive) throw t
                            AppLog.w("Proxy/Passthrough", throwable = t) { "流式旁路观测解析异常" }
                        }
                        val (finalStatus, failure, completedDurationMs) = responseCompleted.await()
                        if (logId != null) {
                            val streamTiming = timingTracker.deliveredSnapshot()
                            val reason = when {
                                observationLost.get() -> SpeedUnmeasurableReason.OBSERVATION_LOST
                                hasUnsupportedContent -> SpeedUnmeasurableReason.UNSUPPORTED_CONTENT
                                totalContentText.exceededLimit -> SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED
                                !totalContentText.isNotEmpty() -> SpeedUnmeasurableReason.INSUFFICIENT_TOKENS
                                else -> SpeedUnmeasurableReason.STATISTICS_PENDING
                            }
                            // 用量先完整落入内存日志供 UI 实时展示；分词队列过载只影响性能指标，不丢弃用量。
                            // 若处于 STATISTICS_PENDING 状态，不在此处刷盘，而是交由 completePerformanceAsync 统一单次落盘，彻底消除写放大。
                            ActivityRecorder.finishActivity(
                                id = logId, statusCode = finalStatus, durationMs = completedDurationMs,
                                errorMessage = failure?.message,
                                errorSource = failure?.let {
                                    if (streamErrorCaught != null) StreamErrorSource.UPSTREAM_TRANSPORT.name
                                    else StreamErrorSource.STUDIO_PROXY.name
                                },
                                firstTokenMs = streamTiming.firstTokenMs, lastTokenMs = streamTiming.lastTokenMs,
                                maxChunkGapMs = streamTiming.maxChunkGapMs,
                                stallCount = streamTiming.stallCount, stallDurationMs = streamTiming.stallDurationMs,
                                meaningfulChunkCount = streamTiming.meaningfulEventCount,
                                speedUnmeasurableReason = reason, isStreaming = true,
                                toolCallName = capturedToolCallName,
                                usage = latestUsage, responseModelId = latestResponseModelId,
                                retryCount = attempt - 1, sessionId = sessionId, hostAccountEmail = hostAccountEmail,
                                routedAccountId = routedAccountId, routedAccountEmail = routedAccountEmail,
                                isRelayed = isRelayed, responseHeaders = responseHeaders,
                                responseBody = debugStreamBody?.toString(),
                                persistToDatabase = (reason != SpeedUnmeasurableReason.STATISTICS_PENDING),
                                observationLost = observationLost.get()
                            )
                            if (reason == SpeedUnmeasurableReason.STATISTICS_PENDING) {
                                ActivityRecorder.completePerformanceAsync(logId, totalContentText, firstChunkText, streamTiming.meaningfulEventCount)
                            }
                        }
                    }
                    observationJob?.invokeOnCompletion { cause ->
                        if (logId != null) ActivityRecorder.completeObservation(logId, observationLost.get() || cause != null)
                        if (cause != null) {
                            observationLost.set(true)
                            observationChannel.cancel()
                        }
                    }

                    try {
                        // 1. 首包先写出并 flush，不等待统计解析。
                        writeFully(firstBuffer, 0, firstRead)
                        flush()
                        val firstDeliveredAt = timing.nowMs()
                        val obsFirstBuffer = ByteArrayPool.acquire(firstRead)
                        System.arraycopy(firstBuffer, 0, obsFirstBuffer, 0, firstRead)
                        val firstChunk = PooledChunk(obsFirstBuffer, firstRead, firstDeliveredAt, deliveryId++)
                        if (observationChannel.trySend(firstChunk).isFailure) {
                            firstChunk.close()
                            observationLost.set(true)
                        }
                        ByteArrayPool.release(firstBuffer)
                        firstBufferReleased = true

                        val buffer = ByteArrayPool.acquire(8192)
                        try {
                            while (!source.isClosedForRead) {
                                val read = source.readAvailable(buffer)
                                if (read <= 0) {
                                    if (read < 0) break
                                    continue
                                }
                                // 2. 先发后审：立即写出给客户端，消除主传输管道上的 JSON 阻塞
                                writeFully(buffer, 0, read)
                                flush()
                                val deliveredAt = timing.nowMs()
                                // 3. 异步旁路投递给后台协程，非阻塞解析 Usage 与 TTFT
                                // 第一次丢帧后停止投递，后台只解析连续前缀，不再复制或逐帧写警告。
                                if (!observationLost.get()) {
                                    val obsBuffer = ByteArrayPool.acquire(read)
                                    System.arraycopy(buffer, 0, obsBuffer, 0, read)
                                    val chunk = PooledChunk(obsBuffer, read, deliveredAt, deliveryId++)
                                    if (observationChannel.trySend(chunk).isFailure) {
                                        chunk.close()
                                        observationLost.set(true)
                                    }
                                }
                            }
                            source.closedCause?.let { throw it }
                        } finally {
                            ByteArrayPool.release(buffer)
                        }
                    } catch (streamError: Throwable) {
                        streamErrorCaught = streamError
                        if (streamError is kotlinx.coroutines.CancellationException) throw streamError
                        val cloudCode = path.contains("/v1internal")
                        val encoder = ResponseEncoder.newStreamEncoder(cloudCode, modelId)
                        val errFrames = encoder.encode(
                            NeutralStreamChunk.Error(
                                streamError.message ?: "Official stream connection interrupted",
                                502
                            )
                        )
                        errFrames.forEach { frame ->
                            writeFully(frame.toByteArray(Charsets.UTF_8))
                            flush()
                        }
                    } finally {
                        responseDurationMs = timing.elapsedMs()
                        if (streamErrorCaught != null || observationLost.get() || observationJob?.isActive != true) {
                            observationChannel.cancel()
                        } else {
                            observationChannel.close()
                        }
                    }
                }
            }
            val isCancelled = isClientCancellationException(streamErrorCaught)
            finishStatistics(if (streamErrorCaught != null) (if (isCancelled) 499 else 502) else status, streamErrorCaught)
        } catch (error: Exception) {
            val isCancelled = isClientCancellationException(error) || isClientCancellationException(streamErrorCaught)
            finishStatistics(if (isCancelled) 499 else 502, streamErrorCaught ?: error)
            if (error is kotlinx.coroutines.CancellationException) throw error
        } finally {
            if (!firstBufferReleased) {
                ByteArrayPool.release(firstBuffer)
                firstBufferReleased = true
            }
        }

        val effectiveError = streamErrorCaught
        val isCancelled = isClientCancellationException(effectiveError)
        return OfficialResponseHandlingResult(
            status = if (effectiveError != null) (if (isCancelled) 499 else 502) else status,
            responseStarted = true,
            errorMessage = effectiveError?.message,
            errorSource = effectiveError?.let {
                if (isCancelled) StreamErrorSource.STUDIO_PROXY else StreamErrorSource.UPSTREAM_TRANSPORT
            }
        )
    }
}

internal fun isClientCancellationException(error: Throwable?): Boolean {
    if (error == null) return false
    if (error is kotlinx.coroutines.CancellationException) return true
    val msg = error.message ?: return false
    return msg.contains("cannot write to channel", ignoreCase = true) ||
            msg.contains("closedwritechannelexception", ignoreCase = true) ||
            msg.contains("connection reset", ignoreCase = true) ||
            msg.contains("broken pipe", ignoreCase = true) ||
            msg.contains("client closed request", ignoreCase = true)
}
