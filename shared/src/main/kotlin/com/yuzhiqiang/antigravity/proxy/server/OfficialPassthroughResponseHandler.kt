package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import com.yuzhiqiang.antigravity.proxy.model.StreamErrorSource
import io.ktor.client.call.body
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.contentType
import io.ktor.server.application.ApplicationCall
import io.ktor.server.response.respondBytes
import io.ktor.server.response.respondBytesWriter
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.writeFully
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.JsonElement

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
        val bodyReadyMs = timing.elapsedMs()

        val responseBodyString = if (OfficialPassthroughRouting.isTextualContentType(responseContentType)) {
            OfficialPassthroughRouting.rewriteOfficialUrls(
                bodyBytes.toString(Charsets.UTF_8),
                call,
                actualPortProvider
            )
        } else {
            null
        }

        val nonStreamingJson = responseBodyString?.let { text ->
            runCatching { OfficialPassthroughJson.catalog.parseToJsonElement(text) }.getOrNull()
        }
        val nonStreamingUsage = nonStreamingJson?.let(OfficialPassthroughUsage::parseGeminiUsage)
        val nonStreamingResponseModelId = nonStreamingJson?.let(OfficialPassthroughUsage::parseResponseModelId)

        var deliveryError: Throwable? = null
        try {
            onResponseStarted()
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            val responseBody = responseBodyString?.toByteArray(Charsets.UTF_8) ?: bodyBytes
            call.respondBytes(responseBody, responseContentType, response.status)
        } catch (error: Throwable) {
            deliveryError = error
            throw error
        } finally {
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = if (deliveryError == null) status else 502,
                    durationMs = timing.elapsedMs(),
                    firstByteMs = bodyReadyMs,
                    errorMessage = deliveryError?.message,
                    errorSource = deliveryError?.let { StreamErrorSource.STUDIO_PROXY.name },
                    usage = nonStreamingUsage,
                    responseModelId = nonStreamingResponseModelId,
                    retryCount = attempt - 1,
                    sessionId = sessionId,
                    hostAccountEmail = hostAccountEmail,
                    routedAccountId = routedAccountId,
                    routedAccountEmail = routedAccountEmail,
                    isRelayed = isRelayed,
                    responseHeaders = responseHeaders,
                    responseBody = if (isDebug) (responseBodyString ?: bodyBytes.decodeToString()) else null
                )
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
        val firstBuffer = ByteArray(8192)
        var firstRead = -1
        var firstReadError: Throwable? = null
        var firstReadAt = timing.startTimeMs
        try {
            firstRead = source.readAvailable(firstBuffer)
            firstReadAt = timing.nowMs()
        } catch (error: Throwable) {
            if (error is kotlinx.coroutines.CancellationException) throw error
            firstReadError = error
        }

        if (firstReadError != null || firstRead <= 0) {
            return OfficialResponseHandlingResult(
                status = 502,
                retryNeeded = true,
                errorMessage = firstReadError?.message ?: "Stream closed before receiving initial data",
                errorSource = StreamErrorSource.UPSTREAM_TRANSPORT
            )
        }

        var lastReadAt = firstReadAt
        val timingTracker = StreamTimingTracker(timing.startTimeMs).apply { recordFirstByte(firstReadAt) }
        var latestUsage: NeutralUsage? = null
        var latestResponseModelId: String? = null
        val sseBuffer = StringBuilder()
        val debugStreamBody = if (isDebug) BoundedDebugTextBuffer() else null
        var streamErrorCaught: Throwable? = null

        fun recordObservation(observation: OfficialSseObservation, atMs: Long) {
            observation.usage?.let { latestUsage = it }
            observation.responseModelId?.let { latestResponseModelId = it }
            if (observation.hasMeaningfulContent) {
                timingTracker.recordMeaningfulContent(atMs)
            }
        }

        var publishedFirstToken = false
        fun publishFirstToken() {
            timingTracker.recordDelivery()
            if (publishedFirstToken || logId == null) return
            val firstTokenMs = timingTracker.deliveredSnapshot().firstTokenMs ?: return
            ActivityRecorder.updateFirstToken(logId, firstTokenMs)
            publishedFirstToken = true
        }

        try {
            onResponseStarted()
            call.response.headers.append("Cache-Control", "no-cache")
            call.response.headers.append("X-Accel-Buffering", "no")
            OfficialPassthroughHttpSupport.copyForwardResponseHeaders(call, response)
            call.respondBytesWriter(contentType = responseContentType, status = response.status) {
                val firstText = firstBuffer.decodeToString(0, firstRead)
                debugStreamBody?.append(firstText)
                sseBuffer.append(firstText)
                // 先记录上游 read 完成时刻，再执行可能受下游背压影响的写出。
                OfficialPassthroughUsage.extractObservationFromSseBuffer(sseBuffer) {
                    recordObservation(it, firstReadAt)
                }
                writeFully(firstBuffer, 0, firstRead)
                flush()
                // 观测时刻保持上游 read 时间，实时 TTFT 只在对应内容交付成功后发布。
                publishFirstToken()

                val buffer = ByteArray(8192)
                try {
                    while (!source.isClosedForRead) {
                        val read = source.readAvailable(buffer)
                        if (read <= 0) {
                            if (read < 0) break
                            continue
                        }
                        lastReadAt = timing.nowMs()
                        val chunkText = buffer.decodeToString(0, read)
                        debugStreamBody?.append(chunkText)
                        sseBuffer.append(chunkText)
                        OfficialPassthroughUsage.extractObservationFromSseBuffer(sseBuffer) {
                            recordObservation(it, lastReadAt)
                        }
                        writeFully(buffer, 0, read)
                        flush()
                        publishFirstToken()
                    }
                    // 仅正常 EOF 才解析残帧，沿用最后 read 时刻，不把交付尾部等待计为产出。
                    OfficialPassthroughUsage.extractObservationFromSseBuffer(sseBuffer, isFinal = true) {
                        recordObservation(it, lastReadAt)
                    }
                    publishFirstToken()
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
                }
            }
            val streamTiming = timingTracker.deliveredSnapshot()
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = if (streamErrorCaught != null) 502 else status,
                    durationMs = timing.elapsedMs(),
                    firstByteMs = streamTiming.firstByteMs,
                    firstTokenMs = streamTiming.firstTokenMs,
                    lastTokenMs = streamTiming.lastTokenMs,
                    maxChunkGapMs = streamTiming.maxChunkGapMs,
                    stallCount = streamTiming.stallCount,
                    stallDurationMs = streamTiming.stallDurationMs,
                    usage = latestUsage,
                    responseModelId = latestResponseModelId,
                    errorMessage = streamErrorCaught?.message,
                    errorSource = streamErrorCaught?.let { StreamErrorSource.UPSTREAM_TRANSPORT.name },
                    retryCount = attempt - 1,
                    sessionId = sessionId,
                    hostAccountEmail = hostAccountEmail,
                    routedAccountId = routedAccountId,
                    routedAccountEmail = routedAccountEmail,
                    isRelayed = isRelayed,
                    responseHeaders = responseHeaders,
                    responseBody = debugStreamBody?.toString()
                )
            }
        } catch (error: Exception) {
            val streamTiming = timingTracker.deliveredSnapshot()
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = 502,
                    durationMs = timing.elapsedMs(),
                    errorMessage = streamErrorCaught?.message ?: error.message,
                    errorSource = if (streamErrorCaught != null) {
                        StreamErrorSource.UPSTREAM_TRANSPORT.name
                    } else {
                        StreamErrorSource.STUDIO_PROXY.name
                    },
                    usage = latestUsage,
                    responseModelId = latestResponseModelId,
                    firstByteMs = streamTiming.firstByteMs,
                    firstTokenMs = streamTiming.firstTokenMs,
                    lastTokenMs = streamTiming.lastTokenMs,
                    maxChunkGapMs = streamTiming.maxChunkGapMs,
                    stallCount = streamTiming.stallCount,
                    stallDurationMs = streamTiming.stallDurationMs,
                    retryCount = attempt - 1,
                    sessionId = sessionId,
                    routedAccountId = routedAccountId,
                    routedAccountEmail = routedAccountEmail,
                    isRelayed = isRelayed,
                    responseHeaders = responseHeaders,
                    responseBody = debugStreamBody?.toString()
                )
            }
            if (error is kotlinx.coroutines.CancellationException) throw error
        }

        return OfficialResponseHandlingResult(
            status = status,
            responseStarted = true
        )
    }
}
