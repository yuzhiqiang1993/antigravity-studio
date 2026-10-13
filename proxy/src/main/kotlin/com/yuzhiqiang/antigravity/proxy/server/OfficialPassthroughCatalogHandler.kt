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
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject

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

        val requestId = java.util.UUID.randomUUID().toString()
        if (officialUrlResult.isFailure) {
            var deliveryFailure: NeutralStreamChunk.Error? = null
            val message = officialUrlResult.exceptionOrNull()?.message ?: "Invalid official Cloud Code endpoint"
            try {
                OfficialPassthroughErrorResponder.respondError(
                    call,
                    HttpStatusCode.BadGateway,
                    message,
                    "native_forwarding_failed"
                )
            } catch (error: Throwable) {
                deliveryFailure = logDeliveryFailure(requestId, "downstream-catalog-routing-error", error)
                throw error
            } finally {
                recordFailure(
                    path,
                    null,
                    timing,
                    deliveryFailure?.statusCode ?: 502,
                    deliveryFailure?.message ?: message,
                    errorSource = deliveryFailure?.source ?: StreamErrorSource.STUDIO_PROXY
                )
            }
            return
        }

        var responseStarted = false
        var failureStage = "upstream-request"
        try {
            val officialUrl = officialUrlResult.getOrThrow()
            ProviderAdapter.officialClientFor(officialUrl).preparePost(officialUrl) {
                OfficialPassthroughRequestSupport.applyCatalogRequest(this, call, rawBody)
            }.execute { response ->
                val responseHeaders = if (isDebug) extractResponseHeaders(response.headers) else null
                failureStage = "upstream-read-catalog"
                val body = ProviderAdapter.readResponseBodyText(response).getOrThrow()
                failureStage = "catalog-transform"
                if (response.status.value !in 200..299) {
                    val hasCustomModels = CatalogInjector.customCatalogEntries(configRepository.currentConfig).isNotEmpty()
                    val hasCachedOfficial = !OfficialCatalogProbe.rawOfficialCatalogBody.isNullOrBlank()
                    if (hasCustomModels || hasCachedOfficial) {
                        responseStarted = true
                        AppLog.w("Proxy/Catalog") {
                            "上游官方目录返回 HTTP ${response.status.value}，转入降级模式以保留自定义与缓存模型"
                        }
                        respondCatalogFallback(
                            call = call,
                            path = path,
                            timing = timing,
                            reason = "上游官方目录返回 HTTP ${response.status.value}: ${body.take(200)}",
                            rawBody = rawBody,
                            requestId = requestId
                        )
                        return@execute
                    }
                    responseStarted = true
                    var deliveryFailure: NeutralStreamChunk.Error? = null
                    try {
                        call.respondText(
                            OfficialPassthroughRouting.rewriteOfficialUrls(body, call, actualPortProvider),
                            response.contentType() ?: ContentType.Application.Json,
                            response.status
                        )
                    } catch (error: Throwable) {
                        deliveryFailure = logDeliveryFailure(requestId, "downstream-catalog-delivery", error)
                        throw error
                    } finally {
                        recordFailure(
                            path,
                            null,
                            timing,
                            deliveryFailure?.statusCode ?: response.status.value,
                            deliveryFailure?.message ?: body,
                            errorSource = deliveryFailure?.source ?: StreamErrorSource.UPSTREAM_RESPONSE,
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
                var deliveryFailure: NeutralStreamChunk.Error? = null
                try {
                    call.respondText(
                        OfficialPassthroughRouting.rewriteOfficialUrls(responseJson.toString(), call, actualPortProvider),
                        response.contentType() ?: ContentType.Application.Json,
                        response.status
                    )
                } catch (error: Throwable) {
                    deliveryFailure = logDeliveryFailure(requestId, "downstream-catalog-delivery", error)
                    throw error
                } finally {
                    recordActivity(
                        path = path,
                        modelId = null,
                        timing = timing,
                        status = deliveryFailure?.statusCode ?: response.status.value,
                        message = deliveryFailure?.message,
                        errorSource = deliveryFailure?.source,
                        clientSource = clientSource,
                        requestHeaders = requestHeaders,
                        requestBody = if (isDebug) rawBody else null,
                        responseHeaders = responseHeaders,
                        responseBody = if (isDebug) responseJson.toString() else null
                    )
                }
            }
        } catch (error: Exception) {
            if (responseStarted) throw error
            val failure = requestFailure(error, StreamErrorSource.UPSTREAM_TRANSPORT)
            AppLog.w("Proxy/Catalog", throwable = error) {
                "官方目录失败 requestId=$requestId stage=$failureStage status=${failure.statusCode} source=${failure.source}"
            }
            if (error is CancellationException) {
                recordFailure(
                    path,
                    null,
                    timing,
                    failure.statusCode,
                    failure.message,
                    errorSource = failure.source
                )
                throw error
            }
            respondCatalogFallback(
                call,
                path,
                timing,
                error.message ?: "官方目录获取失败",
                rawBody,
                requestId
            )
        }
    }

    suspend fun respondCatalogFallback(
        call: ApplicationCall,
        path: String,
        timing: RequestTiming,
        reason: String,
        rawBody: String? = null,
        requestId: String = java.util.UUID.randomUUID().toString()
    ) {
        val config = configRepository.currentConfig
        val isDebug = config.isDebugMode
        val requestHeaders = if (isDebug) extractRequestHeaders(call) else null
        val cachedRoot = OfficialCatalogProbe.rawOfficialCatalogBody?.let { raw ->
            runCatching {
                (OfficialPassthroughJson.catalog.parseToJsonElement(raw) as? JsonObject)?.let { parsed ->
                    val cleaned = JsonObject(parsed - "error")
                    val filtered = CatalogInjector.removeDisabledOfficialModels(
                        cleaned,
                        config.disabledOfficialCatalogModelIds
                    )
                    CatalogInjector.applyOfficialCompressionPolicies(
                        filtered,
                        config.compressionPolicyAssignments
                    )
                }
            }.getOrNull()
        }
        val baseCatalog = cachedRoot ?: if (path.contains("fetchAvailableModels")) {
            buildJsonObject {
                put("response", buildJsonObject { put("models", JsonObject(emptyMap())) })
            }
        } else {
            buildJsonObject { put("models", JsonArray(emptyList())) }
        }
        val fallback = CatalogInjector.injectCustomModels(baseCatalog, config)
        val hasCustomModels = CatalogInjector.customCatalogEntries(config).isNotEmpty()
        val canDeliverCatalog = hasCustomModels || cachedRoot != null
        val status = if (canDeliverCatalog) HttpStatusCode.OK else HttpStatusCode.BadGateway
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
        var deliveryFailure: NeutralStreamChunk.Error? = null
        try {
            if (canDeliverCatalog) {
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
            deliveryFailure = logDeliveryFailure(requestId, "downstream-catalog-fallback", error)
            throw error
        } finally {
            recordActivity(
                path = path,
                modelId = null,
                timing = timing,
                status = deliveryFailure?.statusCode ?: status.value,
                message = deliveryFailure?.message ?: if (status == HttpStatusCode.OK) null else finalReason,
                errorSource = deliveryFailure?.source ?: errorSource.takeIf { status != HttpStatusCode.OK },
                clientSource = clientSource,
                requestHeaders = requestHeaders,
                requestBody = if (isDebug) rawBody else null,
                responseBody = if (isDebug) fallback.toString() else null
            )
        }
    }

    private fun logDeliveryFailure(requestId: String, stage: String, error: Throwable): NeutralStreamChunk.Error {
        val failure = requestFailure(error, StreamErrorSource.DOWNSTREAM_TRANSPORT)
        AppLog.w("Proxy/Catalog", throwable = error) {
            "官方目录交付失败 requestId=$requestId stage=$stage status=${failure.statusCode} source=${failure.source}"
        }
        return failure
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
