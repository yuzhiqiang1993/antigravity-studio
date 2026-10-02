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
 * 专职管理 Google Cloud Code streamGenerateContent 端点请求体构造、双端点轮询与 OAuth Token 自动刷新。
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

        // 真实 Cloud Code streamGenerateContent 接口端点（优先正式生产环境，次选 daily 降级）
        val STREAM_GENERATE_ENDPOINTS = listOf(
            "https://cloudcode-pa.googleapis.com/v1internal:streamGenerateContent",
            "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
        )

        // 官方候选模型梯队（限定官方 Gemini 模型）
        val CANDIDATE_MODELS = AppConfig.OFFICIAL_GEMINI_TITLE_MODELS

        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
        private val TAG_BLOCK_REGEX = Regex("""<(identity|customizations|user_rules|artifacts|skills|mcp_servers)\b[^>]*>[\s\S]*?<\/\1>""", RegexOption.IGNORE_CASE)
        private val CODE_BLOCK_REGEX = Regex("""```[\s\S]*?```""")
        private val NEWLINE_CONSECUTIVE_REGEX = Regex("""\n{3,}""")
        private const val CLIENT_HEADER = "antigravity-cockpit"

        private const val TOTAL_TIMEOUT_MS = 15_000L
        private const val ATTEMPT_TIMEOUT_MS = 4_000L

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
        isZh: Boolean = (java.util.Locale.getDefault().language == "zh")
    ): String? = withTimeoutOrNull(TOTAL_TIMEOUT_MS.milliseconds) {
        generateWithLlm(contextText, currentTitle, isZh)
    }

    private suspend fun generateWithLlm(contextText: String, currentTitle: String?, isZh: Boolean): String? {
        val account = resolveAvailableAccount() ?: run {
            AppLog.w(TAG) { "未检测到已登录的有效账号，无法发起云端 AI 提炼标题请求" }
            return null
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
        if (token.isBlank()) return null

        val prompt = buildPrompt(contextText, currentTitle, isZh)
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

        // 先为同一模型切换端点，避免不可用端点耗尽全部标题生成预算。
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
                    val result = try {
                        withTimeoutOrNull(ATTEMPT_TIMEOUT_MS.milliseconds) {
                            client.preparePost(endpoint) {
                                contentType(ContentType.Application.Json)
                                header(HttpHeaders.Authorization, "Bearer $token")
                                header(HttpHeaders.UserAgent, USER_AGENT)
                                header("X-Goog-Api-Client", CLIENT_HEADER)
                                setBody(requestPayload.toString())
                            }.execute { response ->
                                response.status to if (response.status == HttpStatusCode.OK) {
                                    if (response.contentType()?.match(ContentType.Text.EventStream) == true) {
                                        responseParser.parseLlmTitleStream(response.bodyAsChannel(), isZh)
                                    } else {
                                        responseParser.parseLlmTitleResponse(response.bodyAsText(), isZh)
                                    }
                                } else null
                            }
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (error: Exception) {
                        AppLog.d(TAG) { "标题模型 $model 请求失败: ${error.message}" }
                        null
                    }
                    when (result?.first) {
                        HttpStatusCode.OK -> {
                            result.second?.let { return it }
                        }
                        HttpStatusCode.Unauthorized -> {
                            if (authRetried) return null
                            authRetried = true
                            if (!refreshToken()) return null
                            continue
                        }
                        HttpStatusCode.Forbidden -> {
                            AppLog.w(TAG) { "云端标题请求被拒绝（HTTP 403）" }
                            return null
                        }
                        HttpStatusCode.TooManyRequests, HttpStatusCode.BadRequest -> continue@modelLoop
                        else -> Unit
                    }
                    break
                }
            }
        }
        return null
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

    private fun buildPrompt(context: String, currentTitle: String?, isZh: Boolean): String = buildJsonObject {
        put("conversation", compactConversationContext(context, isZh))
        put("currentTitle", SessionTitleRules.formatAiTitle(currentTitle.orEmpty(), isZh))
    }.toString()

    private fun compactConversationContext(raw: String, isZh: Boolean): String {
        val codeBlockPlaceholder = if (isZh) "\n[代码块已省略]\n" else "\n[Code block omitted]\n"
        val middleOmittedText = if (isZh) "……中间内容已省略……" else "...Middle content omitted..."
        val sanitized = raw
            .replace(TAG_BLOCK_REGEX, " ")
            .replace(CODE_BLOCK_REGEX, codeBlockPlaceholder)
            .replace(NEWLINE_CONSECUTIVE_REGEX, "\n\n")
            .trim()
        if (sanitized.length <= 4000) return sanitized
        val head = sanitized.take(1500)
        val tail = sanitized.takeLast(4000 - head.length - middleOmittedText.length - 4)
        return "$head\n\n$middleOmittedText\n\n$tail"
    }
}
