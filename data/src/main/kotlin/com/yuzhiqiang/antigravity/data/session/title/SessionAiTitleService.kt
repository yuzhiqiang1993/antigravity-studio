package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import io.ktor.client.HttpClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.withContext
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File

/**
 * 工业级 AI 会话标题智能提炼引擎门面：
 * 组合上下文抽取、云端调用、LLM 响应解析与本地语义兜底等子模块。
 */
class SessionAiTitleService(
    accountStore: AccountPersistence? = null,
    googleAuthService: AccountTokenRefresher? = null,
    configStore: ConfigRepository? = null,
    httpClient: HttpClient = StudioHttpClientFactory.apiClient,
    sessionDbStepReader: SessionDbStepReader = DefaultSessionDbStepReader(),
    private val contextExtractor: ConversationContextExtractor = ConversationContextExtractor(sessionDbStepReader),
    private val titleParser: LlmTitleResponseParser = LlmTitleResponseParser(),
    private val titleRefiner: LocalSemanticTitleRefiner = LocalSemanticTitleRefiner(),
    readExternalAccount: () -> com.yuzhiqiang.antigravity.domain.model.account.AccountInfo? = { null },
    private val cloudClient: CloudCodeAiTitleClient = CloudCodeAiTitleClient(
        accountStore = accountStore,
        tokenRefresher = googleAuthService?.let { svc -> { svc.refreshAccessToken(it) } },
        configStore = configStore,
        httpClient = httpClient,
        responseParser = titleParser,
        readExternalAccount = readExternalAccount,
        accountClientProvider = com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry::getApiClient
    )
) {
    private val inflightMutex = Mutex()
    private data class TitleRequestKey(val sessionId: String, val currentTitle: String?, val isZh: Boolean)
    private class InflightRequest(val result: Deferred<String>, var waiters: Int = 0)
    private val inflightRequests = mutableMapOf<TitleRequestKey, InflightRequest>()

    suspend fun suggestTitle(
        sessionId: String,
        currentTitle: String?,
        transcriptFile: File?,
        taskFile: File?,
        dbFile: File?,
        cliHistoryFile: File?,
        planFile: File? = null,
        walkthroughFile: File? = null,
        workspaceName: String? = null,
        isZh: Boolean = true
    ): String {
        val key = TitleRequestKey(sessionId, currentTitle, isZh)
        val request = inflightMutex.withLock {
            inflightRequests.getOrPut(key) {
                // 共享请求由所有等待者共同持有，单个调用者取消不会影响其他等待者。
                val result = CoroutineScope(currentCoroutineContext().minusKey(Job)).async(start = CoroutineStart.LAZY) {
                    doSuggestTitle(
                        sessionId = sessionId,
                        currentTitle = currentTitle,
                        transcriptFile = transcriptFile,
                        taskFile = taskFile,
                        dbFile = dbFile,
                        cliHistoryFile = cliHistoryFile,
                        planFile = planFile,
                        walkthroughFile = walkthroughFile,
                        workspaceName = workspaceName,
                        isZh = isZh
                    )
                }
                InflightRequest(result)
            }.also { it.waiters++ }
        }
        try {
            return request.result.await()
        } finally {
            withContext(NonCancellable) {
                inflightMutex.withLock {
                    request.waiters--
                    if (request.waiters == 0) {
                        inflightRequests.remove(key)
                        request.result.cancel()
                    }
                }
            }
        }
    }

    private suspend fun doSuggestTitle(
        sessionId: String,
        currentTitle: String?,
        transcriptFile: File?,
        taskFile: File?,
        dbFile: File?,
        cliHistoryFile: File?,
        planFile: File?,
        walkthroughFile: File?,
        workspaceName: String?,
        isZh: Boolean
    ): String = try {
        val context = contextExtractor.extractConversationContext(
            transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId,
            planFile, walkthroughFile, workspaceName, isZh
        )
        val llmTitle = if (context.isNotBlank()) cloudClient.tryGenerateWithLlm(context, currentTitle, isZh) else null

        if (!llmTitle.isNullOrBlank()) {
            llmTitle
        } else {
            AppLog.d("SessionAiTitleService") { "云端未返回有效标题，使用本地诉求提取" }
            titleRefiner.localSemanticRefine(context, currentTitle, sessionId, planFile, walkthroughFile, taskFile, isZh)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (error: Exception) {
        AppLog.w("SessionAiTitleService", error) { "AI 标题提炼异常降级: ${error.message}" }
        titleRefiner.localSemanticRefine("", currentTitle, sessionId, planFile, walkthroughFile, taskFile, isZh)
    }

    fun parseLlmTitleResponse(bodyText: String, isZh: Boolean = true): String? =
        titleParser.parseLlmTitleResponse(bodyText, isZh)

    internal fun extractConversationContext(
        transcriptFile: File?, taskFile: File?, dbFile: File?, cliHistoryFile: File?,
        sessionId: String, planFile: File? = null, walkthroughFile: File? = null,
        workspaceName: String? = null, isZh: Boolean = true
    ): String = contextExtractor.extractConversationContext(
        transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId, planFile, walkthroughFile, workspaceName, isZh
    )

    fun localSemanticRefine(
        contextText: String,
        currentTitle: String?,
        sessionId: String,
        planFile: File? = null,
        walkthroughFile: File? = null,
        taskFile: File? = null,
        isZh: Boolean = true
    ): String = titleRefiner.localSemanticRefine(
        contextText = contextText,
        currentTitle = currentTitle,
        sessionId = sessionId,
        planFile = planFile,
        walkthroughFile = walkthroughFile,
        taskFile = taskFile,
        isZh = isZh
    )
}
