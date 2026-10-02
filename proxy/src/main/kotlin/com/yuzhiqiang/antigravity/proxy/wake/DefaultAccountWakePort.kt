package com.yuzhiqiang.antigravity.proxy.wake

import com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult
import com.yuzhiqiang.antigravity.contracts.port.AccountWakePort
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget
import com.yuzhiqiang.antigravity.logging.AppLog
import io.ktor.client.HttpClient
import io.ktor.client.request.*
import io.ktor.client.statement.*
import io.ktor.http.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.*
import java.util.concurrent.ConcurrentHashMap

class DefaultAccountWakePort(
    private val clientProvider: (AccountInfo) -> HttpClient = { com.yuzhiqiang.antigravity.network.StudioHttpClientFactory.apiClient }
) : AccountWakePort {

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    companion object {
        private const val TAG = "DefaultAccountWakePort"
        private const val DEFAULT_PROJECT_ID = "cloudaicompanion-enterprise"
        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
        private const val CLIENT_HEADER = "antigravity-cockpit"
        private val cachedProjectIds = ConcurrentHashMap<String, String>()

        fun getEndpoints(): List<String> {
            val envUrl = (System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL") ?: System.getenv("ANTIGRAVITY_CLOUD_CODE_URL"))
                ?.trim()
                ?.trimEnd('/')
            if (!envUrl.isNullOrBlank()) {
                return envUrl.split(",")
                    .map { it.trim().trimEnd('/') }
                    .filter { it.isNotEmpty() }
                    .map { if (it.endsWith("/v1internal:streamGenerateContent")) it else "$it/v1internal:streamGenerateContent" }
            }
            return listOf(
                "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent",
                "https://cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
            )
        }
    }

    override suspend fun resolveProjectId(account: AccountInfo, token: String): String {
        cachedProjectIds[account.email]?.let { return it }
        return try {
            withTimeoutOrNull(4.seconds) {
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

    override suspend fun wakeAccount(
        account: AccountInfo,
        target: AccountWakeTarget,
        model: String,
        token: String,
        projectId: String,
        prompt: String
    ): Result<AccountWakeCallResult> {
        val client = clientProvider(account)
        val effectivePrompt = prompt.ifBlank { "hi，你是什么模型" }
        val effectiveModel = model.removePrefix("models/").trim()
        val effectiveProjectId = if (projectId.isBlank() || projectId == "cloudaicompanion-enterprise") {
            DEFAULT_PROJECT_ID
        } else {
            projectId
        }

        // 构造候选探测模型序列：优先尝试选定模型及其别名；若遇到 429/404 限制，自动尝试族内实测可用核心模型激活额度
        val candidateModels = buildList {
            add(effectiveModel)
            // 查验官方目录中该模型的关联候选别名 (canonicalModelId, runtimeModelId, providerModelId)
            com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe.lastParsedModels.firstOrNull {
                it.catalogModelId.equals(effectiveModel, ignoreCase = true) ||
                        it.canonicalModelId?.equals(effectiveModel, ignoreCase = true) == true ||
                        it.runtimeModelId?.equals(effectiveModel, ignoreCase = true) == true ||
                        it.providerModelId?.equals(effectiveModel, ignoreCase = true) == true
            }?.let { official ->
                official.canonicalModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                official.runtimeModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                official.providerModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
            }
            if (target == AccountWakeTarget.GEMINI) {
                com.yuzhiqiang.antigravity.domain.model.account.AccountWakeModelCatalog.DEFAULT_GEMINI_OPTIONS.forEach { add(it.id) }
            } else {
                com.yuzhiqiang.antigravity.domain.model.account.AccountWakeModelCatalog.DEFAULT_CLAUDE_OPTIONS.forEach { add(it.id) }
            }
        }.distinct()

        var lastError: String? = null
        var isRateLimited = false

        for (candidate in candidateModels) {
            val requestPayload = buildJsonObject {
                put("project", effectiveProjectId)
                put("model", candidate)
                putJsonObject("request") {
                    put("model", candidate)
                    putJsonArray("contents") {
                        addJsonObject {
                            put("role", "user")
                            putJsonArray("parts") {
                                addJsonObject {
                                    put("text", effectivePrompt)
                                }
                            }
                        }
                    }
                    putJsonObject("generationConfig") {
                        put("candidateCount", 1)
                    }
                }
            }

            for (endpoint in getEndpoints()) {
                try {
                    val response = withTimeoutOrNull(15.seconds) {
                        client.post(endpoint) {
                            contentType(ContentType.Application.Json)
                            header(HttpHeaders.Authorization, "Bearer $token")
                            header(HttpHeaders.UserAgent, USER_AGENT)
                            header("X-Goog-Api-Client", CLIENT_HEADER)
                            header(HttpHeaders.Accept, "text/event-stream")
                            setBody(requestPayload.toString())
                        }
                    }

                    if (response == null) {
                        lastError = "端点请求超时 (15s): $endpoint"
                        continue
                    }

                    when (response.status) {
                        HttpStatusCode.OK -> {
                            val body = response.bodyAsText()
                            val extractedText = extractResponseText(body)
                            val finalResponse = if (extractedText.isNotBlank()) {
                                extractedText
                            } else {
                                val finishReason = extractFinishReason(body)
                                if (!finishReason.isNullOrBlank()) {
                                    "已成功响应（状态: $finishReason）"
                                } else {
                                    "已成功响应"
                                }
                            }
                            AppLog.i(TAG) { "账号 [${account.email}] 成功唤醒模型 [$candidate]: ${finalResponse.take(50)}" }
                            return Result.success(
                                AccountWakeCallResult(
                                    model = candidate,
                                    responseText = finalResponse
                                )
                            )
                        }
                        HttpStatusCode.TooManyRequests -> {
                            isRateLimited = true
                            lastError = "429: 模型 $candidate 在当前端点受限，尝试备选端点或候选模型"
                            continue
                        }
                        HttpStatusCode.Forbidden -> {
                            lastError = "403: 账号无权限调用 $candidate"
                            continue
                        }
                        HttpStatusCode.NotFound -> {
                            lastError = "404: 模型 $candidate 在当前端点不存在或未就绪"
                            continue
                        }
                        HttpStatusCode.Unauthorized -> {
                            lastError = "401: 凭证已过期"
                            return Result.failure(IllegalStateException(lastError))
                        }
                        else -> {
                            lastError = "HTTP ${response.status.value}: ${response.bodyAsText().take(120)}"
                            continue
                        }
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    lastError = "网络异常: ${e.message}"
                }
            }
        }

        val errPrefix = if (isRateLimited) "429 Rate Limited" else "唤醒失败"
        val fullErrMsg = "$errPrefix: ${lastError ?: "未知错误"}"
        return Result.failure(IllegalStateException(fullErrMsg))
    }

    private fun extractResponseText(raw: String): String {
        val regularSb = StringBuilder()
        val thoughtSb = StringBuilder()

        // 1. 处理 SSE 流格式 (data: { ... })
        if (raw.contains("data:")) {
            raw.lineSequence().forEach { line ->
                val trimmed = line.trim()
                if (trimmed.startsWith("data:")) {
                    val jsonPart = trimmed.removePrefix("data:").trim()
                    if (jsonPart.isNotBlank() && jsonPart != "[DONE]") {
                        try {
                            val obj = json.parseToJsonElement(jsonPart) as? JsonObject
                            if (obj != null) {
                                appendCandidatesText(obj, regularSb, thoughtSb)
                            }
                        } catch (_: Exception) {}
                    }
                }
            }
            val regular = regularSb.toString().trim()
            if (regular.isNotBlank()) return regular
            val thought = thoughtSb.toString().trim()
            if (thought.isNotBlank()) return thought
        }

        // 2. 处理常规 JSON / JSON 数组
        try {
            val element = json.parseToJsonElement(raw)
            when (element) {
                is JsonArray -> {
                    for (item in element) {
                        val obj = item as? JsonObject ?: continue
                        appendCandidatesText(obj, regularSb, thoughtSb)
                    }
                }
                is JsonObject -> {
                    appendCandidatesText(element, regularSb, thoughtSb)
                }
                else -> Unit
            }
            val regular = regularSb.toString().trim()
            if (regular.isNotBlank()) return regular
            val thought = thoughtSb.toString().trim()
            if (thought.isNotBlank()) return thought
        } catch (_: Exception) {}

        // 3. 正则回退匹配 text 字段（兜底）
        return try {
            val regex = """"text"\s*:\s*"((?:[^"\\]|\\.)*)"""".toRegex()
            val matches = regex.findAll(raw).map { it.groupValues[1] }.joinToString("")
            if (matches.isNotBlank()) {
                matches.replace("\\n", "\n").replace("\\\"", "\"").trim()
            } else {
                ""
            }
        } catch (_: Exception) {
            ""
        }
    }

    private fun appendCandidatesText(
        obj: JsonObject,
        regularSb: StringBuilder,
        thoughtSb: StringBuilder
    ) {
        val targetObj = (obj["response"] as? JsonObject) ?: obj
        val candidates = targetObj["candidates"] as? JsonArray ?: return
        for (candidate in candidates) {
            val candObj = candidate as? JsonObject ?: continue
            val content = candObj["content"] as? JsonObject
            val parts = content?.get("parts") as? JsonArray ?: continue
            for (part in parts) {
                val partObj = part as? JsonObject ?: continue
                val text = partObj["text"]?.jsonPrimitive?.contentOrNull
                val isThoughtFlag = try {
                    partObj["thought"]?.jsonPrimitive?.booleanOrNull == true
                } catch (_: Exception) {
                    false
                }
                val thoughtStr = try {
                    partObj["thought"]?.jsonPrimitive?.contentOrNull?.takeIf { it != "true" && it != "false" }
                } catch (_: Exception) {
                    null
                }

                if (!text.isNullOrBlank()) {
                    if (isThoughtFlag) {
                        thoughtSb.append(text)
                    } else {
                        regularSb.append(text)
                    }
                } else if (!thoughtStr.isNullOrBlank()) {
                    thoughtSb.append(thoughtStr)
                }
            }
        }
    }

    private fun extractFinishReason(raw: String): String? {
        return try {
            val regex = """"finishReason"\s*:\s*"([^"]+)"""".toRegex()
            regex.find(raw)?.groupValues?.getOrNull(1)
        } catch (_: Exception) {
            null
        }
    }
}
