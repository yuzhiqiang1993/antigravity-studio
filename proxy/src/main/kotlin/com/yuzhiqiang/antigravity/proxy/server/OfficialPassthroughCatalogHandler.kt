package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.service.resolveActivityIdentity
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import io.ktor.client.request.preparePost
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.queryString
import io.ktor.server.response.respondText
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal class OfficialPassthroughCatalogHandler(
    private val configRepository: ConfigRepository,
    private val actualPortProvider: () -> Int,
    private val modelRegistryPort: ModelRegistryPort
) {
    suspend fun forwardOfficialCatalog(
        call: ApplicationCall,
        path: String,
        rawBody: String,
        timing: RequestTiming
    ) {
        val officialUrlResult = OfficialPassthroughRouting.officialUrl(
            path,
            call.request.queryString(),
            actualPortProvider
        )
        val isDebug = configRepository.currentConfig.isDebugMode
        val requestHeaders = if (isDebug) extractRequestHeaders(call) else null

        if (officialUrlResult.isFailure) {
            val message = officialUrlResult.exceptionOrNull()?.message ?: "Invalid official Cloud Code endpoint"
            try {
                OfficialPassthroughErrorResponder.respondError(
                    call,
                    HttpStatusCode.BadGateway,
                    message,
                    "native_forwarding_failed"
                )
            } finally {
                recordFailure(
                    path,
                    null,
                    timing,
                    502,
                    message,
                    errorSource = StreamErrorSource.STUDIO_PROXY
                )
            }
            return
        }

        var responseStarted = false
        try {
            val officialUrl = officialUrlResult.getOrThrow()
            ProviderAdapter.officialClientFor(officialUrl).preparePost(officialUrl) {
                OfficialPassthroughRequestSupport.applyCatalogRequest(this, call, rawBody)
            }.execute { response ->
                val responseHeaders = if (isDebug) extractResponseHeaders(response.headers) else null
                val body = ProviderAdapter.readResponseBodyText(response).getOrElse { error ->
                    throw IllegalStateException(error.message ?: "Failed to read official catalog response", error)
                }
                if (response.status.value !in 200..299) {
                    responseStarted = true
                    var deliveryError: Throwable? = null
                    try {
                        call.respondText(
                            OfficialPassthroughRouting.rewriteOfficialUrls(body, call, actualPortProvider),
                            response.contentType() ?: ContentType.Application.Json,
                            response.status
                        )
                    } catch (error: Throwable) {
                        deliveryError = error
                        throw error
                    } finally {
                        recordFailure(
                            path,
                            null,
                            timing,
                            if (deliveryError == null) response.status.value else 502,
                            deliveryError?.message ?: body,
                            errorSource = if (deliveryError == null) StreamErrorSource.UPSTREAM_RESPONSE else StreamErrorSource.STUDIO_PROXY,
                            requestHeaders = requestHeaders,
                            requestBody = if (isDebug) rawBody else null,
                            responseHeaders = responseHeaders,
                            responseBody = if (isDebug) body else null
                        )
                    }
                    return@execute
                }
                val parsedRoot = OfficialPassthroughJson.catalog.parseToJsonElement(body) as? JsonObject
                    ?: throw IllegalStateException("官方目录响应不是 JSON 对象")
                val root = JsonObject(parsedRoot - "error")
                val excludedCustomIds = configRepository.currentConfig.providerModelBindings
                    .map { it.bindingId }
                    .toSet()
                OfficialCatalogProbe.setRawOfficialCatalog(body, excludedCustomIds)
                val filtered = CatalogInjector.removeDisabledOfficialModels(
                    root,
                    configRepository.currentConfig.disabledOfficialCatalogModelIds
                )
                val overridden = CatalogInjector.applyOfficialCompressionPolicies(
                    filtered,
                    configRepository.currentConfig.compressionPolicyAssignments
                )
                val responseJson = CatalogInjector.injectCustomModels(overridden, configRepository.currentConfig)
                val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call)
                responseStarted = true
                var deliveryError: Throwable? = null
                try {
                    call.respondText(
                        OfficialPassthroughRouting.rewriteOfficialUrls(responseJson.toString(), call, actualPortProvider),
                        response.contentType() ?: ContentType.Application.Json,
                        response.status
                    )
                } catch (error: Throwable) {
                    deliveryError = error
                    throw error
                } finally {
                    recordActivity(
                        path = path,
                        modelId = null,
                        timing = timing,
                        status = if (deliveryError == null) response.status.value else 502,
                        message = deliveryError?.message,
                        errorSource = deliveryError?.let { StreamErrorSource.STUDIO_PROXY },
                        clientSource = clientSource,
                        requestHeaders = requestHeaders,
                        requestBody = if (isDebug) rawBody else null,
                        responseHeaders = responseHeaders,
                        responseBody = if (isDebug) responseJson.toString() else null
                    )
                }
            }
        } catch (error: Exception) {
            if (error is kotlinx.coroutines.CancellationException || responseStarted) throw error
            respondCatalogFallback(
                call,
                path,
                timing,
                error.message ?: "官方目录获取失败",
                rawBody
            )
        }
    }

    suspend fun respondCatalogFallback(
        call: ApplicationCall,
        path: String,
        timing: RequestTiming,
        reason: String,
        rawBody: String? = null
    ) {
        val config = configRepository.currentConfig
        val isDebug = config.isDebugMode
        val requestHeaders = if (isDebug) extractRequestHeaders(call) else null
        val baseCatalog = if (path.contains("fetchAvailableModels")) {
            buildJsonObject {
                put("response", buildJsonObject { put("models", JsonObject(emptyMap())) })
            }
        } else {
            buildJsonObject { put("models", JsonArray(emptyList())) }
        }
        val fallback = CatalogInjector.injectCustomModels(baseCatalog, config)
        val hasCustomModels = CatalogInjector.customCatalogEntries(config).isNotEmpty()
        val status = if (hasCustomModels) HttpStatusCode.OK else HttpStatusCode.BadGateway
        val errorSource = if (reason.contains("JSON", ignoreCase = true) || reason.contains("解析")) {
            StreamErrorSource.STUDIO_ADAPTER
        } else {
            StreamErrorSource.UPSTREAM_TRANSPORT
        }
        val finalReason = if (status == HttpStatusCode.BadGateway) {
            ByokForwardHandler.toUserFacingError(
                NeutralStreamChunk.Error(reason, status.value, source = errorSource),
                includeSystemProxyGuidance = true
            ).message
        } else {
            reason
        }
        val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call)
        var deliveryError: Throwable? = null
        try {
            if (hasCustomModels) {
                call.respondText(
                    OfficialPassthroughRouting.rewriteOfficialUrls(fallback.toString(), call, actualPortProvider),
                    ContentType.Application.Json,
                    HttpStatusCode.OK
                )
                return
            }
            OfficialPassthroughErrorResponder.respondError(
                call,
                status,
                finalReason,
                if (status == HttpStatusCode.BadGateway) "native_forwarding_failed" else "internal"
            )
        } catch (error: Throwable) {
            deliveryError = error
            throw error
        } finally {
            recordActivity(
                path = path,
                modelId = null,
                timing = timing,
                status = if (deliveryError == null) status.value else 502,
                message = deliveryError?.message ?: if (status == HttpStatusCode.OK) null else finalReason,
                errorSource = if (deliveryError != null) StreamErrorSource.STUDIO_PROXY else errorSource.takeIf { status != HttpStatusCode.OK },
                clientSource = clientSource,
                requestHeaders = requestHeaders,
                requestBody = if (isDebug) rawBody else null,
                responseBody = if (isDebug) fallback.toString() else null
            )
        }
    }

    private fun recordFailure(
        path: String,
        modelId: String?,
        timing: RequestTiming,
        status: Int,
        message: String?,
        method: String = "POST",
        errorSource: StreamErrorSource = StreamErrorSource.STUDIO_PROXY,
        clientSource: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null
    ) {
        recordActivity(
            path,
            modelId,
            timing,
            status,
            message,
            method,
            errorSource = errorSource,
            clientSource = clientSource,
            requestHeaders = requestHeaders,
            requestBody = requestBody,
            responseHeaders = responseHeaders,
            responseBody = responseBody
        )
    }

    private fun recordActivity(
        path: String,
        modelId: String?,
        timing: RequestTiming,
        status: Int,
        message: String?,
        method: String = "POST",
        errorSource: StreamErrorSource? = null,
        clientSource: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null
    ) {
        if (!configRepository.currentConfig.collectNonChatLogs) return
        ActivityRecorder.record(
            method = method,
            path = path,
            modelIdentity = modelId?.let {
                ModelObservation(requestedModelId = it, catalogModelId = it).resolveActivityIdentity(modelRegistryPort.snapshot())
            },
            clientSource = clientSource,
            providerName = "Official Cloud Code",
            statusCode = status,
            durationMs = timing.elapsedMs(),
            isOfficialPassthrough = true,
            timestamp = timing.wallTimeMs,
            errorMessage = message,
            errorSource = errorSource?.name,
            requestHeaders = requestHeaders,
            requestBody = requestBody,
            responseHeaders = responseHeaders,
            responseBody = responseBody
        )
    }
}
