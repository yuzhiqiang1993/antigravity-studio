package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.logging.AppLog
import io.ktor.client.HttpClient
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.preparePost
import io.ktor.client.request.setBody
import io.ktor.client.statement.bodyAsText
import io.ktor.client.statement.bodyAsChannel
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.*
import java.util.concurrent.ConcurrentHashMap

/**
 * 专职管理 Google Cloud Code streamGenerateContent 请求体构造、模型回退与 OAuth Token 自动刷新。
 */
class CloudCodeAiTitleClient(
    private val accountStore: AccountPersistence? = null,
    private val tokenRefresher: (suspend (refreshToken: String) -> Result<OAuthTokens>)? = null,
    private val configStore: ConfigRepository? = null,
    httpClient: HttpClient? = null,
    private val responseParser: LlmTitleResponseParser = LlmTitleResponseParser(),
    private val readExternalAccount: () -> AccountInfo? = { null },
    private val accountClientProvider: ((AccountInfo?) -> HttpClient)? = null,
    private val json: Json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }
) {
    private val httpClient: HttpClient = httpClient ?: HttpClient()
    companion object {
        private const val TAG = "CloudCodeAiTitleClient"
        private const val DEFAULT_PROJECT_ID = "cloudaicompanion-enterprise"

        private val cachedProjectIds = ConcurrentHashMap<String, String>()

        // 标题生成与项目查询统一使用 daily Cloud Code 端点。
        val STREAM_GENERATE_ENDPOINTS = listOf(
            "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
        )

        // 官方候选模型梯队（限定官方 Gemini 模型）
        val CANDIDATE_MODELS = AppConfig.OFFICIAL_GEMINI_TITLE_MODELS

        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
        private val TAG_BLOCK_REGEX = Regex("""<(identity|customizations|user_rules|artifacts|skills|mcp_servers)\b[^>]*>[\s\S]*?<\/\1>""", RegexOption.IGNORE_CASE)
        private val CODE_BLOCK_REGEX = Regex("""```[\s\S]*?```""")
        private val NEWLINE_CONSECUTIVE_REGEX = Regex("""\n{3,}""")
        private const val CLIENT_HEADER = "antigravity-cockpit"

        private const val TOTAL_TIMEOUT_MS = 30_000L
        private const val ATTEMPT_TIMEOUT_MS = 12_000L

        private val titlePromptTemplate by lazy {
            requireNotNull(CloudCodeAiTitleClient::class.java.getResourceAsStream("/prompts/session-title.txt")) {
                "Missing session title prompt resource"
            }.bufferedReader(Charsets.UTF_8).use { it.readText().trim() }
        }

        private fun titleSystemPrompt(isZh: Boolean): String = titlePromptTemplate
            .replace("{{TITLE_LANGUAGE}}", if (isZh) "中文" else "英文")
            .replace("{{MAX_TITLE_LENGTH}}", if (isZh) {
                "${SessionTitleRules.MAX_AI_TITLE_LENGTH_ZH}个字"
            } else {
                "${SessionTitleRules.MAX_AI_TITLE_WORDS_EN}个单词"
            })

    }

    /**
     * 多层级账号嗅探与 Token 智能刷新，发起云端大模型调用
     */
    suspend fun tryGenerateWithLlm(
        contextText: String,
        currentTitle: String?,
        isZh: Boolean = (java.util.Locale.getDefault().language == "zh"),
        rejectedTitles: List<String> = emptyList()
    ): List<String> {
        val accepted = mutableListOf<String>()
        val result = withTimeoutOrNull(TOTAL_TIMEOUT_MS.milliseconds) {
            // 不足四条时仅补一次，补生成排除已有候选并共享总预算。
            repeat(2) { round ->
                try {
                    accepted += generateWithLlm(
                        contextText, currentTitle, isZh, rejectedTitles + accepted,
                        round > 0, 4 - accepted.size
                    ).take(4 - accepted.size)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (error: Exception) {
                    if (accepted.isEmpty()) throw error
                    AppLog.w(TAG, error) { "补生成失败，保留已生成的候选标题" }
                    return@withTimeoutOrNull accepted.toList()
                }
                if (accepted.size == 4) return@withTimeoutOrNull accepted.toList()
            }
            check(accepted.isNotEmpty()) { "云端未返回有效的新标题" }
            accepted.toList()
        }
        return result ?: accepted.takeIf { it.isNotEmpty() }?.toList()
            ?: error("云端标题生成超过30秒")
    }

    private suspend fun generateWithLlm(
        contextText: String, currentTitle: String?, isZh: Boolean,
        rejectedTitles: List<String>, regenerate: Boolean, requestedCount: Int
    ): List<String> {
        val account = resolveAvailableAccount() ?: run {
            AppLog.w(TAG) { "未检测到已登录的有效账号，无法发起云端 AI 提炼标题请求" }
            error("没有可用的登录账号")
        }
        var token = account.tokens.accessToken

        suspend fun refreshToken(): Boolean {
            val refresher = tokenRefresher ?: return false
            if (account.tokens.refreshToken.isBlank()) return false
            return try {
                val newTokens = refresher(account.tokens.refreshToken).getOrNull() ?: return false
                if (newTokens.accessToken.isBlank()) return false
                token = newTokens.accessToken
                accountStore?.updateTokens(account.email, newTokens)
                true
            } catch (ce: CancellationException) {
                throw ce
            } catch (error: Exception) {
                AppLog.w(TAG, error) { "刷新标题请求凭据失败" }
                false
            }
        }

        val nowSec = System.currentTimeMillis() / 1000L
        if (token.isBlank() || account.tokens.expiryTimestamp <= nowSec + 60L) refreshToken()
        if (token.isBlank()) error("没有可用的访问凭据")

        val prompt = buildPrompt(contextText, currentTitle, isZh, rejectedTitles, regenerate, requestedCount)
        val preferredModel = configStore?.currentConfig?.aiTitleModel?.trim()
        val modelsToTry = if (!preferredModel.isNullOrBlank()) {
            listOf(preferredModel) + (CANDIDATE_MODELS - preferredModel)
        } else {
            CANDIDATE_MODELS
        }
        val projectId = resolveProjectId(account, token)
        val client = if (account.proxyConfig?.isValid() == true && accountClientProvider != null) {
            accountClientProvider.invoke(account)
        } else {
            httpClient
        }
        var authRetried = false
        var attempts = 0
        var lastHttpError: String? = null
        var lastFailure = "云端标题服务暂时不可用"

        // 模型不可用、限流或网络故障时，在同一 daily 端点内有限切换模型。
        modelLoop@ for (model in modelsToTry) {
            val requestPayload = buildJsonObject {
                put("project", projectId)
                put("model", model)
                putJsonObject("request") {
                    putJsonObject("systemInstruction") {
                        putJsonArray("parts") {
                            addJsonObject { put("text", titleSystemPrompt(isZh)) }
                        }
                    }
                    putJsonArray("contents") {
                        addJsonObject {
                            put("role", "user")
                            putJsonArray("parts") { addJsonObject { put("text", prompt) } }
                        }
                    }
                    putJsonObject("generationConfig") {
                        put("candidateCount", 1)
                        put("maxOutputTokens", 2048)
                        put("temperature", 0.2)
                    }
                }
            }
            for (endpoint in STREAM_GENERATE_ENDPOINTS) {
                while (true) {
                    if (attempts >= 4) error(lastHttpError ?: lastFailure)
                    attempts++
                    AppLog.d(TAG) { "标题请求第 $attempts 次：模型=$model，端点=${endpoint.substringBefore("/v1internal")}" }
                    val result = try {
                        withTimeoutOrNull(ATTEMPT_TIMEOUT_MS.milliseconds) {
                            client.preparePost(endpoint) {
                                contentType(ContentType.Application.Json)
                                header(HttpHeaders.Authorization, "Bearer $token")
                                header(HttpHeaders.UserAgent, USER_AGENT)
                                header("X-Goog-Api-Client", CLIENT_HEADER)
                                setBody(requestPayload.toString())
                            }.execute { response ->
                                if (response.status == HttpStatusCode.OK) {
                                    val titles = if (response.contentType()?.match(ContentType.Text.EventStream) == true) {
                                        responseParser.parseLlmTitlesStream(response.bodyAsChannel(), isZh, rejectedTitles + listOfNotNull(currentTitle))
                                    } else {
                                        responseParser.parseLlmTitlesResponse(response.bodyAsText(), isZh, rejectedTitles + listOfNotNull(currentTitle))
                                    }
                                    GenerationResponse(response.status, titles)
                                } else {
                                    parseErrorResponse(
                                        response.status, response.bodyAsText(),
                                        listOf(token, account.tokens.accessToken, account.tokens.refreshToken, contextText, prompt) +
                                            listOfNotNull(currentTitle) + rejectedTitles
                                    )
                                }
                            }
                        }.also {
                            if (it == null) lastFailure = "云端标题请求超过12秒"
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (error: Exception) {
                        // 网络异常可能包含请求内容，只记录异常类型。
                        lastFailure = "云端标题请求失败（${error.javaClass.simpleName}）"
                        AppLog.d(TAG) { lastFailure }
                        null
                    }
                    if (result != null && result.status != HttpStatusCode.OK) {
                        lastHttpError = result.errorDescription
                        AppLog.w(TAG) { "标题请求第 $attempts 次失败：${result.errorDescription}" }
                    }
                    when (result?.status) {
                        HttpStatusCode.OK -> return result.titles
                        HttpStatusCode.Unauthorized -> {
                            if (authRetried) error(result.errorDescription)
                            authRetried = true
                            if (!refreshToken()) error("${result.errorDescription}；刷新标题请求凭据失败")
                            continue
                        }
                        HttpStatusCode.Forbidden -> error(result.errorDescription)
                        HttpStatusCode.BadRequest -> {
                            if (result.modelUnavailable) continue@modelLoop
                            error(result.errorDescription)
                        }
                        HttpStatusCode.NotFound -> if (result.modelUnavailable) continue@modelLoop
                        else -> Unit
                    }
                    break
                }
            }
        }
        error(lastHttpError ?: lastFailure)
    }

    private data class GenerationResponse(
        val status: HttpStatusCode,
        val titles: List<String> = emptyList(),
        val errorDescription: String = "",
        val modelUnavailable: Boolean = false
    )

    private fun parseErrorResponse(status: HttpStatusCode, body: String, sensitiveValues: List<String>): GenerationResponse {
        fun findError(element: JsonElement): JsonObject? = when (element) {
            is JsonObject -> element["error"] as? JsonObject ?: element["response"]?.let(::findError)
            is JsonArray -> element.firstNotNullOfOrNull(::findError)
            else -> null
        }
        val documents = if (body.trimStart().startsWith("data:")) {
            body.lineSequence().map { it.trim() }.filter { it.startsWith("data:") }.map { it.removePrefix("data:").trim() }
        } else sequenceOf(body)
        val error = documents.firstNotNullOfOrNull { document ->
            try {
                findError(json.parseToJsonElement(document))
            } catch (_: IllegalArgumentException) {
                null
            }
        }
        val errorStatus = (error?.get("status") as? JsonPrimitive)?.contentOrNull.orEmpty()
        val message = (error?.get("message") as? JsonPrimitive)?.contentOrNull.orEmpty()
        val modelUnavailable = Regex("\\bmodels?\\b", RegexOption.IGNORE_CASE).containsMatchIn(message) &&
            listOf("not found", "not supported", "unsupported", "unavailable", "does not exist")
                .any { message.contains(it, ignoreCase = true) }
        val detail = "$errorStatus: $message".trim(':', ' ')
        val safeDetail = sensitiveValues.filter { it.isNotBlank() }.distinct().sortedByDescending { it.length }
            .fold(detail) { text, value -> text.replace(value, "[已隐藏]") }
            .replace(Regex("[\\r\\n\\t]+"), " ").take(300)
        return GenerationResponse(
            status = status,
            errorDescription = "云端标题请求失败（HTTP ${status.value}）" + if (safeDetail.isBlank()) "" else "：$safeDetail",
            modelUnavailable = modelUnavailable
        )
    }

    private suspend fun resolveProjectId(account: AccountInfo, token: String): String {
        cachedProjectIds[account.email]?.let { return it }
        return try {
            withTimeoutOrNull(2500.milliseconds) {
                val client = if (account.proxyConfig?.isValid() == true && accountClientProvider != null) {
                    accountClientProvider.invoke(account)
                } else {
                    httpClient
                }
                for (endpoint in STREAM_GENERATE_ENDPOINTS) {
                    val host = endpoint.substringBefore("/v1internal")
                    try {
                        val project = withTimeoutOrNull(1_250.milliseconds) {
                            val response = client.post("$host/v1internal:loadCodeAssist") {
                                header(HttpHeaders.Authorization, "Bearer $token")
                                header(HttpHeaders.UserAgent, USER_AGENT)
                                contentType(ContentType.Application.Json)
                                setBody("""{"metadata":{"ideType":"ANTIGRAVITY"}}""")
                            }
                            if (response.status == HttpStatusCode.OK) {
                                val root = json.parseToJsonElement(response.bodyAsText()) as? JsonObject
                                (root?.get("cloudaicompanionProject") as? JsonPrimitive)?.contentOrNull
                            } else null
                        }
                        if (!project.isNullOrBlank()) {
                            cachedProjectIds[account.email] = project
                            return@withTimeoutOrNull project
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

    /**
     * 多层级解析可用账号：当前激活账号 -> 账号列表首个可用账号 -> 官方 OAuth 文件导入账号
     */
    internal fun resolveAvailableAccount(): AccountInfo? = runCatching {
        accountStore?.currentActiveAccount()
            ?: accountStore?.currentAccounts()?.firstOrNull { it.tokens.accessToken.isNotBlank() || it.tokens.refreshToken.isNotBlank() }
            ?: readExternalAccount()
    }.getOrNull()

    private fun buildPrompt(
        context: String, currentTitle: String?, isZh: Boolean,
        rejectedTitles: List<String>, regenerate: Boolean, requestedCount: Int
    ): String = buildJsonObject {
        put("conversation", compactConversationContext(context, isZh))
        put("currentTitle", currentTitle.orEmpty())
        putJsonArray("rejectedTitles") { rejectedTitles.forEach { add(it) } }
        put("requestedCount", requestedCount)
        if (regenerate) put("retryInstruction", "上一批有效候选不足4个，请补充 requestedCount 个新候选。已接受项已加入 rejectedTitles，请严格遵守长度、语言及排除规则。")
    }.toString()

    private fun compactConversationContext(raw: String, isZh: Boolean): String {
        val codeBlockPlaceholder = if (isZh) "\n[代码块已省略]\n" else "\n[Code block omitted]\n"
        val sanitized = raw
            .replace(TAG_BLOCK_REGEX, " ")
            .replace(CODE_BLOCK_REGEX, codeBlockPlaceholder)
            .replace(NEWLINE_CONSECUTIVE_REGEX, "\n\n")
            .trim()
        return sanitized.takeLast(6000)
    }
}
