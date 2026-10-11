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
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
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
import io.ktor.utils.io.ByteWriteChannel
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.writeFully
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withTimeoutOrNull
import java.net.SocketTimeoutException

internal data class OfficialResponseHandlingResult(
    val status: Int,
    val responseStarted: Boolean = false,
    val retryNeeded: Boolean = false,
    val errorMessage: String? = null,
    val errorSource: StreamErrorSource? = null
)

internal class OfficialPassthroughResponseHandler(
    private val nonStreamingReadTimeoutMs: Long = 120_000L,
    private val streamFirstByteTimeoutMs: Long = 60_000L,
    private val streamIdleTimeoutMs: Long = 120_000L,
    private val modelRegistryPort: com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort? = null,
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

        val requestId = logId ?: java.util.UUID.randomUUID().toString()
        val bodyBytes = try {
            withTimeoutOrNull(nonStreamingReadTimeoutMs.milliseconds) {
                ProviderAdapter.readResponseBodyBytes(response).getOrThrow()
            } ?: throw SocketTimeoutException("Official response body read timed out")
        } catch (error: Throwable) {
            logFailure(requestId, "upstream-read-body", error, StreamErrorSource.UPSTREAM_TRANSPORT)
            throw error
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

        var deliveryFailure: NeutralStreamChunk.Error? = null
        try {
            onResponseStarted()
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            val responseBody = if (responseBodyString != null && responseBodyString !== rawBodyText) {
                responseBodyString.toByteArray(Charsets.UTF_8)
            } else {
                bodyBytes
            }
            call.respondBytes(responseBody, responseContentType, response.status)
            if (status in 200..299 && responseBody.isNotEmpty()) {
                logId?.let { ActivityRecorder.updateRequestPhase(it,
                    com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase.RECEIVING_RESPONSE) }
            }
        } catch (error: Throwable) {
            deliveryFailure =
                logFailure(requestId, "downstream-delivery", error, StreamErrorSource.DOWNSTREAM_TRANSPORT)
            throw error
        } finally {
            if (logId != null) {
                val durationMs = timing.elapsedMs()
                val failure = deliveryFailure
                ActivityRecorder.finishActivity(id = logId, statusCode = failure?.statusCode ?: status,
                    durationMs = durationMs, errorMessage = failure?.message, errorSource = failure?.source?.name,
                    isStreaming = false, persistToDatabase = false, observationComplete = false)
                ActivityStatisticsWorker.observationScope.launch {
                    val json = responseBodyString?.let { text ->
                        runCatching { OfficialPassthroughJson.catalog.parseToJsonElement(text) }.getOrNull()
                    }
                    ActivityRecorder.finishActivity(
                        id = logId,
                        statusCode = failure?.statusCode ?: status,
                        durationMs = durationMs,
                        errorMessage = failure?.message,
                        errorSource = failure?.source?.name,
                        usage = json?.let(OfficialPassthroughUsage::parseGeminiUsage),
                        responseModelId = json?.let(OfficialPassthroughUsage::parseResponseModelId),
                        modelRegistry = modelRegistryPort?.snapshot(),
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
        val requestId = logId ?: java.util.UUID.randomUUID().toString()
        val source: ByteReadChannel = try {
            response.body()
        } catch (error: Throwable) {
            logFailure(requestId, "upstream-open-body", error, StreamErrorSource.UPSTREAM_TRANSPORT)
            throw error
        }
        val firstBuffer = ByteArrayPool.acquire(8192)
        var firstBufferReleased = false
        var firstRead = -1
        var firstReadFailure: NeutralStreamChunk.Error? = null
        try {
            val bytesRead = withTimeoutOrNull(streamFirstByteTimeoutMs.milliseconds) {
                source.readAvailable(firstBuffer)
            } ?: throw SocketTimeoutException("Official stream first byte timed out ($streamFirstByteTimeoutMs ms)")
            firstRead = bytesRead
            if (firstRead <= 0) {
                throw source.closedCause ?: java.io.IOException("Stream closed before receiving initial data")
            }
        } catch (error: Throwable) {
            val failure = logFailure(requestId, "upstream-read-first", error, StreamErrorSource.UPSTREAM_TRANSPORT)
            if (error is CancellationException) {
                ByteArrayPool.release(firstBuffer)
                firstBufferReleased = true
                throw error
            }
            firstReadFailure = failure
        }

        firstReadFailure?.let { failure ->
            ByteArrayPool.release(firstBuffer)
            firstBufferReleased = true
            return OfficialResponseHandlingResult(
                status = failure.statusCode,
                retryNeeded = true,
                errorMessage = failure.message,
                errorSource = failure.source
            )
        }

        val timingTracker = StreamTimingTracker(timing.startTimeMs)
        var latestUsage: NeutralUsage? = null
        var latestResponseModelId: String? = null
        var capturedToolCallName: String? = null
        val debugStreamBody = if (isDebug) BoundedDebugTextBuffer() else null
        var streamFailure: NeutralStreamChunk.Error? = null
        var failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
        var failureStage = "downstream-response-start"
        val responseCompleted = kotlinx.coroutines.CompletableDeferred<Triple<Int, NeutralStreamChunk.Error?, Long>>()
        var observationJob: kotlinx.coroutines.Job? = null
        val observationLost = java.util.concurrent.atomic.AtomicBoolean(false)
        var responseDurationMs: Long? = null
        val firstChunkText = PerformanceTextBuffer()
        val totalContentText = PerformanceTextBuffer()
        var firstContentDeliveryId: Long? = null
        var hasUnsupportedContent = false

        fun recordObservation(observation: OfficialSseObservation, atMs: Long, deliveryId: Long) {
            hasUnsupportedContent = hasUnsupportedContent || observation.hasUnsupportedContent
            observation.usage?.let { latestUsage = latestUsage.mergeNonZero(it) }
            observation.responseModelId?.let { respModel ->
                if (latestResponseModelId != respModel) {
                    latestResponseModelId = respModel
                    if (logId != null) {
                        ActivityRecorder.updateResponseModelId(logId, respModel)
                    }
                }
            }
            observation.toolCallName?.let {
                if (capturedToolCallName == null) {
                    capturedToolCallName = it
                    if (logId != null) {
                        ActivityRecorder.updateToolCallName(
                            id = logId,
                            toolCallName = it,
                            target = observation.toolTarget,
                            summary = observation.toolSummary,
                            callId = observation.toolCallId,
                            deliveredAtMillis = atMs
                        )
                    }
                }
            }
            if (observation.hasMeaningfulContent) {
                timingTracker.recordMeaningfulContent(atMs)
                timingTracker.recordDelivery(atMs, deliversText = observation.hasTextContent)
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
        var publishedFirstText = false
        fun publishFirstToken() {
            if (logId == null) return
            if (!publishedFirstText) {
                timingTracker.deliveredSnapshot().firstTextMs?.let {
                    ActivityRecorder.updateFirstText(logId, it)
                    publishedFirstText = true
                }
            }
            if (publishedFirstToken) return
            val firstTokenMs = timingTracker.deliveredSnapshot().firstTokenMs ?: return
            ActivityRecorder.updateFirstToken(logId, firstTokenMs)
            publishedFirstToken = true
        }


        fun finishStatistics(finalStatus: Int, failure: NeutralStreamChunk.Error?) {
            val completedDurationMs = responseDurationMs ?: timing.elapsedMs()
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId, statusCode = finalStatus, durationMs = completedDurationMs,
                    errorMessage = failure?.message,
                    errorSource = failure?.source?.name,
                    speedUnmeasurableReason = if (observationJob == null) SpeedUnmeasurableReason.OBSERVATION_LOST
                    else SpeedUnmeasurableReason.STATISTICS_PENDING,
                    toolCallName = capturedToolCallName,
                    persistToDatabase = (observationJob == null),
                    observationComplete = (observationJob == null)
                )
            }
            responseCompleted.complete(Triple(finalStatus, failure, completedDurationMs))
        }

        suspend fun ByteWriteChannel.handleStreamFailure(error: Throwable) {
            val failure = streamFailure ?: logFailure(requestId, failureStage, error, failureSource)
            streamFailure = failure
            if (error is CancellationException) throw error
            if (failureSource != StreamErrorSource.UPSTREAM_TRANSPORT) return
            try {
                failureSource = StreamErrorSource.STUDIO_ADAPTER
                failureStage = "stream-error-encode"
                val encoder = ResponseEncoder.newStreamEncoder(path.contains("/v1internal"), modelId)
                val frames = encoder.encode(failure)
                for (frame in frames) {
                    failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
                    failureStage = "downstream-write-error-frame"
                    writeFully(frame.toByteArray(Charsets.UTF_8))
                    failureStage = "downstream-flush-error-frame"
                    flush()
                }
            } catch (deliveryError: Throwable) {
                // 错误帧交付失败不能覆盖已确定的上游根因。
                logFailure(requestId, failureStage, deliveryError, failureSource)
                if (deliveryError is CancellationException) throw deliveryError
            }
        }

        try {
            onResponseStarted()
            call.response.headers.append("Cache-Control", "no-cache")
            call.response.headers.append("X-Accel-Buffering", "no")
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            call.respondBytesWriter(contentType = responseContentType, status = response.status) {
                if (logId == null && !isDebug) {
                    try {
                        failureStage = "downstream-write-first"
                        writeFully(firstBuffer, 0, firstRead)
                        failureStage = "downstream-flush-first"
                        flush()
                        // 仍复用同一缓冲直传，但读写分开，避免把上游 reset 当成客户端断连。
                        while (!source.isClosedForRead) {
                            // 主动检测下游宿主是否已断连，避免在 readAvailable 上无限等待上游。
                            if (isClosedForWrite) break
                            currentCoroutineContext().ensureActive()
                            failureSource = StreamErrorSource.UPSTREAM_TRANSPORT
                            failureStage = "upstream-read"
                            val read = withTimeoutOrNull(streamIdleTimeoutMs.milliseconds) {
                                source.readAvailable(firstBuffer)
                            } ?: throw SocketTimeoutException("Official stream idle timed out ($streamIdleTimeoutMs ms)")
                            if (read < 0) break
                            if (read == 0) continue
                            failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
                            failureStage = "downstream-write"
                            writeFully(firstBuffer, 0, read)
                            failureStage = "downstream-flush"
                            flush()
                        }
                        failureSource = StreamErrorSource.UPSTREAM_TRANSPORT
                        failureStage = "upstream-close"
                        source.closedCause?.let { throw it }
                    } catch (streamError: Throwable) {
                        handleStreamFailure(streamError)
                    } finally {
                        responseDurationMs = timing.elapsedMs()
                        ByteArrayPool.release(firstBuffer)
                        firstBufferReleased = true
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
                            if (t is CancellationException && !isActive) throw t
                            AppLog.w(
                                "Proxy/Passthrough",
                                throwable = t
                            ) { "流式旁路观测解析异常 requestId=$requestId stage=observation" }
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
                                errorSource = failure?.source?.name,
                                firstTextMs = streamTiming.firstTextMs,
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
                                observationLost = observationLost.get(),
                                modelRegistry = modelRegistryPort?.snapshot()
                            )
                            if (reason == SpeedUnmeasurableReason.STATISTICS_PENDING) {
                                ActivityRecorder.completePerformanceAsync(
                                    logId,
                                    totalContentText,
                                    firstChunkText,
                                    streamTiming.meaningfulEventCount
                                )
                            }
                        }
                    }
                    observationJob.invokeOnCompletion { cause ->
                        if (logId != null) ActivityRecorder.completeObservation(
                            logId,
                            observationLost.get() || cause != null
                        )
                        if (cause != null) {
                            observationLost.set(true)
                            observationChannel.cancel()
                        }
                    }

                    try {
                        // 1. 首包先写出并 flush，不等待统计解析。
                        failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
                        failureStage = "downstream-write-first"
                        writeFully(firstBuffer, 0, firstRead)
                        failureStage = "downstream-flush-first"
                        flush()
                        val firstDeliveredAt = timing.nowMs()
                        failureSource = StreamErrorSource.STUDIO_PROXY
                        failureStage = "observation-enqueue"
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
                                // 主动检测下游宿主是否已断连，避免在 readAvailable 上无限等待上游。
                                if (isClosedForWrite) break
                                currentCoroutineContext().ensureActive()
                                failureSource = StreamErrorSource.UPSTREAM_TRANSPORT
                                failureStage = "upstream-read"
                                val read = withTimeoutOrNull(streamIdleTimeoutMs.milliseconds) {
                                    source.readAvailable(buffer)
                                } ?: throw SocketTimeoutException("Official stream idle timed out ($streamIdleTimeoutMs ms)")
                                if (read <= 0) {
                                    if (read < 0) break
                                    continue
                                }
                                // 2. 先发后审：立即写出给客户端，消除主传输管道上的 JSON 阻塞
                                failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
                                failureStage = "downstream-write"
                                writeFully(buffer, 0, read)
                                failureStage = "downstream-flush"
                                flush()
                                val deliveredAt = timing.nowMs()
                                failureSource = StreamErrorSource.STUDIO_PROXY
                                failureStage = "observation-enqueue"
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
                            failureSource = StreamErrorSource.UPSTREAM_TRANSPORT
                            failureStage = "upstream-close"
                            source.closedCause?.let { throw it }
                        } finally {
                            ByteArrayPool.release(buffer)
                        }
                    } catch (streamError: Throwable) {
                        handleStreamFailure(streamError)
                    } finally {
                        responseDurationMs = timing.elapsedMs()
                        if (streamFailure != null || observationLost.get() || !observationJob.isActive) {
                            observationChannel.cancel()
                        } else {
                            observationChannel.close()
                        }
                    }
                }
                failureSource = StreamErrorSource.DOWNSTREAM_TRANSPORT
                failureStage = "downstream-response-complete"
            }
            finishStatistics(streamFailure?.statusCode ?: status, streamFailure)
        } catch (error: Throwable) {
            val failure = streamFailure ?: logFailure(requestId, failureStage, error, failureSource)
            streamFailure = failure
            finishStatistics(failure.statusCode, failure)
            if (error is CancellationException) throw error
        } finally {
            if (!firstBufferReleased) {
                ByteArrayPool.release(firstBuffer)
                firstBufferReleased = true
            }
        }

        return OfficialResponseHandlingResult(
            status = streamFailure?.statusCode ?: status,
            responseStarted = true,
            errorMessage = streamFailure?.message,
            errorSource = streamFailure?.source
        )
    }

    private fun logFailure(
        logId: String?,
        stage: String,
        error: Throwable,
        source: StreamErrorSource
    ): NeutralStreamChunk.Error {
        val failure = requestFailure(error, source)
        AppLog.w("Proxy/Passthrough", throwable = error) {
            "官方透传失败 requestId=$logId stage=$stage status=${failure.statusCode} source=${failure.source}"
        }
        return failure
    }
}
