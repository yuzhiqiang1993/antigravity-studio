package com.yuzhiqiang.antigravity.proxy.screening

import com.yuzhiqiang.antigravity.contracts.port.ClaudeScreeningPort
import com.yuzhiqiang.antigravity.contracts.port.ClaudeTestExecutor
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeModelOption
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import io.ktor.client.HttpClient
import io.ktor.client.request.*
import io.ktor.client.statement.*
import io.ktor.http.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.json.*
import java.util.concurrent.ConcurrentHashMap

class DefaultClaudeScreeningPort(
    private val clientProvider: (AccountInfo) -> HttpClient = { com.yuzhiqiang.antigravity.network.StudioHttpClientFactory.apiClient }
) : ClaudeScreeningPort {
    override val officialModelsFlow: StateFlow<List<OfficialCatalogModel>> = OfficialCatalogProbe.officialModelsFlow
    override val lastParsedModels: List<OfficialCatalogModel> get() = OfficialCatalogProbe.lastParsedModels

    override suspend fun fetchOfficialModels(
        account: AccountInfo,
        tokenRefreshCallback: suspend (String) -> Result<String>
    ): Result<List<OfficialCatalogModel>> {
        return OfficialCatalogProbe.fetchOfficialModels(account, tokenRefreshCallback)
    }

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    companion object {
        private const val TAG = "DefaultClaudeScreeningPort"
        private const val DEFAULT_PROJECT_ID = "aicode-consumers"
        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
        private const val CLIENT_HEADER = "antigravity-cockpit"
        private val cachedProjectIds = ConcurrentHashMap<String, String>()

        fun getEndpoints(): List<String> {
            val envUrl = System.getenv("ANTIGRAVITY_CLOUD_CODE_URL")?.trim()?.trimEnd('/')
            val defaultEndpoints = listOf(
                "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent",
                "https://cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
            )
            return if (!envUrl.isNullOrBlank()) {
                listOf("$envUrl/v1internal:streamGenerateContent") + defaultEndpoints.filterNot { it.startsWith(envUrl) }
            } else {
                defaultEndpoints
            }
        }
    }

    override suspend fun resolveProjectId(account: AccountInfo, token: String): String {
        cachedProjectIds[account.email]?.let { return it }
        return try {
            withTimeoutOrNull(3000L) {
                val client = clientProvider(account)
                for (endpoint in getEndpoints()) {
                    val host = endpoint.substringBefore("/v1internal")
                    try {
                        val response = client.post("$host/v1internal:loadCodeAssist") {
                            header(HttpHeaders.Authorization, "Bearer $token")
                            header(HttpHeaders.UserAgent, USER_AGENT)
                            contentType(ContentType.Application.Json)
                            setBody("""{"metadata":{"ideType":"ANTIGRAVITY"}}""")
                        }
                        if (response.status == HttpStatusCode.OK) {
                            val root = json.parseToJsonElement(response.bodyAsText()) as? JsonObject
                            val p = root?.get("cloudaicompanionProject")?.jsonPrimitive?.contentOrNull
                            if (!p.isNullOrBlank()) {
                                cachedProjectIds[account.email] = p
                                return@withTimeoutOrNull p
                            }
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        AppLog.d(TAG) { "请求 loadCodeAssist 异常: ${e.message}" }
                    }
                }
                null
            } ?: DEFAULT_PROJECT_ID
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            AppLog.d(TAG) { "解析 CloudCode 项目 ID 异常: ${e.message}" }
            DEFAULT_PROJECT_ID
        }
    }

    override val testExecutor: ClaudeTestExecutor = ClaudeTestExecutor { account, model, round, totalRounds, token, projectId ->
        val client = clientProvider(account)
        var roundSuccess = false
        var lastCandidateError: String? = null
        var rateLimitRetryCount = 0
        var failedDueToRateLimit = false

        endpointLoop@ for (endpoint in getEndpoints()) {
            for (candidateModel in model.candidateIds) {
                var attemptCount = 0
                while (attemptCount < 2) {
                    attemptCount++
                    try {
                        val requestPayload = buildJsonObject {
                            put("project", projectId)
                            put("model", candidateModel)
                            putJsonObject("request") {
                                putJsonArray("contents") {
                                    addJsonObject {
                                        put("role", "user")
                                        putJsonArray("parts") {
                                            addJsonObject {
                                                put("text", "ping")
                                            }
                                        }
                                    }
                                }
                                putJsonObject("generationConfig") {
                                    put("candidateCount", 1)
                                    put("maxOutputTokens", 16)
                                }
                            }
                        }

                        val response = client.post(endpoint) {
                            contentType(ContentType.Application.Json)
                            header(HttpHeaders.Authorization, "Bearer $token")
                            header(HttpHeaders.UserAgent, USER_AGENT)
                            header("X-Goog-Api-Client", CLIENT_HEADER)
                            setBody(requestPayload.toString())
                        }

                        when (response.status) {
                            HttpStatusCode.OK -> {
                                val bodyText = response.bodyAsText()
                                if (isValidClaudeResponse(bodyText)) {
                                    roundSuccess = true
                                    break@endpointLoop
                                } else {
                                    lastCandidateError = "响应内容异常"
                                    break
                                }
                            }
                            HttpStatusCode.Forbidden -> {
                                lastCandidateError = "403 Forbidden: 无 Claude 访问权限"
                                break@endpointLoop
                            }
                            HttpStatusCode.TooManyRequests -> {
                                if (rateLimitRetryCount < 3) {
                                    rateLimitRetryCount++
                                    val backoffSec = rateLimitRetryCount * 3
                                    delay(backoffSec * 1000L)
                                    attemptCount--
                                    continue
                                }
                                failedDueToRateLimit = true
                                lastCandidateError = "429: 触发限流（已重试 3 次仍受限）"
                                break
                            }
                            HttpStatusCode.NotFound -> {
                                if (lastCandidateError == null || lastCandidateError.startsWith("404")) {
                                    lastCandidateError = "404: 模型未就绪 ($candidateModel)"
                                }
                                break
                            }
                            HttpStatusCode.Unauthorized -> {
                                lastCandidateError = "401: Token 失效"
                                break
                            }
                            else -> {
                                lastCandidateError = "HTTP ${response.status.value}"
                                break
                            }
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        lastCandidateError = "网络异常: ${e.message}"
                        break
                    }
                }
            }
        }

        if (!roundSuccess) {
            val detail = lastCandidateError ?: "发信未响应"
            val msg = "${model.displayName} 第 $round 轮测试失败 ($detail)"
            if (failedDueToRateLimit) {
                Result.failure(IllegalStateException(msg))
            } else {
                Result.failure(IllegalStateException(msg))
            }
        } else {
            Result.success(Unit)
        }
    }

    private fun isValidClaudeResponse(bodyText: String): Boolean {
        val trimmed = bodyText.trim()
        if (trimmed.isBlank()) return false
        try {
            val element = json.parseToJsonElement(trimmed)
            if (element is JsonArray) {
                return element.any { hasCandidateContent(it) }
            } else if (element is JsonObject) {
                return hasCandidateContent(element)
            }
        } catch (_: Exception) {
            for (line in trimmed.lines()) {
                val clean = line.trim().removePrefix("data:").trim()
                if (clean.isNotBlank() && clean != "[DONE]") {
                    runCatching {
                        val el = json.parseToJsonElement(clean)
                        if (hasCandidateContent(el)) return true
                    }
                }
            }
        }
        return false
    }

    private fun hasCandidateContent(element: JsonElement): Boolean {
        val obj = element as? JsonObject ?: return false
        val targetObj = (obj["response"] as? JsonObject) ?: obj
        val candidates = targetObj["candidates"]?.jsonArray
        if (candidates != null && candidates.isNotEmpty()) {
            val hasValidCandidate = candidates.any { cand ->
                val candObj = cand as? JsonObject ?: return@any false
                val parts = candObj["content"]?.jsonObject?.get("parts")?.jsonArray
                val hasTextOrThought = parts?.any { p ->
                    val pObj = p as? JsonObject ?: return@any false
                    val text = pObj["text"]?.jsonPrimitive?.contentOrNull
                    val thought = pObj["thought"]?.jsonPrimitive?.contentOrNull
                    !text.isNullOrBlank() || !thought.isNullOrBlank()
                } ?: false
                hasTextOrThought || candObj["finishReason"] != null
            }
            if (hasValidCandidate) return true
        }
        val candidatesTokenCount = targetObj["usageMetadata"]
            ?.jsonObject?.get("candidatesTokenCount")?.jsonPrimitive?.contentOrNull?.toIntOrNull()
        return candidatesTokenCount != null && candidatesTokenCount > 0
    }
}

